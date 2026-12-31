//go:build cortexa

// gallery runs the example of that name on the Radxa ZERO 3E, with a mouse,
// keyboard or controller at its USB port. From the tinygo_rk3566 repository:
//
//	tools/build.sh rk3566 ../tinywidget/backend/radxa/gallery
//	go run ./cmd/run build/gallery-rk3566.elf
//
// With -tags=demo after the folder, a simulated finger scrolls it, and the program
// prints timing.
package main

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/radxa"
	"github.com/tinywidget/tinywidget/backend/radxa/usbinput"
	"github.com/tinywidget/tinywidget/examples/gallery"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/paint"

	"tinygo_rk3566/usb"
)

func main() {
	println("gallery: start")
	board, err := radxa.Open()
	for ; err != nil; board, err = radxa.Open() { // until there is a monitor
		println("gallery:", err.Error())
		time.Sleep(2 * time.Second)
	}
	show := &shown{Board: board}
	app := tw.NewApp(show, show, gallery.New())
	in := input.New()
	in.OnChange = func() {
		for _, d := range in.List() {
			println("gallery: input from", d.Name)
		}
	}
	app.AddInput(in)
	go func() {
		h, err := usb.Open()
		if err == nil {
			println("gallery: waiting for USB devices")
			err = usbinput.Run(h, in, nil)
		}
		println("gallery:", err.Error())
	}()
	println("gallery:", app.Run().Error())
}

// shown is the board, with a finger and timing if demo is set.
type shown struct {
	*radxa.Board
	step        int
	asked       time.Time
	work, worst time.Duration
	since       time.Time
	frames      int
}

func (s *shown) Read() (x, y int, down bool, err error) {
	s.asked = time.Now()
	if !demo {
		return s.Board.Read()
	}
	// Flick up three times, down three times.
	s.step++
	w, h := s.Size()
	n := s.step % 100
	if s.step/300%2 == 0 {
		return w / 2, h*7/8 - n*h/27, n < 18, nil
	}
	return w / 2, h/4 + n*h/27, n < 18, nil
}

func (s *shown) Show(changed []paint.Rect) error {
	if demo {
		d := time.Since(s.asked)
		s.work += d
		s.worst = max(s.worst, d)
		if s.frames++; time.Since(s.since) > 3*time.Second {
			println("frames", s.frames, "in ms", time.Since(s.since).Milliseconds(), "work us: mean", int(s.work.Microseconds())/s.frames,
				"worst", s.worst.Microseconds(), "copying", int(s.Copying.Microseconds())/s.frames)
			s.work, s.worst, s.Copying, s.frames, s.since = 0, 0, 0, 0, time.Now()
		}
	}
	return s.Board.Show(changed)
}
