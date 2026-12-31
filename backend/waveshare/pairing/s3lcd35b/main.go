//go:build esp32s3

// s3lcd35b runs the Bluetooth pairing example on the Waveshare
// ESP32-S3-Touch-LCD-3.5B. From backend/waveshare/pairing:
//
//	tinygo flash -target=targets/waveshare-s3lcd35b.json -port /dev/ttyACM0 ./s3lcd35b
//
// The paired devices are forgotten when the board is switched off.
// With -tags=usb it also listens to the USB port. That takes the port away from
// tinygo flash: hold BOOT while you plug the board in to flash it again.
package main

import (
	"github.com/tinywidget/tinywidget/backend/internal/bench"
	"github.com/tinywidget/tinywidget/backend/waveshare/s3lcd35b"
	"github.com/tinywidget/tinywidget/examples/pairing"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/ble"
	"github.com/tinywidget/tinywidget/input/ble/esp/espradio"
)

// wired is set in usb.go.
var wired func(in *input.Devices) error

func main() {
	root := pairing.New(pairing.Config{Open: func() (ble.Transport, error) { return espradio.Open() }, USB: wired})
	bench.Main("pairing", root, func() (bench.Board, error) { return s3lcd35b.Open() })
}
