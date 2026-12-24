//go:build esp32p4

// gallery runs the gallery example on the board. From backend/waveshare:
//
//	tinygo flash -target=targets/waveshare-p4lcd43.json -port /dev/ttyACM0 ./p4lcd43/cmd/gallery
//
// With -tags=demo a simulated finger scrolls it, and the program prints timing
// over the "USB TO UART" port.
package main

import (
	"github.com/tinywidget/tinywidget/backend/internal/bench"
	"github.com/tinywidget/tinywidget/backend/waveshare/p4lcd43"
	"github.com/tinywidget/tinywidget/examples/gallery"
)

func main() {
	bench.Main("gallery", gallery.New(), func() (bench.Board, error) { return p4lcd43.Open() })
}
