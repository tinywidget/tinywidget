package examples

import (
	"path/filepath"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/examples/elements"
	"github.com/tinywidget/tinywidget/examples/form"
	"github.com/tinywidget/tinywidget/examples/gallery"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

// bands is a display with a picture memory of its own, which the app fills
// band by band.
type bands struct {
	*widgettest.Screen
	band, pix []uint16
}

func (b *bands) Band() []uint16 {
	for i := range b.band { // a pixel nobody paints is noticed
		b.band[i] = 0xBEEF
	}
	return b.band
}

func (b *bands) ShowBand(pix []uint16, r paint.Rect) error {
	for y := range r.H() {
		copy(b.pix[(r.Y0+y)*b.W+r.X0:][:r.W()], pix[y*r.W():])
	}
	return nil
}

// TestBands compares apps painted in bands with the same apps painted the
// usual way, after everything has stopped moving.
func TestBands(t *testing.T) {
	const w, h = 320, 480
	for name, build := range map[string]func() tw.Widget{
		"gallery": gallery.New, "form": form.New, "elements": elements.New,
	} {
		whole := widgettest.NewScreen(w, h)
		whole.Density = &tw.Compact
		b := &bands{whole, make([]uint16, w*24), make([]uint16, w*h)}
		now := time.Unix(0, 0)
		apps := []*tw.App{tw.NewApp(whole, whole, build()), tw.NewApp(b, b, build())}
		for _, a := range apps {
			a.Clock = func() time.Time { return now }
		}
		steps := func(n int) {
			for range n {
				now = now.Add(16 * time.Millisecond)
				for _, a := range apps {
					if _, err := a.Step(); err != nil {
						t.Fatal(name, err)
					}
				}
			}
		}
		// The progress indicator turns all the time, so both clocks agree.
		check := func(what string) {
			t.Helper()
			if *save != "" {
				if err := whole.SavePNG(filepath.Join(*save, "bands-"+name+"-"+what+".png")); err != nil {
					t.Error(err)
				}
			}
			bad := 0
			for i, p := range whole.Pixels() {
				if b.pix[i] != p {
					if bad == 0 {
						t.Errorf("%s, %s: pixel %d,%d is %04x, not %04x", name, what, i%w, i/w, b.pix[i], p)
					}
					bad++
				}
			}
			if bad > 0 {
				t.Errorf("%s, %s: %d pixels differ", name, what, bad)
			}
		}
		touch := func(x, y int, down bool) {
			whole.X, whole.Y, whole.Down = x, y, down
			steps(1)
		}
		tap := func(x, y int) { touch(x, y, true); touch(x, y, false); steps(60) }
		drag := func(from, to int) {
			step := 9
			if to < from {
				step = -9
			}
			for y := from; (to-y)*step > 0; y += step {
				touch(10, y, true)
				if (y-from)/step%5 == 0 {
					check("dragging")
				}
			}
			touch(10, to, false)
			steps(300)
		}
		steps(2)
		check("start")
		switch name {
		case "gallery":
			tap(60, 128) // Page
			check("page")
			drag(440, 120)
			check("page-scrolled")
			tap(24, 27)
			check("back")
			tap(150, 128) // Dialog
			if !apps[0].CanPop() {
				t.Fatal("no dialog")
			}
			check("dialog")
			tap(5, 470)
			check("closed")
			tap(240, 128) // Message
			check("message")
			steps(300)
			check("message-gone")
			tap(270, 180) // Dark theme
			check("dark")
			for range 6 {
				drag(440, 100)
				check("scrolled")
			}
		case "form":
			tap(130, 160)
			check("keyboard")
			touch(130, 320, true)
			check("key-down")
			touch(130, 320, false)
			steps(60)
			check("typed")
		case "elements":
			drag(440, 100)
			check("scrolled")
			drag(100, 440)
			check("scrolled-back")
		}
	}
}
