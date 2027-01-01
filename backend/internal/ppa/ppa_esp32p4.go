//go:build esp32p4

package ppa

import (
	"device/esp"
	"device/riscv"
	"machine"
	"runtime"
	"runtime/volatile"
	"time"
	"unsafe"
)

var clk = esp.HP_SYS_CLKRST

// TinyGo has no definitions for the 2D-DMA, so here are the registers a copy
// needs, by offset (dma2d_reg.h). "Out" channels read memory and feed a
// peripheral; "in" channels store what a peripheral produces. Channel 1 of
// each is used, because channel 0 has extras IDF keeps free.
const (
	dma2dBase = 0x50088000
	outCh     = dma2dBase + 0x100
	inCh      = dma2dBase + 0x600

	outConf0     = outCh + 0x00
	outIntRaw    = outCh + 0x04
	outIntClr    = outCh + 0x10
	outLinkConf  = outCh + 0x1C
	outLinkAddr  = outCh + 0x20
	outState     = outCh + 0x24
	outPeriSel   = outCh + 0x38
	outColorConv = outCh + 0x48
	outPortBlock = outCh + 0x6C

	inConf0    = inCh + 0x00
	inIntRaw   = inCh + 0x04
	inIntClr   = inCh + 0x10
	inLinkConf = inCh + 0x1C
	inLinkAddr = inCh + 0x20
	inState    = inCh + 0x24
	inPeriSel  = inCh + 0x3C

	rstConf   = dma2dBase + 0xA04
	outArbCfg = dma2dBase + 0xA18
	inArbCfg  = dma2dBase + 0xA1C
)

const (
	// CONF0, the same bit positions in both directions.
	confEOFMode   = 1 << 1 // out only
	confDescBurst = 1 << 2
	confBurst128  = 4 << 6
	confNoMacro   = 3 << 9
	confDescPort  = 1 << 11 // the PPA asks for blocks in its own order
	confPageWrap  = 1 << 12
	confReset     = 1 << 24
	confDisable   = 1 << 25

	outStop, outStart = 1 << 20, 1 << 21
	inStop, inStart   = 1 << 21, 1 << 22

	outResetAvail = 1 << 24
	inResetAvail  = 1 << 23

	periPPA = 1 // the PPA's scale/rotate unit, both directions
	periMem = 4 // no peripheral: an ID that is free for memory copies

	inMemTrans = 1 << 0 // CONF0, in only: take the data from the out channel

	inDone      = 1 << 1 // whole block stored
	inDescError = 1 << 3
	outDescErr  = 1 << 2

	blockSize = 18 // the PPA works through the picture in 18 x 18 blocks

	colorRGB565 = 2
)

// sramUncached is the offset of internal SRAM's uncached view.
const sramUncached = 0x40000000

// Room for two descriptors, each alone on a 64-byte cache line whatever
// address the array gets.
var descStore [3 * 64]byte

// descBase is the first cache line that lies wholly inside descStore.
func descBase() uintptr {
	return (uintptr(unsafe.Pointer(&descStore[0])) + 63) &^ 63
}

func reg(addr uintptr) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Pointer(addr))
}

// Configure turns the PPA and the 2D-DMA on.
func Configure() {
	clk.SetSOC_CLK_CTRL1_REG_DMA2D_SYS_CLK_EN(1)
	clk.SetHP_RST_EN0_REG_RST_EN_DMA2D(1)
	clk.SetHP_RST_EN0_REG_RST_EN_DMA2D(0)
	clk.SetSOC_CLK_CTRL1_REG_PPA_SYS_CLK_EN(1)
	clk.SetHP_RST_EN1_REG_RST_EN_PPA(1)
	clk.SetHP_RST_EN1_REG_RST_EN_PPA(0)

	const clkEn = 1 << 2
	reg(rstConf).Set(clkEn | 0b11) // reset both memory ports
	reg(rstConf).Set(clkEn)
	reg(outArbCfg).Set(0)
	reg(inArbCfg).Set(0)

	// Drop cached copies of the descriptors; from now on they are only
	// written through the uncached view. Only touch whole lines of our own:
	// invalidating a shared line loses the neighbours' latest writes.
	machine.CacheWriteBack(descBase(), 2*64)
	machine.CacheInvalidateL1(descBase(), 2*64)
}

