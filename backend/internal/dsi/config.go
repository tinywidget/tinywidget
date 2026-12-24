// Package dsi drives the ESP32-P4's MIPI-DSI host, the serial display link
// of boards with a 480x800 ST7701 panel.
//
// It is a port of ESP-IDF v5.5.1 (esp_lcd/dsi and hal/mipi_dsi_*). The files
// without a build tag hold the arithmetic: PLL, clock dividers, video timing
// and packet encoding. They run on the desktop too, so `go test` can check
// them against a register dump taken from the working IDF firmware. The files
// tagged esp32p4 do the register writes.
package dsi

import "errors"

// Timing describes one video frame in pixels and lines, the way a panel's
// datasheet gives it. "Porch" is the blank time before or after the picture.
type Timing struct {
	HSync, HBackPorch, HActive, HFrontPorch uint32 // pixels
	VSync, VBackPorch, VActive, VFrontPorch uint32 // lines
}

// Config is what a board tells the driver about its display link.
type Config struct {
	Lanes    uint32 // data lanes, 1 or 2
	LaneMbps uint32 // bit rate per lane, 80..1500
	PixelMHz uint32 // pixel (DPI) clock the panel wants
	Timing   Timing
}

// JC4880P443 is the Guition 4.3" board: ST7701, 2 lanes at 500 Mbps, 34 MHz
// pixel clock. Values from the vendor's esp_lcd_st7701.h and main.c.
var JC4880P443 = Config{
	Lanes:    2,
	LaneMbps: 500,
	PixelMHz: 34,
	Timing: Timing{
		HSync: 12, HBackPorch: 42, HActive: 480, HFrontPorch: 42,
		VSync: 2, VBackPorch: 8, VActive: 800, VFrontPorch: 166,
	},
}

// WaveshareP4LCD43 is the Waveshare ESP32-P4-WIFI6-Touch-LCD-4.3: ST7701, 2
// lanes at 500 Mbps, 30 MHz pixel clock. Values from the vendor's
// esp32_p4_wifi6_touch_lcd_4_3.c.
var WaveshareP4LCD43 = Config{
	Lanes:    2,
	LaneMbps: 500,
	PixelMHz: 30,
	Timing: Timing{
		HSync: 12, HBackPorch: 42, HActive: 480, HFrontPorch: 42,
		VSync: 8, VBackPorch: 2, VActive: 800, VFrontPorch: 60,
	},
}

// PLL_F240M is divided down to the pixel clock, as IDF does by default.
const dpiSrcMHz = 240

// chipRevision gets the chip's revision, such as 103 for v1.3, from the eFuse
// word RD_MAC_SYS_2.
func chipRevision(sys2 uint32) uint32 {
	return ((sys2>>23&1)<<2|sys2>>4&3)*100 + sys2&0xF
}

// phyRefMHz is the clock that feeds the D-PHY's PLL. Up to revision 2 that is
// PLL_F20M. From revision 3 on it has a clock selection of its own, where IDF
// picks the 40 MHz crystal.
func phyRefMHz(revision uint32) uint32 {
	if revision >= 300 {
		return 40
	}
	return 20
}

// Timeout and escape clocks are carved out of the lane byte clock.
const (
	timeoutClockMHz = 10
	escapeClockMHz  = 18
)

var (
	ErrLaneRate  = errors.New("dsi: lane bit rate out of range (80..1500 Mbps)")
	ErrLanes     = errors.New("dsi: lanes must be 1 or 2")
	ErrNoPLL     = errors.New("dsi: no PLL setting reaches that lane rate")
	ErrPixelRate = errors.New("dsi: pixel clock out of range")
)

// PLL holds the D-PHY PLL setting. The lane rate is Ref * M / N.
type PLL struct {
	M, N      uint32
	HSFreqSel uint8  // PHY register 0x44 range code, see hsFreqRanges
	LaneMbps  uint32 // the rate M and N really give
}

// ComputePLL ports mipi_dsi_hal_configure_phy_pll. It walks every divider N
// that keeps Ref/N between 5 and 40 MHz and keeps the even multiplier M that
// lands closest to the wanted rate without going over.
func ComputePLL(refMHz, laneMbps uint32) (PLL, error) {
	if laneMbps < 80 || laneMbps > 1500 {
		return PLL{}, ErrLaneRate
	}
	minN := refMHz / 40
	if minN < 1 {
		minN = 1
	}
	maxN := refMHz / 5
	best := PLL{}
	bestDelta := uint32(1 << 31)
	for n := minN; n <= maxN; n++ {
		m := laneMbps * n / refMHz
		if m&1 != 0 { // the PHY wants an even M
			continue
		}
		got := refMHz * m / n
		if got > laneMbps {
			continue
		}
		if delta := laneMbps - got; delta < bestDelta {
			bestDelta = delta
			best = PLL{M: m, N: n}
			if delta == 0 {
				break
			}
		}
	}
	if best.M == 0 {
		return PLL{}, ErrNoPLL
	}
	best.LaneMbps = refMHz * best.M / best.N
	// IDF picks the range from the requested rate, not the achieved one.
	best.HSFreqSel = hsFreqRange(laneMbps)
	return best, nil
}

