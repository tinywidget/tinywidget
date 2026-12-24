package qspi

import "testing"

func TestSwapBytes(t *testing.T) {
	dst := make([]uint32, 3)
	for i := range dst {
		dst[i] = 0xEEEEEEEE
	}
	if n := swapBytes(dst, []uint16{0x1234, 0xABCD, 0x00FF}); n != 2 {
		t.Errorf("wrote %d words, want 2", n)
	}
	if dst[0] != 0xCDAB3412 || dst[1] != 0xFF00 || dst[2] != 0xEEEEEEEE {
		t.Errorf("got %x", dst)
	}
	if swapBytes(dst, nil) != 0 {
		t.Error("wrote something for nothing")
	}
}

func TestLink(t *testing.T) {
	list := make([]descriptor, 3)
	const at, data = 0x3FC90000, 0x3FCA0000
	if n := link(list, at, data, chunk*2); n != 3 {
		t.Fatalf("used %d items, want 3", n)
	}
	want := []descriptor{
		{1<<31 | 4092<<12 | 4092, data, at + 12},
		{1<<31 | 4092<<12 | 4092, data + 4092, at + 24},
		{1<<31 | 1<<30 | 2056<<12 | 2056, data + 8184, 0},
	}
	for i := range want {
		if list[i] != want[i] {
			t.Errorf("item %d: %x, want %x", i, list[i], want[i])
		}
	}
	if n := link(list, at, data, 6); n != 1 || list[0] != (descriptor{1<<31 | 1<<30 | 6<<12 | 8, data, 0}) {
		t.Errorf("short: %d items, %x", n, list[0])
	}
}

func TestLinkCopy(t *testing.T) {
	list := make([]descriptor, copyItems)
	n := linkCopy(list, 0x3FC90000, 0x3D000000, 320*480*2, false)
	total := uint32(0)
	for i, d := range list[:n] {
		size := d.flags & 0xFFF
		if d.data != 0x3D000000+total || size%Block != 0 || d.flags>>12&0xFFF != 0 || d.flags&flagEOF != 0 {
			t.Fatalf("item %d: %x", i, d)
		}
		total += size
	}
	if total != 320*480*2 || list[n-1].next != 0 {
		t.Errorf("%d bytes in %d items", total, n)
	}
	if n := linkCopy(list, 0x3FC90000, 0x3D000000, 4096, true); n != 2 || list[1].flags != 1<<31|1<<30|64<<12|64 {
		t.Errorf("%d items, the last %x", n, list[1])
	}
}
