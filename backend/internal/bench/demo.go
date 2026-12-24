//go:build (esp32p4 || esp32s3) && demo

// Package bench runs an app on the board: as it is, or, with -tags=demo, with
// a simulated finger and timing on USB serial.
package bench

import (
	"runtime"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
)

// demo is the name of the app that runs, which decides what the finger does.
var demo string

type longFrame struct{ step, us int }

// timed is the board's display and a finger that flicks: twice up, twice
// down, and then a tap on the right side, each in 100 steps.
type timed struct {
	Board
	began      time.Time     // the start of the App.Step
	work       time.Duration // the longest from there to a finished picture
	total      time.Duration
	copy       time.Duration // the longest copy
	step       int
	late       int // frames that missed their turn
	long       int // frames that took more than 16 ms to draw
	when       []longFrame
	idle       bool // the last step had nothing to draw
	last       time.Time
	touchError int
}

func (t *timed) Show(changed []paint.Rect) error {
	d := time.Since(t.began)
	t.work = max(t.work, d)
	if d > 16*time.Millisecond {
		t.long++
		if len(t.when) < cap(t.when) {
			t.when = append(t.when, longFrame{t.step, int(d.Microseconds())})
		}
	}
	t.total += d
	err := t.Board.Show(changed)
	now := time.Now()
	if now.Sub(t.last) > 25*time.Millisecond && !t.idle {
		t.late++
	}
	t.last, t.idle = now, false
	return err
}

func (t *timed) Copy(dst paint.Image, x, y int, src paint.Image, from paint.Rect) error {
	start := time.Now()
	err := t.Board.Copy(dst, x, y, src, from)
	t.copy = max(t.copy, time.Since(start))
	return err
}

// Read moves the finger as on a screen of 480x800.
func (t *timed) Read() (x, y int, down bool, err error) {
	x, y, down, err = t.finger()
	w, h := t.Size()
	return x * w / 480, y * h / 800, down, err
}

func (t *timed) finger() (x, y int, down bool, err error) {
	if _, _, _, err := t.Board.Read(); err != nil { // so that its time counts
		t.touchError++
	}
	t.step++
	kind := demo
	if w, h := t.Size(); w != 480 || h != 800 {
		kind = "" // what the others tap is somewhere else
	}
	switch kind {
	case "form":
		return t.typeText()
	case "wifi":
		return t.rescan()
	case "gallery":
		if t.step/900%2 == 1 {
			return t.turnPages()
		}
	}
	n := t.step % 100
	switch t.step / 100 % 5 {
	case 0, 1:
		return 240, 700 - n*30, n < 18, nil
	case 2, 3:
		return 240, 200 + n*30, n < 18, nil
	}
	return 400, 420, n >= 50 && n < 60, nil
}

// typeText opens the first field of the form, types on the second row of
// keys, and puts the keyboard away.
func (t *timed) typeText() (x, y int, down bool, err error) {
	n := t.step % 400
	switch {
	case n < 10:
		return 200, 220, n < 5, nil
	case n >= 60 && n < 300:
		return 48 + n/10%9*48, 620, n%10 < 5, nil
	case n >= 320 && n < 325:
		return 140, 760, true, nil // the key that hides the keyboard
	}
	return 0, 0, false, nil
}

// rescan taps the Wi-Fi app's scan button now and then, and pulls the list.
// It taps no network: that could join a stranger's.
func (t *timed) rescan() (x, y int, down bool, err error) {
	n := t.step % 1000
	switch {
	case n < 5:
		return 440, 40, true, nil
	case n < 10:
		return 440, 40, false, nil
	case n%200 >= 50 && n%200 < 80:
		return 240, 300 + (n%200-50)*10, true, nil
	}
	return 240, 590, false, nil
}

// turnPages opens the gallery's second page, flicks it, goes back, and opens
// and closes the dialog.
func (t *timed) turnPages() (x, y int, down bool, err error) {
	n := t.step % 900
	down = n%100 < 5
	switch n / 100 {
	case 0, 1: // back to the top
		return 240, 200 + n%100*30, n%100 < 18, nil
	case 4:
		return 80, 188, down, nil
	case 5:
		return 240, 700 - n%100*30, n%100 < 18, nil
	case 6:
		return 30, 40, down, nil
	case 7:
		return 216, 188, down, nil
	case 8:
		return 172, 465, down, nil
	}
	return 0, 0, false, nil
}

// Main shows root and doesn't return.
func Main(name string, root tw.Widget, open func() (Board, error)) {
	demo = name
	time.Sleep(2 * time.Second) // let the USB serial port come back
	println(name + ": start")
	board, err := open()
	if err == nil {
		err = run(board, root)
	}
	for {
		println("FAIL", err.Error())
		time.Sleep(time.Second)
	}
}

func run(board Board, root tw.Widget) error {
	t := &timed{Board: board}
	when := make([]longFrame, 0, 12)
	app := tw.NewApp(t, t, root)
	t.began = time.Now()
	if _, err := app.Step(); err != nil {
		return err
	}
	println("first frame:", t.work.Microseconds(), "us")
	var before, after runtime.MemStats
	for {
		*t = timed{Board: board, step: t.step, last: time.Now(), idle: true, when: when[:0]}
		stats := app.Stats
		shown, under := board.Stats()
		runtime.ReadMemStats(&before)
		start := time.Now()
		for time.Since(start) < 3*time.Second {
			t.began = time.Now()
			drawn, err := app.Step()
			if err != nil {
				return err
			}
			if !drawn {
				t.idle = true
				time.Sleep(5 * time.Millisecond)
			}
		}
		runtime.ReadMemStats(&after)
		shown2, under2 := board.Stats()
		frames := max(app.Stats.Frames-stats.Frames, 1)
		println("frames", frames, "of", shown2-shown, "late", t.late, "long", t.long,
			"work us: mean", int(t.total.Microseconds())/frames, "worst", t.work.Microseconds(),
			"copy us", t.copy.Microseconds(),
			"layer pixels/frame", (app.Stats.LayerPixels-stats.LayerPixels)/frames,
			"underruns", under2-under, "touch errors", t.touchError,
			"allocations", after.Mallocs-before.Mallocs, "heap", after.HeapInuse)
		for _, l := range t.when {
			print("  step ", l.step%1800, ": ", l.us, " us")
		}
		println()
	}
}
