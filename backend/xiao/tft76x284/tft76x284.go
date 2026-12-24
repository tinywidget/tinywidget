//go:build xiao_rp2350

// Package tft76x284 runs tinywidget apps on a Seeed XIAO RP2350 with a
// 76x284 ST7789P3 display (2.25 inches), used sideways. The display's pins go
// to the left side of the XIAO: SCL to D1, SDA to D2, RST to D3, DC to D4, CS
// to D5, BL to D6.
//
// Build with TinyGo's own target, xiao-rp2350. There is no touch. A
// TCS34725 light sensor can be on D8 (SDA) and D7 (SCL).
package tft76x284

import (
	"machine"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/internal/piospi"
	"github.com/tinywidget/tinywidget/backend/internal/st7789"
	"github.com/tinywidget/tinywidget/paint"
)

const (
	width, height = 284, 76

	scl, sda  = machine.D1, machine.D2
	reset     = machine.D3
	dc, cs    = machine.D4, machine.D5
	backlight = machine.D6 // low for light

	// frame is the shortest time between two pictures.
	frame = 16 * time.Millisecond
)

// Board is the display of an app.
type Board struct {
	panel *st7789.Device
	pix   []uint16
	last  time.Time

	// Stats count since the start.
	Stats struct {
		Shown            int
		Sent             int // pixels
		Sending, Longest time.Duration
	}
}

// Open starts the display.
func Open() (*Board, error) {
	for _, p := range [...]machine.Pin{reset, dc, cs, backlight} {
		p.Configure(machine.PinConfig{Mode: machine.PinOutput})
	}
	backlight.High() // dark
	b := &Board{pix: make([]uint16, width*height)}
	var err error
	b.panel, err = st7789.New(st7789.Config{
		// The chip's SPI hardware can't have its clock on D1.
		Bus: piospi.Open(scl, sda, 40_000_000), DC: dc, CS: cs, Reset: reset,
		W: width, H: height, X: (320 - width) / 2, Y: (240 - height) / 2,
		MADCTL: st7789.Landscape,
	})
	if err != nil {
		return nil, err
	}
	if err := b.panel.Draw(b.pix, paint.Rect{X1: width, Y1: height}); err != nil {
		return nil, err
	}
	if err := b.panel.On(); err != nil {
		return nil, err
	}
	backlight.Low()
	return b, nil
}

func (b *Board) Size() (w, h int) { return width, height }
func (b *Board) Sizes() *tw.Sizes { return &Sizes }

// Back is always the same picture, because the display keeps its own copy.
func (b *Board) Back() []uint16 { return b.pix }

// Show sends what changed.
func (b *Board) Show(changed []paint.Rect) error {
	if wait := frame - time.Since(b.last); wait > 0 {
		time.Sleep(wait)
	}
	b.last = time.Now()
	for _, r := range changed {
		if err := b.panel.Draw(b.pix, r); err != nil {
			return err
		}
		b.Stats.Sent += r.Area()
	}
	d := time.Since(b.last)
	b.Stats.Shown++
	b.Stats.Sending += d
	b.Stats.Longest = max(b.Stats.Longest, d)
	return nil
}