// Copy copies the w x h block at (sx, sy) of src to (dx, dy) of dst and waits
// for it to finish.
//
// The PPA reads and writes memory directly, past the CPU's caches. If the CPU
// drew into src, write those rows back first (machine.CacheWriteBack). The
// CPU should not read or partly overwrite the block in dst afterwards without
// invalidating it.
//
// Other goroutines run while Copy waits, but only one may call it at a time.
func Copy(e Engine, dst Image, dx, dy int, src Image, sx, sy, w, h int) error {
	if err := Start(e, dst, dx, dy, src, sx, sy, w, h); err != nil {
		return err
	}
	return Wait()
}

// Start is Copy without the waiting. Call Wait before the next Start, and before
// touching either block.
func Start(e Engine, dst Image, dx, dy int, src Image, sx, sy, w, h int) error {
	if err := src.check(sx, sy, w, h); err != nil {
		return err
	}
	if err := dst.check(dx, dy, w, h); err != nil {
		return err
	}

	outDesc, inDesc := descBase(), descBase()+64
	*(*desc)(unsafe.Pointer(outDesc + sramUncached)) =
		makeDesc(uint32(uintptr(unsafe.Pointer(&src.Pix[0]))), src.W, src.H, sx, sy, w, h)
	*(*desc)(unsafe.Pointer(inDesc + sramUncached)) =
		makeDesc(uint32(uintptr(unsafe.Pointer(&dst.Pix[0]))), dst.W, dst.H, dx, dy, w, h)
	riscv.Asm("fence")

	conf := uint32(confDescBurst | confBurst128 | confNoMacro | confPageWrap)
	peri, inExtra := uint32(periMem), uint32(inMemTrans)
	p := esp.PPA
	if e == SRM {
		conf |= confDescPort
		peri, inExtra = periPPA, 0
		p.SetSR_SCAL_ROTATE_SCAL_ROTATE_RST(1)
		p.SetSR_SCAL_ROTATE_SCAL_ROTATE_RST(0)
	}
	if err := resetChannel(outConf0, outLinkConf, outState, outStop, outResetAvail); err != nil {
		return err
	}
	reg(outPeriSel).Set(peri)
	reg(outConf0).Set(conf | confEOFMode)
	reg(outColorConv).Set(7<<3 | 2) // no colour conversion
	reg(outPortBlock).Set(blockSize | blockSize<<14)
	reg(outIntClr).Set(0x1FFF)
	if err := resetChannel(inConf0, inLinkConf, inState, inStop, inResetAvail); err != nil {
		return err
	}
	reg(inPeriSel).Set(peri)
	reg(inConf0).Set(conf | inExtra)
	reg(inIntClr).Set(0x3FFF)

	reg(outLinkAddr).Set(uint32(outDesc))
	reg(inLinkAddr).Set(uint32(inDesc))
	reg(outLinkConf).SetBits(outStart)
	reg(inLinkConf).SetBits(inStart)

	if e == SRM {
		p.SR_COLOR_MODE.Set(colorRGB565 | colorRGB565<<4)
		p.SR_BYTE_ORDER.Set(0)
		p.SR_FIX_ALPHA.Set(0)
		const scale1 = 1<<0 | 1<<12 // whole parts of the x and y scale
		p.SR_SCAL_ROTATE.Set(scale1)
		p.SR_SCAL_ROTATE.Set(scale1 | 1<<27) // start
	}

	return nil
}

// Wait waits for what Start began.
func Wait() error {
	for start := time.Now(); ; {
		in, out := reg(inIntRaw).Get(), reg(outIntRaw).Get()
		switch {
		case in&inDescError != 0 || out&outDescErr != 0:
			return ErrDMA
		case in&inDone != 0:
			return nil
		case time.Since(start) > 100*time.Millisecond:
			return ErrTimeout
		}
		runtime.Gosched() // a big copy takes 9 ms; let other goroutines work
	}
}

// resetChannel stops a channel and clears its state (dma2d_connect).
func resetChannel(conf0, linkConf, state uintptr, stop, avail uint32) error {
	reg(linkConf).SetBits(stop)
	reg(conf0).SetBits(confDisable)
	for i := 0; reg(state).Get()&avail == 0; i++ {
		if i > 100000 {
			return ErrTimeout
		}
	}
	reg(conf0).SetBits(confReset)
	reg(conf0).ClearBits(confReset)
	reg(conf0).ClearBits(confDisable)
	return nil
}

// Debug prints the state of the last copy, for when one fails.
func Debug() {
	println("ppa: in raw", reg(inIntRaw).Get(), "state", reg(inState).Get(),
		"out raw", reg(outIntRaw).Get(), "state", reg(outState).Get(),
		"sr status", esp.PPA.SR_STATUS.Get(), "param err", esp.PPA.SR_PARAM_ERR_ST.Get())
}
