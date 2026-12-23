// Package ppa uses the ESP32-P4's Pixel Processing Accelerator to copy
// rectangles of RGB565 pixels between buffers without the CPU touching them.
//
// The PPA has no memory access of its own: a separate engine, the 2D-DMA,
// feeds it pixels and stores what comes out. So one copy means setting up
// two DMA channels (one each way) and the PPA's "scale, rotate, mirror"
// unit, here with scale 1 and no rotation.
//
// It is a port of the parts of ESP-IDF v5.5.1 that ppa_do_scale_rotate_mirror
// needs (esp_driver_ppa, dma2d.c and their hal headers), plus the plain
// memory-to-memory 2D-DMA copy of esp_async_fbcpy.c.
package ppa

import "errors"

var (
	ErrBounds  = errors.New("ppa: rectangle outside the image")
	ErrTimeout = errors.New("ppa: copy did not finish")
	ErrDMA     = errors.New("ppa: 2D-DMA rejected the descriptor")
)

// Image is a block of RGB565 pixels, row after row. For the output of a copy,
// Pix should start on a 64-byte boundary and rows should be a multiple of
// 32 pixels, so that no CPU cache line is shared with other data.
type Image struct {
	Pix  []uint16
	W, H int
}

// Engine chooses the hardware that does a copy.
type Engine uint8

const (
	// SRM is the PPA's scale, rotate and mirror unit. It works in blocks of
	// 18 x 18 pixels, which means many short memory accesses.
	SRM Engine = iota
	// DMA leaves the PPA out: the 2D-DMA copies memory to memory, line by
	// line. It can't change the pixels on the way.
	DMA
)

// maxDim is the largest picture side the 14-bit descriptor fields can hold.
const maxDim = 1<<14 - 1

// check reports whether a w x h block at (x, y) lies inside the image.
func (m Image) check(x, y, w, h int) error {
	if m.W > maxDim || m.H > maxDim || len(m.Pix) < m.W*m.H ||
		x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > m.W || y+h > m.H {
		return ErrBounds
	}
	return nil
}

// desc is a 2D-DMA descriptor (dma2d_descriptor_align8_t): which block of
// which picture to move. The hardware reads it from memory.
type desc [6]uint32

const (
	descEnable2D = 1 << 29
	descLast     = 1 << 30
	descOwnerDMA = 1 << 31

	pixel2Bytes = 3 // pbyte code for 16-bit pixels
)

// makeDesc describes the w x h block at (x, y) of a picW x picH picture
// starting at address buf.
func makeDesc(buf uint32, picW, picH, x, y, w, h int) desc {
	return desc{
		uint32(h) | uint32(w)<<14 | descEnable2D | descLast | descOwnerDMA,
		uint32(picH) | uint32(picW)<<14 | pixel2Bytes<<28,
		uint32(y) | uint32(x)<<14, // mode 0: a single block
		buf,
		0, // no next descriptor
		0,
	}
}
