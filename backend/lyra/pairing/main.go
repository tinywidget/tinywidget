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
	"github.com/tinywidget/tinywidget/examples/pairing"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/usb"
)

func wired(in *input.Devices) error {
	c, err := usb.Open()
	if err != nil {
		return err
	}
	h := usb.New(c)
	h.OnError = func(what string, err error) { println("usb:", what+":", err.Error()) }
	h.Run(in) // for good
	return nil
}

func main() {
	println("pairing: start")
	board, err := lyra.Open()
	if err == nil {
		err = tw.NewApp(board, board, pairing.New(pairing.Config{USB: wired})).Run()
	}
	println("pairing:", err.Error())
}
