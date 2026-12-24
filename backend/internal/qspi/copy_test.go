package qspi

import "testing"

func TestCopyRow(t *testing.T) {
	src := make([]uint16, 40)
	for i := range src {
		src[i] = uint16(i + 1)
	}
	for from := range 4 {
		for to := range 4 {
			for n := range 30 {
				dst := make([]uint16, 40)
				CopyRow(dst[to:to+n], src[from:from+n])
				for i, v := range dst {
					want := uint16(0)
					if i >= to && i < to+n {
						want = src[from+i-to]
					}
					if v != want {
						t.Fatalf("from %d to %d, %d pixels: pixel %d is %d, want %d", from, to, n, i, v, want)
					}
				}
			}
		}
	}
}
