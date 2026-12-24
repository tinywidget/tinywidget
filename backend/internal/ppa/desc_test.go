package ppa

import "testing"

func TestMakeDesc(t *testing.T) {
	d := makeDesc(0x48000000, 480, 1152, 5, 700, 470, 100)
	field := func(word, shift, bits int) int { return int(d[word]>>shift) & (1<<bits - 1) }
	for _, c := range []struct {
		name      string
		got, want int
	}{
		{"vb", field(0, 0, 14), 100},
		{"hb", field(0, 14, 14), 470},
		{"flags", field(0, 28, 4), 0b1110}, // owner, last, 2D; no error
		{"va", field(1, 0, 14), 1152},
		{"ha", field(1, 14, 14), 480},
		{"pbyte", field(1, 28, 4), 3},
		{"y", field(2, 0, 14), 700},
		{"x", field(2, 14, 14), 5},
		{"buffer", int(d[3]), 0x48000000},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	m := Image{Pix: make([]uint16, 64*10), W: 64, H: 10}
	if err := m.check(0, 0, 64, 10); err != nil {
		t.Error("whole image rejected:", err)
	}
	for _, r := range [][4]int{{-1, 0, 4, 4}, {61, 0, 4, 4}, {0, 7, 4, 4}, {0, 0, 0, 4}} {
		if m.check(r[0], r[1], r[2], r[3]) == nil {
			t.Errorf("%v accepted", r)
		}
	}
}
