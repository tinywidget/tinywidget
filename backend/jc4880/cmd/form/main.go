//go:build esp32p4

// form runs the form example on the board. From backend/jc4880:
//
//	tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 ./cmd/form
//
// With -tags=demo a simulated finger scrolls it, and the program prints timing
// over USB serial.
package main

import (
	"github.com/tinywidget/tinywidget/backend/jc4880/bench"
	"github.com/tinywidget/tinywidget/examples/form"
)

func main() { bench.Main("form", form.New()) }
