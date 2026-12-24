package dsi

import "testing"

// The expected values below were read from the Guition board while the
// vendor's IDF 5.5.1 esp_draw_bit demo was running (esp_draw_bit/regdump.txt,
// chip revision v1.3). If these pass, the Go driver programs the same numbers.

func TestPLLMatchesIDF(t *testing.T) {
	pll, err := ComputePLL(phyRefMHz(103), JC4880P443.LaneMbps)
	if err != nil {
		t.Fatal(err)
	}
	if pll.M != 50 || pll.N != 2 || pll.LaneMbps != 500 {
		t.Errorf("PLL = %+v, want M=50 N=2 at 500 Mbps", pll)
	}
	// PHYDUMP: reg 0x17 = N-1, reg 0x18 reads back (M-1)&0x1F, reg 0x44 = sel<<1.
	if got := pll.N - 1; got != 0x01 {
		t.Errorf("PHY 0x17 = %#x, dump has 0x01", got)
	}
	if got := (pll.M - 1) & 0x1F; got != 0x11 {
		t.Errorf("PHY 0x18 = %#x, dump has 0x11", got)
	}
	if got := pll.HSFreqSel << 1; got != 0x0E {
		t.Errorf("PHY 0x44 = %#x, dump has 0x0E", got)
	}
}

func TestPLLRange(t *testing.T) {
	if _, err := ComputePLL(phyRefMHz(103), 79); err != ErrLaneRate {
		t.Errorf("79 Mbps: err = %v", err)
	}
	for _, mbps := range []uint32{80, 333, 1000, 1500} {
		pll, err := ComputePLL(phyRefMHz(103), mbps)
		if err != nil {
			t.Fatalf("%d Mbps: %v", mbps, err)
		}
		if pll.LaneMbps > mbps || pll.M%2 != 0 {
			t.Errorf("%d Mbps: got %+v", mbps, pll)
		}
	}
}

func TestClocksMatchIDF(t *testing.T) {
	div, mhz, err := DPIDivider(dpiSrcMHz, JC4880P443.PixelMHz)
	if err != nil {
		t.Fatal(err)
	}
	// PERI_CLK_CTRL03 = 0x6A3: divider field (bits 15:8) holds div-1 = 6.
	if div != 7 || mhz != 34 {
		t.Errorf("DPI divider = %d (%d MHz), want 7 (34 MHz)", div, mhz)
	}
	to, esc := ClockDividers(JC4880P443.LaneMbps)
	// CLKMGR_CFG = 0x603: timeout divider 6 (bits 15:8), escape divider 3.
	if got := to<<8 | esc; got != 0x603 {
		t.Errorf("CLKMGR_CFG = %#x, dump has 0x603", got)
	}
}

func TestHostTimingMatchesIDF(t *testing.T) {
	c := JC4880P443
	_, mhz, _ := DPIDivider(dpiSrcMHz, c.PixelMHz)
	ht := ComputeHostTiming(c.Timing, 500, mhz)
	want := HostTiming{
		HSA: 0x16, HBP: 0x4D, HLine: 0x422, // VID_HSA/HBP/HLINE_TIME
		VSA: 2, VBP: 8, VActive: 0x320, VFP: 0xA6, // VID_V*_LINES
		PacketPixels: 0x1E0, // VID_PKT_SIZE
	}
	if ht != want {
		t.Errorf("host timing\n got %+v\nwant %+v", ht, want)
	}
}

func TestBridgeTimingMatchesIDF(t *testing.T) {
	h0, h1, v0, v1 := JC4880P443.Timing.bridgeRegs()
	if h0 != 0x01E00240 || h1 != 0x000C002A || v0 != 0x032003D0 || v1 != 0x00020008 {
		t.Errorf("bridge = %08X %08X %08X %08X, dump has 01E00240 000C002A 032003D0 00020008",
			h0, h1, v0, v1)
	}
}

func TestEncodeDCSWrite(t *testing.T) {
	var w [maxPayload/4 + 1]uint32

	// Display on, no parameter. The dump's last GEN_HDR was 0x2905.
	if hdr, n := encodeDCSWrite(0, 0x29, nil, w[:]); hdr != 0x2905 || n != 0 {
		t.Errorf("0x29: hdr %#x n %d", hdr, n)
	}
	// Sleep out as the vendor table sends it: one zero parameter.
	if hdr, n := encodeDCSWrite(0, 0x11, []byte{0x00}, w[:]); hdr != 0x001115 || n != 0 {
		t.Errorf("0x11: hdr %#x n %d", hdr, n)
	}
	// Page select: 6 bytes in two words, byte count 6 in the header.
	hdr, n := encodeDCSWrite(0, 0xFF, []byte{0x77, 0x01, 0x00, 0x00, 0x13}, w[:])
	if hdr != 0x000639 || n != 2 || w[0] != 0x000177FF || w[1] != 0x00001300 {
		t.Errorf("0xFF: hdr %#x n %d words %#x %#x", hdr, n, w[0], w[1])
	}
	// Two parameters is already a long write (3 bytes).
	hdr, n = encodeDCSWrite(1, 0xC0, []byte{0x63, 0x00}, w[:])
	if hdr != 0x000379 || n != 1 || w[0] != 0x000063C0 {
		t.Errorf("0xC0: hdr %#x n %d word %#x", hdr, n, w[0])
	}
}

// Revision 3 has a 40 MHz reference, where 500 Mbps needs another divider.
func TestRevision3(t *testing.T) {
	// v1.3 and v3.1, as the bits lie in the eFuse word.
	for word, want := range map[uint32]uint32{1<<4 | 3: 103, 3<<4 | 1: 301, 1<<23 | 1<<4: 500} {
		if got := chipRevision(word); got != want {
			t.Errorf("chipRevision(%#x) = %d, want %d", word, got, want)
		}
	}
	if phyRefMHz(103) != 20 || phyRefMHz(299) != 20 || phyRefMHz(300) != 40 {
		t.Error("wrong reference clock")
	}
	pll, err := ComputePLL(phyRefMHz(301), 500)
	if err != nil || pll.M != 50 || pll.N != 4 || pll.LaneMbps != 500 {
		t.Errorf("PLL %+v, %v, want 40 MHz * 50 / 4", pll, err)
	}
}

func TestWaveshareTiming(t *testing.T) {
	c := WaveshareP4LCD43
	_, mhz, err := DPIDivider(dpiSrcMHz, c.PixelMHz)
	tm := c.Timing
	total := (tm.HSync + tm.HBackPorch + tm.HActive + tm.HFrontPorch) * (tm.VSync + tm.VBackPorch + tm.VActive + tm.VFrontPorch)
	if hz := mhz * 1_000_000 / total; err != nil || hz != 59 {
		t.Errorf("%d frames a second, %v, want 59.9", hz, err)
	}
}
