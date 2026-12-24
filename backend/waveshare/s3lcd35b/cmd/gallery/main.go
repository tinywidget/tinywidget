//go:build esp32s3

// gallery runs the gallery example on the board. From backend/waveshare:
//
//	tinygo flash -target=targets/waveshare-s3lcd35b.json -port /dev/ttyACM0 ./s3lcd35b/cmd/gallery
//
// With -tags=demo a simulated finger scrolls it, and the program prints timing
// over USB serial.
package main

import (
	"github.com/tinywidget/tinywidget/backend/internal/bench"
	"github.com/tinywidget/tinywidget/backend/waveshare/s3lcd35b"
	"github.com/tinywidget/tinywidget/examples/gallery"
)

func main() {
	bench.Main("gallery", gallery.New(), func() (bench.Board, error) { return s3lcd35b.Open() })
}