// hsFreqRanges is soc_mipi_dsi_phy_pll_ranges: the lowest rate of each band
// and the code PHY register 0x44 wants for it.
var hsFreqRanges = [...]struct {
	from uint16
	code uint8
}{
	{80, 0x00}, {90, 0x10}, {100, 0x20}, {110, 0x01}, {130, 0x11}, {140, 0x21},
	{150, 0x02}, {170, 0x12}, {180, 0x22}, {200, 0x03}, {220, 0x13}, {240, 0x23},
	{250, 0x04}, {270, 0x14}, {300, 0x05}, {330, 0x15}, {360, 0x25}, {400, 0x06},
	{450, 0x16}, {500, 0x07}, {550, 0x17}, {600, 0x08}, {650, 0x18}, {700, 0x09},
	{750, 0x19}, {800, 0x29}, {850, 0x39}, {900, 0x0A}, {950, 0x1A}, {1000, 0x2A},
	{1050, 0x3A}, {1100, 0x0B}, {1150, 0x1B}, {1200, 0x2B}, {1250, 0x3B},
	{1300, 0x0C}, {1350, 0x1C}, {1400, 0x2C}, {1450, 0x3C},
}

func hsFreqRange(mbps uint32) uint8 {
	code := hsFreqRanges[0].code
	for _, r := range hsFreqRanges {
		if mbps < uint32(r.from) {
			break
		}
		code = r.code
	}
	return code
}

// DPIDivider ports mipi_dsi_hal_host_dpi_calculate_divider: integer divide
// of the 240 MHz source, rounding the pixel clock up rather than down.
func DPIDivider(srcMHz, wantMHz uint32) (div, gotMHz uint32, err error) {
	if wantMHz == 0 || wantMHz > srcMHz {
		return 0, 0, ErrPixelRate
	}
	div = srcMHz / wantMHz
	if div > 256 { // the divider field is 8 bits, holding div-1
		return 0, 0, ErrPixelRate
	}
	return div, srcMHz / div, nil
}

// ClockDividers returns the CLKMGR_CFG timeout and escape dividers. Both
// divide the lane byte clock (lane rate / 8).
func ClockDividers(laneMbps uint32) (timeoutDiv, escapeDiv uint32) {
	byteMHz := laneMbps / 8
	return byteMHz / timeoutClockMHz, byteMHz / escapeClockMHz
}

// HostTiming is the video timing in the units the DSI host counts:
// horizontal values in lane byte clocks, vertical values in lines.
type HostTiming struct {
	HSA, HBP, HLine        uint32
	VSA, VBP, VActive, VFP uint32
	PacketPixels           uint32 // pixels per video packet (one line)
}

// ComputeHostTiming ports mipi_dsi_hal_host_dpi_set_horizontal_timing. The
// host counts horizontal time in byte clocks of the lane, so each pixel
// count is scaled by laneMbps / pixelMHz / 8. IDF does this in float32 and
// truncates each term before adding them up for the line length; matching
// that exactly makes our registers equal IDF's.
func ComputeHostTiming(t Timing, laneMbps, pixelMHz uint32) HostTiming {
	ratio := float32(laneMbps) / float32(pixelMHz) / 8
	scale := func(px uint32) uint32 { return uint32(float32(px) * ratio) }
	hsa, hbp, act, hfp := scale(t.HSync), scale(t.HBackPorch), scale(t.HActive), scale(t.HFrontPorch)
	return HostTiming{
		HSA:          hsa,
		HBP:          hbp,
		HLine:        hsa + hbp + act + hfp,
		VSA:          t.VSync,
		VBP:          t.VBackPorch,
		VActive:      t.VActive,
		VFP:          t.VFrontPorch,
		PacketPixels: t.HActive,
	}
}

// Bridge timing registers, in plain pixels and lines. Each pair is packed
// as high<<16 | low, matching DPI_H_CFG0/1 and DPI_V_CFG0/1.
func (t Timing) bridgeRegs() (h0, h1, v0, v1 uint32) {
	htotal := t.HSync + t.HBackPorch + t.HActive + t.HFrontPorch
	vtotal := t.VSync + t.VBackPorch + t.VActive + t.VFrontPorch
	return t.HActive<<16 | htotal, t.HSync<<16 | t.HBackPorch,
		t.VActive<<16 | vtotal, t.VSync<<16 | t.VBackPorch
}
