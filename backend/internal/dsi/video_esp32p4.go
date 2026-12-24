//go:build esp32p4

package dsi

import (
	"device/esp"
	"device/riscv"
	"errors"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

var (
	ErrFrameSize  = errors.New("dsi: framebuffer size does not match the timing")
	ErrFrameAlign = errors.New("dsi: framebuffer must be 8-byte aligned")
	ErrDMAReset   = errors.New("dsi: DMA controller reset did not finish")
)

// Video streams a framebuffer to the panel. The framebuffer is RGB565, one
// uint16 per pixel, row after row, and lives in PSRAM (a 480x800 frame is
// 750 KiB, more than the P4's internal SRAM can spare).
//
// The CPU draws through its caches, but the DMA reads memory directly, so
// after drawing call Flush for the rows that changed. Without it the panel
// shows whatever was in memory before the cache wrote it back.
type Video struct {
	bus   *Bus
	fb    []uint16
	words uint32 // frame size in 64-bit DMA words
}

// The DMA and bridge registers, from constant addresses.
var (
	dmac   = (*esp.DMAC_Type)(unsafe.Pointer(uintptr(0x50081000)))
	bridge = (*esp.DSI_BRG_Type)(unsafe.Pointer(uintptr(0x500A0800)))
)

// The link-list item has to be 64-byte aligned and in internal SRAM. Go
// gives no alignment control, so reserve two items' worth and use the
// aligned one inside.
var lliStore [2 * 64]byte

// lliAddr is the aligned item's address (cached view); 0 until set up.
var lliAddr uintptr

// sramUncached maps an internal-SRAM address to its uncached alias
// (SOC_NON_CACHEABLE_OFFSET_SRAM): 0x4FFxxxxx becomes 0x8FFxxxxx. Writes
// there go straight to memory, so the DMA sees them at once.
const sramUncached = 0x40000000

// Frame and error counters, updated by the interrupt handler. Read them
// with Stats.
var (
	framesDone uint32
	underruns  uint32
)

// cpuInterruptDMA is the CPU interrupt line used for the DMA. TinyGo's own
// drivers use 6 to 11 on the P4.
const cpuInterruptDMA = 12

// dmaIntSource is ETS_DW_GDMA_INTR_SOURCE; its routing register is
// INTERRUPT_CORE0.GDMA_INT_MAP.
const dmaIntSource = 24

// NewVideo prepares the pixel stream: pixel clock, DMA channel, and the
// host's and bridge's video settings. It ports esp_lcd_new_panel_dpi, and
// like it runs before the panel's init table. fb must hold exactly one
// frame. Nothing moves until Start.
func (b *Bus) NewVideo(fb []uint16) (*Video, error) {
	t := b.cfg.Timing
	if uint32(len(fb)) != t.HActive*t.VActive {
		return nil, ErrFrameSize
	}
	fbAddr := uintptr(unsafe.Pointer(&fb[0]))
	if fbAddr&7 != 0 {
		return nil, ErrFrameAlign
	}
	div, pixelMHz, err := DPIDivider(dpiSrcMHz, b.cfg.PixelMHz)
	if err != nil {
		return nil, err
	}
	v := &Video{bus: b, fb: fb, words: frameWords(t, 16)}

	// Pixel clock: the 240 MHz PLL output (select 1) divided down.
	clk.SetREF_CLK_CTRL1_REG_REF_240M_CLK_EN(1)
	clk.SetPERI_CLK_CTRL03_REG_MIPI_DSI_DPICLK_SRC_SEL(1)
	clk.SetPERI_CLK_CTRL03_REG_MIPI_DSI_DPICLK_DIV_NUM(div - 1)
	clk.SetPERI_CLK_CTRL03_REG_MIPI_DSI_DPICLK_EN(1)

	if err := setupDMA(fbAddr, v.words); err != nil {
		return nil, err
	}

	// Host: video on virtual channel 0, RGB565 ("16-bit config 1"), all
	// sync signals active high.
	host.SetDPI_VCID(uint32(b.vc))
	host.SetDPI_COLOR_CODING(0)
	host.DPI_CFG_POL.Set(0)
	// Let the lanes drop to low power in every blank period, send commands
	// in low power, and ask the panel to ack each frame.
	host.SetVID_MODE_CFG_LP_HBP_EN(1)
	host.SetVID_MODE_CFG_LP_HFP_EN(1)
	host.SetVID_MODE_CFG_LP_VSA_EN(1)
	host.SetVID_MODE_CFG_LP_VBP_EN(1)
	host.SetVID_MODE_CFG_LP_VFP_EN(1)
	host.SetVID_MODE_CFG_LP_VACT_EN(1)
	host.SetVID_MODE_CFG_LP_CMD_EN(1)
	host.SetVID_MODE_CFG_FRAME_BTA_ACK_EN(1)
	// Burst mode with sync pulses: send each line fast, then rest the lanes.
	host.SetVID_MODE_CFG_VID_MODE_TYPE(2)

	ht := ComputeHostTiming(t, b.pll.LaneMbps, pixelMHz)
	host.SetVID_PKT_SIZE(ht.PacketPixels)
	host.SetVID_NUM_CHUNKS(0)
	host.SetVID_NULL_SIZE(0)
	host.SetVID_HSA_TIME(ht.HSA)
	host.SetVID_HBP_TIME(ht.HBP)
	host.SetVID_HLINE_TIME(ht.HLine)
	host.SetVID_VSA_LINES_VSA_LINES(ht.VSA)
	host.SetVID_VBP_LINES_VBP_LINES(ht.VBP)
	host.SetVID_VFP_LINES_VFP_LINES(ht.VFP)
	host.VID_VACTIVE_LINES.Set(ht.VActive)

	// Bridge: RGB565 in and out, the same timing in plain pixels, and how
	// many 64-bit words make a frame.
	bridge.SetPIXEL_TYPE_RAW_TYPE(2)
	bridge.SetPIXEL_TYPE_DPI_CONFIG(0)
	bridge.SetPIXEL_TYPE_DATA_IN_TYPE(0)
	h0, h1, v0, v1 := t.bridgeRegs()
	bridge.DPI_H_CFG0.Set(h0)
	bridge.DPI_H_CFG1.Set(h1)
	bridge.DPI_V_CFG0.Set(v0)
	bridge.DPI_V_CFG1.Set(v1)
	bridge.SetRAW_NUM_CFG_RAW_NUM_TOTAL(v.words)
	bridge.SetRAW_NUM_CFG_RAW_NUM_TOTAL_SET(1)
	// If the FIFO runs dry, drop the rest of that line rather than skew
	// the picture.
	bridge.SetDPI_MISC_CONFIG_FIFO_UNDERRUN_DISCARD_VCNT(t.HActive)
	// The DMA is the flow controller, one block per frame, 256-word bursts,
	// and ask for more data when 768 of the 1024 FIFO words are free.
	bridge.SetDMA_FLOW_CTRL_DSI_DMA_FLOW_CONTROLLER(0)
	bridge.SetDMA_FLOW_CTRL_DMA_FLOW_MULTIBLK_NUM(1)
	bridge.SetDMA_FRAME_INTERVAL_DMA_MULTIBLK_EN(0)
	bridge.SetDMA_REQ_CFG_DMA_BURST_LEN(256)
	bridge.SetRAW_BUF_ALMOST_EMPTY_THRD_DSI_RAW_BUF_ALMOST_EMPTY_THRD(1024 - 256)
	bridge.SetEN_DSI_EN(1)
	bridge.SetDPI_CONFIG_UPDATE(1)
	return v, nil
}

// setupDMA is dw_gdma_new_channel plus dpi_panel_init's link-list setup.
func setupDMA(fbAddr uintptr, words uint32) error {
	// Clocks on, pulse the block reset, then the controller's own reset.
	clk.SetSOC_CLK_CTRL0_REG_GDMA_CPU_CLK_EN(1)
	clk.SetSOC_CLK_CTRL1_REG_GDMA_SYS_CLK_EN(1)
	clk.SetHP_RST_EN0_REG_RST_EN_GDMA(1)
	clk.SetHP_RST_EN0_REG_RST_EN_GDMA(0)
	// RESET0 is written whole, not read-modify-written: some registers in
	// this block are write-only and fault when read.
	dmac.RESET0.Set(1)
	ok := false
	for i := 0; i < 100000; i++ {
		if dmac.RESET0.Get() == 0 {
			ok = true
			break
		}
	}
	if !ok {
		return ErrDMAReset
	}
	dmac.CFG0.Set(1<<0 | 1<<1) // DMAC_EN, INT_EN
	dmac.COMMONREG_INTSTATUS_ENABLE0.Set(0xFFFFFFFF)
	dmac.COMMONREG_INTSIGNAL_ENABLE0.Set(0xFFFFFFFF)

	// Channel 0 (the CH1_* register block).
	dmac.CH1_CFG0.Set(dmaCfgLo())
	dmac.CH1_CFG1.Set(dmaCfgHi())
	dmac.CH1_INTSTATUS_ENABLE0.Set(0xFFFFFFFF)
	dmac.CH1_INTSTATUS_ENABLE1.Set(0xFFFFFFFF)
	// The same interrupt signals IDF enables, which include "transfer done"
	// (bit 1) and the error bits.
	dmac.CH1_INTSIGNAL_ENABLE0.Set(0x07C08006)
	dmac.CH1_INTSIGNAL_ENABLE1.Set(0xFFFFFFFF)

	// The item lives in internal SRAM. Write back and drop any cached copy
	// first, so a later eviction can't overwrite what we write through the
	// uncached alias.
	lliAddr = (uintptr(unsafe.Pointer(&lliStore[0])) + 63) &^ 63
	machine.CacheWriteBack(lliAddr, 64)
	machine.CacheInvalidateL1(lliAddr, 64)
	lli := (*[16]volatile.Register32)(unsafe.Pointer(lliAddr + sramUncached))
	lli[0].Set(uint32(fbAddr)) // SAR
	lli[1].Set(0)
	lli[2].Set(bridgeFIFO) // DAR
	lli[3].Set(0)
	lli[4].Set(words - 1) // BLOCK_TS: words minus one
	lli[5].Set(0)
	lli[6].Set(llpMasterMem) // no next item
	lli[7].Set(0)
	lli[8].Set(dmaCtlLo())
	lli[9].Set(dmaCtlHi(true))
	for i := 10; i < 16; i++ {
		lli[i].Set(0) // status words the DMA writes back
	}
	riscv.Asm("fence")
	return nil
}

// armDMA points the channel at the item and enables it. The channel must be
// disabled (it is, after a transfer finishes): writing LLP0 while it runs
// faults.
func armDMA() {
	lli := (*[16]volatile.Register32)(unsafe.Pointer(lliAddr + sramUncached))
	lli[9].Set(dmaCtlHi(true))
	startDMA(lliAddr)
}

func startDMA(item uintptr) {
	riscv.Asm("fence")
	dmac.CH1_LLP0.Set(uint32(item) | llpMasterMem)
	dmac.CH1_LLP1.Set(0)
	dmac.CHEN0.Set(1<<8 | 1<<0) // write-enable bit plus enable, channel 0
}

// Start begins streaming: it arms the DMA, switches the host to video mode
// with the clock lane in high speed, and lets the bridge output pixels. It
// ports dpi_panel_init; call it after the panel's init table and before
// the display-on command.
func (v *Video) Start() {
	// Restart the DMA at the end of every frame, as IDF's dma_trans_done_cb
	// does. The handler also counts frames and bridge underruns.
	esp.INTERRUPT_CORE0.GDMA_INT_MAP.Set(cpuInterruptDMA + 16)
	interrupt.New(cpuInterruptDMA, func(interrupt.Interrupt) {
		st := dmac.CH1_INTSTATUS0.Get()
		dmac.CH1_INTCLEAR0.Set(st)
		if bridge.INT_RAW.Get()&1 != 0 { // underrun
			underruns++
			bridge.SetINT_CLR_UNDERRUN_INT_CLR(1)
		}
		if st&(1<<1) != 0 { // DMA_TFR_DONE: the frame has gone out
			framesDone++
			if chainWanted {
				chainWanted = false
				startDMA(chainAddr(0))
			} else {
				armDMA()
			}
		}
	}).Enable()

	armDMA()
	host.SetMODE_CFG_CMD_VIDEO_MODE(0) // video mode
	host.SetLPCLK_CTRL_AUTO_CLKLANE_CTRL(1)
	host.SetLPCLK_CTRL_PHY_TXREQUESTCLKHS(1)
	bridge.SetDPI_MISC_CONFIG_DPI_EN(1)
	bridge.SetDPI_CONFIG_UPDATE(1)
	bridge.SetINT_ENA_UNDERRUN_INT_ENA(1)
}

// Buffer returns the framebuffer: index y*width + x, RGB565.
func (v *Video) Buffer() []uint16 { return v.fb }

// Flush writes rows y0 up to (not including) y1 from the CPU caches to
// PSRAM, so the DMA sends what was drawn.
func (v *Video) Flush(y0, y1 int) {
	w := int(v.bus.cfg.Timing.HActive)
	if y0 < 0 {
		y0 = 0
	}
	if h := int(v.bus.cfg.Timing.VActive); y1 > h {
		y1 = h
	}
	if y1 <= y0 {
		return
	}
	start := uintptr(unsafe.Pointer(&v.fb[y0*w]))
	machine.CacheWriteBack(start, uintptr((y1-y0)*w*2))
}

// Stats returns how many frames the DMA has sent and how many times the
// bridge ran out of data. A healthy stream counts about 60 frames a second
// and no underruns.
func Stats() (frames, underrunCount uint32) {
	return volatile.LoadUint32(&framesDone), volatile.LoadUint32(&underruns)
}
