//go:build esp32p4

// pairing runs the Bluetooth pairing example on the board. From
// backend/jc4880/pairing:
//
//	tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 .
//
// The paired devices are forgotten when the board is switched off.
// With -tags=usb it also listens to the high-speed USB port of the chip.
package main

import (
	board "github.com/tinywidget/tiny_esp_hosted/jc4880"

	"github.com/tinywidget/tinywidget/backend/jc4880/bench"
	"github.com/tinywidget/tinywidget/examples/pairing"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/ble"
	"github.com/tinywidget/tinywidget/input/ble/esp/hosted"
)

func open() (ble.Transport, error) {
	c6, err := board.Open()
	if err != nil {
		return nil, err
	}
	return hosted.New(c6)
}

// wired is set in usb.go.
var wired func(in *input.Devices) error

func main() { bench.Main("pairing", pairing.New(pairing.Config{Open: open, USB: wired})) }
