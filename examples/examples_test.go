// Package examples checks that the examples run, and can save pictures:
//
//	go test ./examples -args -png /tmp
package examples

import (
	"flag"
	"path/filepath"
	"testing"

	tw "tinywidget"
	"tinywidget/examples/elements"
	"tinywidget/examples/gallery"
	"tinywidget/widgettest"
)

var save = flag.String("png", "", "write pictures of the examples to this folder")

func TestExamples(t *testing.T) {
	for name, root := range map[string]tw.Widget{"elements": elements.New(), "gallery": gallery.New()} {
		s := widgettest.NewScreen(480, 800)
		app := tw.NewApp(s, s, root)
		shot := func(part string) {
			if *save != "" {
				if err := s.SavePNG(filepath.Join(*save, name+part+".png")); err != nil {
					t.Error(err)
				}
			}
		}
		step := func(x, y int, down bool) {
			s.X, s.Y, s.Down = x, y, down
			if _, err := app.Step(); err != nil {
				t.Fatal(name, err)
			}
		}
		step(0, 0, false)
		step(400, 230, true) // taps "Add" in the list
		step(400, 230, false)
		step(0, 0, false)
		shot("1")
		for y := 750; y > 150; y -= 10 {
			step(10, y, true)
		}
		for range 200 {
			step(10, 160, true)
		}
		shot("2")
	}
}
