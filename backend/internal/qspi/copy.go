package qspi

import "unsafe"

// CopyRow copies pixels with the CPU, two at a time where it can. TinyGo
// 0.45.0's copy takes 1.7 times as long in the ESP32-S3's PSRAM.
func CopyRow(dst, src []uint16) {
	n := min(len(dst), len(src))
	if n > 0 && uintptr(unsafe.Pointer(&dst[0]))&2 != 0 {
		dst[0] = src[0]
		dst, src, n = dst[1:], src[1:], n-1
	}
	if n < 2 {
		if n == 1 {
			dst[0] = src[0]
		}
		return
	}
	to := unsafe.Slice((*uint32)(unsafe.Pointer(&dst[0])), n/2)
	if uintptr(unsafe.Pointer(&src[0]))&2 == 0 {
		for i, v := range unsafe.Slice((*uint32)(unsafe.Pointer(&src[0])), n/2) {
			to[i] = v
		}
	} else {
		// The words of src lie across those of dst. The first pixel, the
		// words after it, and the last pixel if n is even.
		half := uint32(src[0])
		words := unsafe.Slice((*uint32)(unsafe.Pointer(&src[1])), (n-1)/2)
		for i, v := range words {
			to[i] = half | v<<16
			half = v >> 16
		}
		if len(words) < len(to) {
			to[len(to)-1] = half | uint32(src[n-1])<<16
		}
	}
	if n%2 == 1 {
		dst[n-1] = src[n-1]
	}
}
