package dsi

import "testing"

// Expected values are the DW-GDMA channel registers from the IDF dump while
// the demo was streaming (channel 0 is the "CH1" register block).

func TestDMAWordsMatchIDF(t *testing.T) {
	if got := dmaCtlLo(); got != 0x001E1B41 {
		t.Errorf("CTL0 = %#08x, dump has 0x001E1B41", got)
	}
	// The dump caught the item after the hardware had cleared "valid".
	if got := dmaCtlHi(false); got != 0x400F87C0 {
		t.Errorf("CTL1 = %#08x, dump has 0x400F87C0", got)
	}
	if got := dmaCtlHi(true); got != 0xC00F87C0 {
		t.Errorf("CTL1 valid = %#08x, want 0xC00F87C0", got)
	}
	if got := dmaCfgLo(); got != 0x0000000F {
		t.Errorf("CFG0 = %#08x, dump has 0x0000000F", got)
	}
	if got := dmaCfgHi(); got != 0x0A020001 {
		t.Errorf("CFG1 = %#08x, dump has 0x0A020001", got)
	}
}

func TestFrameWords(t *testing.T) {
	n := frameWords(JC4880P443.Timing, 16)
	// BLOCK_TS0 = 0x176FF holds words-1; the bridge's RAW_NUM_CFG = 0x17700.
	if n != 0x17700 {
		t.Errorf("frame = %#x words, dump has 0x17700", n)
	}
}
