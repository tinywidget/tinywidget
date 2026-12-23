//go:build esp32p4 && demo

package main

import (
	"runtime"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/jc4880"
	"github.com/tinywidget/tinywidget/paint"

	"github.com/tinywidget/tinywidget/backend/jc4880/internal/dsi"
)

// timed is the board's display, noting how long each part of a frame takes.
type timed struct {
	*jc4880.Board
	began time.Time     // the start of the App.Step
	draw  time.Duration // longest from there until the picture was ready
}

func (t *timed) Show(changed []paint.Rect) error {
	t.draw = max(t.draw, time.Since(t.began))
	return t.Board.Show(changed)
}

// finger taps a widget.
type finger struct {
	on   tw.Widget
	down bool
}

func (f *finger) Read() (x, y int, down bool, err error) {
	b := f.on.Base().Bounds()
	return (b.X0 + b.X1) / 2, (b.Y0 + b.Y1) / 2, f.down, nil
}

// run taps "Add one" five times a second, and "Reset" now and then.
func run(board *jc4880.Board, root tw.Widget) error {
	buttons := root.(*tw.Scaffold).Body.ChildAt(0).ChildAt(2)
	d := &timed{Board: board}
	f := &finger{on: buttons.ChildAt(1)}
	app := tw.NewApp(d, f, root)

	var before, after runtime.MemStats
	begin := time.Now()
	d.began = begin
	if _, err := app.Step(); err != nil {
		return err
	}
	println("first frame:", d.draw.Microseconds(), "us")
	for second := 1; ; second++ {
		d.draw = 0
		runtime.ReadMemStats(&before)
		stats := app.Stats
		shown, under := dsi.Stats()
		touch := 0
		var slowTouch time.Duration
		for tap := range 5 {
			f.on = buttons.ChildAt(1)
			if second%5 == 0 && tap == 4 {
				f.on = buttons.ChildAt(0)
			}
			for _, f.down = range [2]bool{true, false} {
				for end := time.Now().Add(100 * time.Millisecond); time.Now().Before(end); {
					d.began = time.Now()
					drawn, err := app.Step()
					if err != nil {
						return err
					}
					if !drawn {
						// Read the real touch chip too, to count its time.
						start := time.Now()
						if _, _, _, err := board.Read(); err != nil {
							touch++
						}
						slowTouch = max(slowTouch, time.Since(start))
						time.Sleep(5 * time.Millisecond)
					}
				}
			}
		}
		runtime.ReadMemStats(&after)
		shown2, under2 := dsi.Stats()
		println(second, "s: frames", app.Stats.Frames-stats.Frames, "of", shown2-shown,
			"pixels each", (app.Stats.Pixels-stats.Pixels)/max(app.Stats.Frames-stats.Frames, 1),
			"slowest draw us", d.draw.Microseconds(), "touch read us", slowTouch.Microseconds(),
			"touch errors", touch, "underruns", under2-under,
			"allocations", after.Mallocs-before.Mallocs, "heap", after.HeapInuse)
	}
}
