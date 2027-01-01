//go:build rk3506

// gallery runs the example of that name on the Luckfox Lyra Zero W. Its USB port
// takes a mouse, keyboard, touchscreen or game controller. From the
// tinygo_rk3506 repository:
//
//	tools/build.sh rk3506 ../tinywidget/backend/lyra/gallery
//	go run ./cmd/run build/gallery-rk3506.elf
package main

import (
	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/lyra"
	"github.com/tinywidget/tinywidget/backend/lyra/usbinput"
	"github.com/tinywidget/tinywidget/examples/gallery"
	"github.com/tinywidget/tinywidget/input"

	"tinygo_rk3506/usb"
)

func main() {
	println("gallery: start")
	board, err := lyra.Open()
	if err == nil {
		app := tw.NewApp(board, board, gallery.New())
		in := input.New()
		in.TouchTurns = 1 // a touchscreen stands on its side too
		in.OnChange = func() {
			for _, d := range in.List() {
				println("gallery: input from", d.Name)
			}
		}
		app.AddInput(in)
		go func() {
			port, err := usb.Open()
			if err == nil {
				err = usbinput.Run(port, in, nil)
			}
			println("gallery:", err.Error())
		}()
		err = app.Run()
	}
	println("gallery:", err.Error())
}
