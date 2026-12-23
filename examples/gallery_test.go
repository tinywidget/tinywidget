package examples

import (
	"path/filepath"
	"testing"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/examples/gallery"
	"github.com/tinywidget/tinywidget/widgettest"
)

func TestGalleryPages(t *testing.T) {
	s := widgettest.NewScreen(480, 800)
	app := tw.NewApp(s, s, gallery.New())
	now := time.Unix(0, 0)
	app.Clock = func() time.Time { return now }
	steps := func(n int) {
		for range n {
			now = now.Add(16 * time.Millisecond)
			if _, err := app.Step(); err != nil {
				t.Fatal(err)
			}
		}
	}
	tap := func(x, y int) {
		s.X, s.Y, s.Down = x, y, true
		steps(1)
		s.Down = false
		steps(1)
	}
	shot := func(name string) {
		if *save != "" {
			if err := s.SavePNG(filepath.Join(*save, name)); err != nil {
				t.Error(err)
			}
		}
	}
	steps(1)
	tap(80, 170) // Page
	if !app.CanPop() {
		t.Fatal("no page")
	}
	steps(5)
	shot("slide.png")
	steps(30)
	shot("page.png")
	tap(30, 36)
	steps(30)
	if app.CanPop() {
		t.Fatal("not back")
	}
	tap(200, 170) // Dialog
	if !app.CanPop() {
		t.Fatal("no dialog")
	}
	steps(3)
	shot("dialog.png")
	app.Pop()
	app.ShowSnackBar("A message for four seconds")
	app.SetTheme(&tw.Dark)
	steps(3)
	shot("dark.png")
}
