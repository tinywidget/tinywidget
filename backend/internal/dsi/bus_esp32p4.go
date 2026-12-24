//go:build esp32p4

package dsi

import (
	"device/esp"
	"errors"
	"runtime/volatile"
	"time"
	"unsafe"
)

var (
	ErrPLLLock   = errors.New("dsi: PHY PLL did not lock")
	ErrLaneStop  = errors.New("dsi: lanes did not reach stop state")
	ErrFIFO      = errors.New("dsi: command FIFO stayed full")
	ErrReadEmpty = errors.New("dsi: no reply from the panel")
	ErrTooLong   = errors.New("dsi: command too long")
)

// Bus is the DSI link in command mode: it can send DCS commands to the panel
// and read replies. Video (the pixel stream) is the next step of the port.
//
// Power the D-PHY before Open. On the known boards that is LDO channel 3 at
// 2.5 V: machine.LDOConfigure(machine.LDO3, 2500).
type Bus struct {
	cfg   Config
	pll   PLL
	vc    uint8                    // virtual channel, 0 for a single panel
	words [maxPayload/4 + 1]uint32 // scratch for encodeDCSWrite, so sends don't allocate
}

var host = esp.MIPI_DSI_HOST
var clk = esp.HP_SYS_CLKRST

// Open brings the link up in command mode. It follows esp_lcd_new_dsi_bus,
// mipi_dsi_hal_init and esp_lcd_new_panel_io_dbi in that order.
func Open(cfg Config) (*Bus, error) {
	if cfg.Lanes < 1 || cfg.Lanes > 2 {
		return nil, ErrLanes
	}
	revision := chipRevision(esp.EFUSE.RD_MAC_SYS_2.Get())
	pll, err := ComputePLL(phyRefMHz(revision), cfg.LaneMbps)
	if err != nil {
		return nil, err
	}
	b := &Bus{cfg: cfg, pll: pll}

	// Bus clock for the host and bridge registers, then reset the bridge.
	clk.SetSOC_CLK_CTRL1_REG_DSI_SYS_CLK_EN(1)
	clk.SetHP_RST_EN0_REG_RST_EN_DSI_BRG(1)
	clk.SetHP_RST_EN0_REG_RST_EN_DSI_BRG(0)

	// D-PHY clocks: the 20 MHz PLL output (select 0) as its configuration
	// clock, and below revision 3 also as the reference of its PLL.
	clk.SetREF_CLK_CTRL2_REG_REF_20M_CLK_EN(1)
	clk.SetPERI_CLK_CTRL02_REG_MIPI_DSI_DPHY_CLK_SRC_SEL(0)
	clk.SetPERI_CLK_CTRL03_REG_MIPI_DSI_DPHY_CFG_CLK_EN(1)
	if revision >= 300 {
		// Fields that TinyGo has no names for: DPHY_PLL_REFCLK_SRC_SEL (bits
		// 16 to 18), 0 for the crystal, and DPHY_PLL_REFCLK_DIV_NUM (bits 19
		// to 26), 0 to divide by 1.
		clk.PERI_CLK_CTRL03.ClearBits(0x7FF << 16)
	}
	clk.SetPERI_CLK_CTRL03_REG_MIPI_DSI_DPHY_PLL_REFCLK_EN(1)

	// mipi_dsi_hal_init: lanes, power up host and PHY, pulse the PHY reset,
	// start the clock lane, and keep the PLL running.
	host.SetPHY_IF_CFG_N_LANES(cfg.Lanes - 1)
	host.SetPWR_UP_SHUTDOWNZ(1)
	host.SetPHY_RSTZ_PHY_SHUTDOWNZ(1)
	host.SetPHY_RSTZ(0)
	host.SetPHY_RSTZ(1)
	host.SetPHY_RSTZ_PHY_ENABLECLK(1)
	host.SetPHY_RSTZ_PHY_FORCEPLL(1)

	// PHY PLL, through the PHY's test interface. Register 0x19 = 0x30 tells
	// the PLL to use the M and N written into 0x17 and 0x18; M-1 is split
	// across two writes to 0x18, low 5 bits first.
	b.phyWrite(0x44, pll.HSFreqSel<<1)
	b.phyWrite(0x19, 0x30)
	b.phyWrite(0x17, uint8(pll.N-1))
	b.phyWrite(0x18, uint8((pll.M-1)&0x1F))
	b.phyWrite(0x18, uint8(0x80|((pll.M-1)>>5)&0x0F))

	if !waitFor(100*time.Millisecond, func() bool { return host.GetPHY_STATUS_PHY_LOCK() != 0 }) {
		return nil, ErrPLLLock
	}
	if !waitFor(100*time.Millisecond, b.lanesStopped) {
		return nil, ErrLaneStop
	}

	// Command mode, clock lane in low power until video starts.
	host.SetMODE_CFG_CMD_VIDEO_MODE(1)
	host.SetLPCLK_CTRL_AUTO_CLKLANE_CTRL(0)
	host.SetLPCLK_CTRL_PHY_TXREQUESTCLKHS(0)
	// High-speed <-> low-power switch times, in lane byte clocks.
	host.SetPHY_TMR_CFG_PHY_HS2LP_TIME(50)
	host.SetPHY_TMR_CFG_PHY_LP2HS_TIME(104)
	host.SetPHY_TMR_LPCLK_CFG_PHY_CLKHS2LP_TIME(46)
	host.SetPHY_TMR_LPCLK_CFG_PHY_CLKLP2HS_TIME(128)

	// Check incoming CRC and ECC; end each high-speed burst with EoTp.
	host.SetPCKHDL_CFG_CRC_RX_EN(1)
	host.SetPCKHDL_CFG_ECC_RX_EN(1)
	host.SetPCKHDL_CFG_EOTP_TX_EN(1)
	host.SetPCKHDL_CFG_EOTP_TX_LP_EN(0)

	toDiv, escDiv := ClockDividers(cfg.LaneMbps)
	host.SetCLKMGR_CFG_TO_CLK_DIVISION(toDiv)
	host.SetCLKMGR_CFG_TX_ESC_CLK_DIVISION(escDiv)
	// Zero turns every timeout off, as IDF does.
	host.SetTO_CNT_CFG_HSTX_TO_CNT(0)
	host.SetTO_CNT_CFG_LPRX_TO_CNT(0)
	host.SetHS_RD_TO_CNT(0)
	host.SetLP_RD_TO_CNT(0)
	host.SetHS_WR_TO_CNT(0)
	host.SetLP_WR_TO_CNT(0)
	host.SetBTA_TO_CNT(0)
	host.SetPHY_TMR_RD_CFG_MAX_RD_TIME(6000)
	host.SetPHY_IF_CFG_PHY_STOP_WAIT_TIME(0x3F)

	// esp_lcd_new_panel_io_dbi: no tearing-effect ack, ask the panel to ack
	// each command, and send every kind of command in low-power mode (1).
	host.SetCMD_MODE_CFG_TEAR_FX_EN(0)
	host.SetCMD_MODE_CFG_ACK_RQST_EN(1)
	host.SetCMD_MODE_CFG_GEN_SW_0P_TX(1)
	host.SetCMD_MODE_CFG_GEN_SW_1P_TX(1)
	host.SetCMD_MODE_CFG_GEN_SW_2P_TX(1)
	host.SetCMD_MODE_CFG_GEN_LW_TX(1)
	host.SetCMD_MODE_CFG_GEN_SR_0P_TX(1)
	host.SetCMD_MODE_CFG_GEN_SR_1P_TX(1)
	host.SetCMD_MODE_CFG_GEN_SR_2P_TX(1)
	host.SetCMD_MODE_CFG_DCS_SW_0P_TX(1)
	host.SetCMD_MODE_CFG_DCS_SW_1P_TX(1)
	host.SetCMD_MODE_CFG_DCS_LW_TX(1)
	host.SetCMD_MODE_CFG_DCS_SR_0P_TX(1)
	host.SetCMD_MODE_CFG_MAX_RD_PKT_SIZE(1)
	return b, nil
}

