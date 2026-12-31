//go:build cortexa

// Package radxa runs tinywidget apps on the Radxa ZERO 3E (RK3566) without an
// operating system, on a monitor at its HDMI port. The app is as big as the
// monitor's picture. Mice, keyboards and game controllers work through package
// usbinput.
//
// Build with tools/build.sh of the tinygo_rk3566 repository, which has to be next
// to tinywidget. Built for a55virt, it runs in QEMU.
package radxa

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"

	"tinygo_rk3566/display"
)

// Board is the monitor. It has no touchscreen, so Read never sees a finger.
type Board struct {
	// Copying is the time that Show has spent on copying.
	Copying time.Duration

	d       *display.Display
	pix     []uint16     // what the app draws in
	missing []paint.Rect // what the monitor's hidden picture lacks
}

// Open makes the CPU fast and starts the monitor.
func Open() (*Board, error) {
	if err := fast(); err != nil {
		println("radxa:", err.Error(), "- the CPU stays slow")
	}
	d, err := display.Open()
	if err != nil {
		return nil, err
	}
	return &Board{d: d, pix: make([]uint16, d.W*d.H), missing: make([]paint.Rect, 0, 16)}, nil
}

func (b *Board) Size() (w, h int) { return b.d.W, b.d.H }
func (b *Board) Sizes() *tw.Sizes { return &tw.Regular }

// Back is always the same picture. The monitor's own two are only written.
func (b *Board) Back() []uint16 { return b.pix }

// Show copies what changed into the monitor's hidden picture, which becomes
// visible at the next frame. The app can draw meanwhile, so Show waits for the
// frame before, not for this one.
func (b *Board) Show(changed []paint.Rect) error {
	if err := b.d.Wait(); err != nil {
		return err
	}
	start := time.Now()
	to := b.d.Frame()
	for _, r := range changed {
		b.copy(to, r)
	}
	for _, r := range b.missing {
		if !covered(r, changed) {
			b.copy(to, r)
		}
	}
	b.missing = append(b.missing[:0], changed...)
	b.d.Flip()
	b.Copying += time.Since(start)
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

func (b *Board) copy(to []uint16, r paint.Rect) {
	for y := r.Y0; y < r.Y1; y++ {
		copy(to[y*b.d.W+r.X0:y*b.d.W+r.X1], b.pix[y*b.d.W+r.X0:])
	}
}

// Read never sees a finger.
func (b *Board) Read() (x, y int, down bool, err error) { return 0, 0, false, nil }
