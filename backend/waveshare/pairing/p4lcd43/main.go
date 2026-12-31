//go:build esp32p4

// p4lcd43 runs the Bluetooth pairing example on the Waveshare
// ESP32-P4-WIFI6-Touch-LCD-4.3. From backend/waveshare/pairing:
//
//	tinygo flash -target=targets/waveshare-p4lcd43.json -port /dev/ttyACM0 ./p4lcd43
//
// The paired devices are forgotten when the board is switched off.
// With -tags=usb it also listens to the port "USB OTG".
package main

import (
	"github.com/tinywidget/tiny_esp_hosted/jc4880"

	"github.com/tinywidget/tinywidget/backend/internal/bench"
	"github.com/tinywidget/tinywidget/backend/waveshare/p4lcd43"
	"github.com/tinywidget/tinywidget/examples/pairing"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/ble"
	"github.com/tinywidget/tinywidget/input/ble/esp/hosted"
)

// open starts the ESP32-C6. It is wired like the one on the Guition board.
func open() (ble.Transport, error) {
	c6, err := jc4880.Open()
	if err != nil {
		return nil, err
	}
	return hosted.New(c6)
}

// wired is set in usb.go.
var wired func(in *input.Devices) error

func main() {
	bench.Main("pairing", pairing.New(pairing.Config{Open: open, USB: wired}), func() (bench.Board, error) { return p4lcd43.Open() })
}
