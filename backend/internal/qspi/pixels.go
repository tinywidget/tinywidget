// Package qspi sends pictures to a display over four data lines, with the
// ESP32-S3's SPI2 and DMA.
package qspi

import "unsafe"

// chunk is how many pixels go out at a time: 16 rows of 320. They pass
// through internal memory, because the display wants the high byte of a pixel
// first, and because the PSRAM can't always keep up with the DMA.
const chunk = 16 * 320

// swapBytes copies src to dst with the two bytes of each pixel swapped. Both
// must start at an even pixel; it copies two at a time. It returns how many
// 32-bit words it wrote.
func swapBytes(dst []uint32, src []uint16) int {
	n := (len(src) + 1) / 2
	if n == 0 {
		return 0
	}
	from := unsafe.Slice((*uint32)(unsafe.Pointer(&src[0])), len(src)/2)
	dst = dst[:n]
	for i, v := range from {
		dst[i] = v&0x00FF00FF<<8 | v>>8&0x00FF00FF
	}
	if len(src)%2 == 1 {
		v := uint32(src[len(src)-1])
		dst[n-1] = v&0xFF<<8 | v>>8
	}
	return n
}

// descriptor is an item of the DMA's list (dma_descriptor_t): sizes and
// flags, the data, and the next item.
type descriptor struct {
	flags uint32
	data  uint32
	next  uint32
}

const (
	maxItem = 4092 // bytes in an item: 12 bits, and whole words

	flagEOF = 1 << 30 // the last item
	flagDMA = 1 << 31 // the DMA owns it
)

// link fills list for sending the bytes at data. listAt is the address of
// list. It returns how many items it used.
func link(list []descriptor, listAt, data uint32, bytes int) int {
	return makeList(list, listAt, data, bytes, maxItem, true)
}

// linkCopy is link for one side of a copy, in items of whole blocks. The side
// that receives has no lengths yet.
func linkCopy(list []descriptor, listAt, data uint32, bytes int, sends bool) int {
	return makeList(list, listAt, data, bytes, copyItem, sends)
}

func makeList(list []descriptor, listAt, data uint32, bytes, most int, sends bool) int {
	i := 0
	for ; bytes > 0; i++ {
		n := min(bytes, most)
		list[i] = descriptor{flags: flagDMA | uint32(n+3)&^3, data: data} // the size of the memory is in words
		if sends {
			list[i].flags |= uint32(n) << 12
		}
		bytes -= n
		data += uint32(n)
		if bytes > 0 {
			list[i].next = listAt + uint32(i+1)*uint32(unsafe.Sizeof(descriptor{}))
		} else if sends {
			list[i].flags |= flagEOF
		}
	}
	return i
}

// Block is what the start and the size of a CopyBlock must be a multiple of,
// in bytes: how much the DMA moves to or from the PSRAM at a time.
const Block = 64

const (
	copyItem  = 4095 &^ (Block - 1)
	copyItems = 80 // 315 KB; a screen of 320x480 is 300 KB
)