// PLL returns the PLL setting Open chose.
func (b *Bus) PLL() PLL { return b.pll }

// lanesStopped is mipi_dsi_phy_ll_are_lanes_stopped: the clock lane (bit 2)
// and each data lane (bits 4 and 7) report the LP-11 stop state.
func (b *Bus) lanesStopped() bool {
	mask := uint32(1<<2 | 1<<4)
	if b.cfg.Lanes > 1 {
		mask |= 1 << 7
	}
	return host.PHY_STATUS.Get()&mask == mask
}

// WriteDCS sends one DCS command with its parameters.
func (b *Bus) WriteDCS(cmd byte, params []byte) error {
	if len(params)+1 > maxPayload {
		return ErrTooLong
	}
	hdr, n := encodeDCSWrite(b.vc, cmd, params, b.words[:])
	for _, w := range b.words[:n] {
		if !waitFor(10*time.Millisecond, func() bool { return host.GetCMD_PKT_STATUS_GEN_PLD_W_FULL() == 0 }) {
			return ErrFIFO
		}
		host.GEN_PLD_DATA.Set(w)
	}
	return b.sendHeader(hdr)
}

// ReadDCS asks the panel for len(buf) bytes in reply to cmd. It ports
// mipi_dsi_hal_host_gen_read_short_packet: set the maximum return size,
// let the panel drive the lane back (bus turnaround, BTA), send the read
// request, then drain the read FIFO.
func (b *Bus) ReadDCS(cmd byte, buf []byte) error {
	if err := b.sendHeader(header(b.vc, dtSetMaxReturn, byte(len(buf)), byte(len(buf)>>8))); err != nil {
		return err
	}
	host.SetMODE_CFG_CMD_VIDEO_MODE(1)
	host.SetPCKHDL_CFG_BTA_EN(1)
	host.SetGEN_VCID_RX(uint32(b.vc))
	if err := b.sendHeader(header(b.vc, dtDCSRead0, cmd, 0)); err != nil {
		return err
	}
	if !waitFor(50*time.Millisecond, func() bool { return host.GetCMD_PKT_STATUS_GEN_RD_CMD_BUSY() == 0 }) {
		return ErrReadEmpty
	}
	if !waitFor(50*time.Millisecond, func() bool { return host.GetCMD_PKT_STATUS_GEN_PLD_R_EMPTY() == 0 }) {
		return ErrReadEmpty
	}
	got := 0
	for host.GetCMD_PKT_STATUS_GEN_PLD_R_EMPTY() == 0 {
		w := host.GEN_PLD_DATA.Get()
		for i := 0; i < 4; i++ {
			if got < len(buf) {
				buf[got] = byte(w >> (8 * i))
				got++
			}
		}
	}
	return nil
}

