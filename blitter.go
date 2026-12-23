package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// Blitter is a Display that has memory for layers and a fast way to copy
// them, such as DMA. Scroll views use it. Without it the CPU does the work.
type Blitter interface {
	// NewLayer returns memory for w x h pixels, or nil if there is none left.
	NewLayer(w, h int) []uint16
	// Flush is called after the CPU has drawn in r of a layer.
	Flush(img paint.Image, r paint.Rect)
	// Copy copies from of a layer to x, y of the hidden framebuffer. The CPU
	// may have drawn there before, and may draw on top afterwards.
	Copy(dst paint.Image, x, y int, src paint.Image, from paint.Rect) error
}

// softBlitter is a Blitter for displays that aren't one.
type softBlitter struct{}

func (softBlitter) NewLayer(w, h int) []uint16    { return make([]uint16, w*h) }
func (softBlitter) Flush(paint.Image, paint.Rect) {}

func (softBlitter) Copy(dst paint.Image, x, y int, src paint.Image, from paint.Rect) error {
	for i := range from.H() {
		copy(dst.Pix[(y+i)*dst.W+x:][:from.W()], src.Pix[(from.Y0+i)*src.W+from.X0:])
	}
	return nil
}
