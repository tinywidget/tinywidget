package bench

import tw "github.com/tinywidget/tinywidget"

// Board is what the backends' boards have in common.
type Board interface {
	tw.Display
	tw.Pointer
	tw.Blitter
	// Stats returns how many frames the display has shown, and how many times
	// it ran out of pixels in the middle of one.
	Stats() (frames, underruns uint32)
}
