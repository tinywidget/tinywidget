package tft76x284

import (
	"flag"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/tinywidget/tinywidget/backend/xiao/strip"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

var save = flag.String("png", "", "write pictures of the app to this folder")

// TestStrip lets the app run through its page twice.
func TestStrip(t *testing.T) {
	s := widgettest.NewScreen(284, 76)
	s.Density = &Sizes
	a := strip.New(76)
	app := s.Start(a.Widget)
	a.Color.Set(paint.RGB(255, 190, 120))
	a.Lux.Set("293 lux")
	a.Kelvin.Set("3600 K")
	light := app.Theme().Colors.Surface
	themes := 0
	for i := range 80 * 60 {
		a.Tick(app.Clock())
		s.Wait(time.Second / 60)
		if c := app.Theme().Colors.Surface; c != light {
			light = c
			themes++
		}
		if *save != "" && i%(3*60) == 90 && i < 60*42 {
			if err := s.SavePNG(filepath.Join(*save, fmt.Sprintf("a%02d.png", i/60))); err != nil {
				t.Error(err)
			}
		}
	}
	if themes < 2 {
		t.Errorf("the theme changed %d times in 80 seconds, want at least 2", themes)
	}
}
