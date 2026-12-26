//go:build rk3506

// Package lyra runs tinywidget apps on the Luckfox Lyra Zero W (RK3506)
// without an operating system, on an 800x480 Raspberry Pi 7" display or one
// that works like it. The display stands on its side, so the app has 480x800.
//
// Build with tools/build.sh of the tinygo_rk3506 repository, which has to be
// next to tinywidget.
package lyra

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"

	"tinygo_rk3506/display"
)

// Board is the display and the pointer of an app.
type Board struct {
	// LeftUp says which side of the display is up: its left or its right.
	LeftUp bool

	// Turning is the time that Show has spent on turning the picture. In the
	// part Waiting, the 2D engine did the work and other goroutines could run.
	Turning, Waiting time.Duration

	d       *display.Display
	engine  *display.Turner // nil if the CPU has to do it
	w, h    int
	pix     []uint16     // what the app draws in, upright
	missing []paint.Rect // what the display's hidden picture lacks
	x, y    int
	down    bool
}

// Open starts the display.
func Open() (*Board, error) {
	d, err := display.Open()
	if err != nil {
		return nil, err
	}
	engine, err := display.OpenTurner()
	if err != nil {
		println("lyra:", err.Error(), "- the CPU turns the picture")
	}
	return &Board{d: d, engine: engine, w: d.H, h: d.W, pix: make([]uint16, d.W*d.H), missing: make([]paint.Rect, 0, 16)}, nil
}

func (b *Board) Size() (w, h int) { return b.w, b.h }
func (b *Board) Sizes() *tw.Sizes { return &tw.Regular }

// Back is always the same picture. The display's own two are only written.
func (b *Board) Back() []uint16 { return b.pix }

// Show turns what changed into the display's hidden picture, which becomes
// visible at the next frame. The app can draw meanwhile, so Show waits for
// the frame before, not for this one.
func (b *Board) Show(changed []paint.Rect) error {
	if err := b.d.Wait(); err != nil {
		return err
	}
	start := time.Now()
	to := b.d.Frame()
	for _, r := range changed {
		b.turn(to, r)
	}
	for _, r := range b.missing {
		if !covered(r, changed) {
			b.turn(to, r)
		}
	}
	b.missing = append(b.missing[:0], changed...)
	b.d.Flip()
	b.Turning += time.Since(start)
	return nil
}

func covered(r paint.Rect, by []paint.Rect) bool {
	for _, o := range by {
		if o.Covers(r) {
			return true
		}
	}
	return false
}

// turn copies r of the app's picture to the display's.
// It returns when that is done, because the app goes on drawing in its own.
func (b *Board) turn(to []uint16, r paint.Rect) {
	if b.engine != nil {
		err := b.engine.Start(to, b.pix, b.w, b.h, r.X0, r.Y0, r.X1, r.Y1, b.LeftUp)
		if err == nil {
			start := time.Now()
			err = b.engine.Wait()
			b.Waiting += time.Since(start)
		}
		if err == nil {
			return
		}
		println("lyra:", err.Error(), "- the CPU turns the picture from now on")
		b.engine = nil
	}
	display.Turn(to, b.pix, b.w, b.h, r.X0, r.Y0, r.X1, r.Y1, b.LeftUp)
}

// Read returns where the finger is.
func (b *Board) Read() (x, y int, down bool, err error) {
	x, y, down, err = b.d.Touch()
	if err != nil {
		return b.x, b.y, b.down, err
	}
	if b.down = down; down {
		if b.LeftUp {
			b.x, b.y = b.w-1-y, x
		} else {
			b.x, b.y = y, b.h-1-x
		}
	}
	return b.x, b.y, b.down, nil
}
