//go:build rk3506

// pairing runs the example of that name on the Luckfox Lyra Zero W, with USB
// only. From the tinygo_rk3506 repository:
//
//	tools/build.sh rk3506 ../tinywidget/backend/lyra/pairing
//	go run ./cmd/run build/pairing-rk3506.elf
package main

import (
	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/lyra"
	"github.com/tinywidget/tinywidget/backend/lyra/usbinput"
	"github.com/tinywidget/tinywidget/examples/pairing"
	"github.com/tinywidget/tinywidget/input"

	"tinygo_rk3506/usb"
)

func wired(in *input.Devices) error {
	in.TouchTurns = 1 // a touchscreen stands on its side too
	h, err := usb.Open()
	if err != nil {
		return err
	}
	return usbinput.Run(h, in, nil)
}

func main() {
	println("pairing: start")
	board, err := lyra.Open()
	if err == nil {
		err = tw.NewApp(board, board, pairing.New(pairing.Config{USB: wired})).Run()
	}
	println("pairing:", err.Error())
}
