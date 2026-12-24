package counter

import (
	"flag"
	"testing"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/widgettest"
)

var save = flag.String("png", "", "write a picture of the app to this file")

func TestCounter(t *testing.T) {
	s := widgettest.NewScreen(480, 800)
	root := New()
	app := tw.NewApp(s, s, root)
	step := func() {
		t.Helper()
		if _, err := app.Step(); err != nil {
			t.Fatal(err)
		}
	}
	step()
	step()
	if s.Shown != 1 {
		t.Fatalf("drew %d frames without a change, want 1", s.Shown)
	}

	column := root.(*tw.Scaffold).Body.ChildAt(0).ChildAt(0) // in the Builder and the Center
	number := column.ChildAt(1).(*tw.Text)
	add := column.ChildAt(2).ChildAt(1)
	tap := func(w tw.Widget) {
		b := w.Base().Bounds()
		s.X, s.Y = (b.X0+b.X1)/2, (b.Y0+b.Y1)/2
		s.Down = true
		step()
		s.Down = false
		step()
	}

	tap(add) // the first frames also repair the second framebuffer
	before := app.Stats.Pixels
	for range 11 {
		tap(add)
	}
	if got := number.Value.Get(); got != "12" {
		t.Errorf("shows %s after 12 taps", got)
	}
	// Two frames a tap, each at most the button and the number.
	most := add.Base().Bounds().Area() + number.Bounds().Area()
	if got := (app.Stats.Pixels - before) / 22; got > most {
		t.Errorf("painted %d pixels a frame, want at most %d", got, most)
	}
	for _, r := range s.Changed {
		if r.Covers(paint.Rect{X1: 480, Y1: 80}) {
			t.Error("repainted the app bar")
		}
	}
	if *save != "" {
		if err := s.SavePNG(*save); err != nil {
			t.Fatal(err)
		}
	}
	tap(column.ChildAt(2).ChildAt(0))
	if got := number.Value.Get(); got != "0" {
		t.Errorf("shows %s after Reset", got)
	}
}