func (b *Bus) sendHeader(hdr uint32) error {
	if !waitFor(10*time.Millisecond, func() bool { return host.GetCMD_PKT_STATUS_GEN_CMD_FULL() == 0 }) {
		return ErrFIFO
	}
	host.GEN_HDR.Set(hdr)
	return nil
}

// The D-PHY's own registers sit behind a test interface. PHY_TST_CTRL0 bit 1
// is the test clock and bit 0 the clear line; PHY_TST_CTRL1 has the data in
// bits 7:0, the data out in 15:8 and the "this is an address" flag in bit 16.
// An address is latched on the falling edge of the clock, data on the rising
// edge.
func (b *Bus) phyWrite(reg, val uint8) {
	host.PHY_TST_CTRL0.Set(0)
	host.PHY_TST_CTRL1.Set(1<<16 | uint32(reg))
	host.PHY_TST_CTRL0.Set(1 << 1)
	host.PHY_TST_CTRL0.Set(0)
	host.PHY_TST_CTRL1.Set(uint32(val))
	host.PHY_TST_CTRL0.Set(1 << 1)
	host.PHY_TST_CTRL0.Set(0)
}

// PHYRead reads a D-PHY register, for checking the PLL setting. It is the
// address half of phyWrite, then a look at the data-out byte.
func (b *Bus) PHYRead(reg uint8) uint8 {
	host.PHY_TST_CTRL0.Set(0)
	host.PHY_TST_CTRL1.Set(1<<16 | uint32(reg))
	host.PHY_TST_CTRL0.Set(1 << 1)
	host.PHY_TST_CTRL0.Set(0)
	v := uint8(host.PHY_TST_CTRL1.Get() >> 8)
	host.PHY_TST_CTRL1.Set(0)
	return v
}

// waitFor polls cond until it is true or the time runs out. IDF waits
// forever on most of these; a deadline turns a hang into an error message.
func waitFor(limit time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(limit)
	for !cond() {
		if time.Now().After(deadline) {
			return false
		}
	}
	return true
}

// DumpRegisters prints the DSI, clock and LDO registers in the same
// "REGDUMP <tag> <block> <name> <addr> <value>" format as the IDF
// reg_dump.c, so the two dumps can be compared with p4/cmd/regdiff.
func DumpRegisters(tag string) {
	println("REGDUMP", tag, "BEGIN")
	for _, r := range dumpRegs {
		// The DMA block faults on reads until NewVideo turns its clock on.
		if r.block == "DW_GDMA" && lliAddr == 0 {
			continue
		}
		v := (*volatile.Register32)(unsafe.Pointer(uintptr(r.addr))).Get()
		println("REGDUMP", tag, r.block, r.name, hex32(r.addr), hex32(v))
	}
	println("REGDUMP", tag, "END")
}

// hex32 formats like C's "0x%08lX" without pulling in fmt.
func hex32(v uint32) string {
	const digits = "0123456789ABCDEF"
	var s [10]byte
	s[0], s[1] = '0', 'x'
	for i := 9; i >= 2; i-- {
		s[i] = digits[v&0xF]
		v >>= 4
	}
	return string(s[:])
}
