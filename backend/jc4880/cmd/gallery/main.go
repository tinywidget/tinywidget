//go:build esp32p4

// gallery runs the gallery example on the board. From backend/jc4880:
//
//	tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 ./cmd/gallery
//
// With -tags=demo a simulated finger scrolls it, and the program prints timing
// over USB serial.
package main

import (
	"tinywidget/backend/jc4880/bench"
	"tinywidget/examples/gallery"
)

func main() { bench.Main("gallery", gallery.New()) }
