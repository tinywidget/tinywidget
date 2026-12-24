// Package widgettest runs a tinywidget app without a screen, for tests:
//
//	s := widgettest.NewScreen(480, 800)
//	app := s.Start(home())
//	s.Tap(addButton)
//	s.Wait(time.Second) // until the page is there
//	app.Type("Milk")
//	app.Press(tw.KeyEnter)
//
// Then look at your data and Values, or at a picture from SavePNG.
package widgettest

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
)

// Screen is a display with two framebuffers in memory, and a finger.
type Screen struct {
	W, H        int
	X, Y        int
	Down        bool
	Density     *tw.Sizes    // Regular if nil; set it before Start
	Shown       int          // frames shown
	Changed     []paint.Rect // what the app said it changed in the last one
	front, back []uint16

	app *tw.App // from Start
	now time.Time
}

// NewScreen makes a screen whose framebuffers start with garbage, like a
// board's PSRAM, so that a pixel nobody paints is noticed.
func NewScreen(w, h int) *Screen {
	s := &Screen{W: w, H: h, front: make([]uint16, w*h), back: make([]uint16, w*h)}
	for i := range s.front {
		s.front[i], s.back[i] = 0xDEAD, 0xBEEF
	}
	return s
}

func (s *Screen) Size() (w, h int)              { return s.W, s.H }
func (s *Screen) Back() []uint16                { return s.back }
func (s *Screen) Read() (int, int, bool, error) { return s.X, s.Y, s.Down, nil }

// Sizes is the set that Density asks for.
func (s *Screen) Sizes() *tw.Sizes {
	if s.Density == nil {
		return &tw.Regular
	}
	return s.Density
}

// Show swaps the framebuffers.
func (s *Screen) Show(changed []paint.Rect) error {
	s.front, s.back = s.back, s.front
	s.Changed = append(s.Changed[:0], changed...)
	s.Shown++
	return nil
}

// Pixels is what the screen shows.
func (s *Screen) Pixels() []uint16 { return s.front }

// SavePNG writes what the screen shows to a file.
func (s *Screen) SavePNG(name string) error {
	img := image.NewRGBA(image.Rect(0, 0, s.W, s.H))
	for i, p := range s.front {
		r, g, b := uint8(p>>11), uint8(p>>5&63), uint8(p&31)
		img.Set(i%s.W, i/s.W, color.RGBA{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2, 255})
	}
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
