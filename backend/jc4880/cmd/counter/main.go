//go:build esp32p4

// counter runs the counter example on the board. From backend/jc4880:
//
//	tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 ./cmd/counter
//
// With -tags=demo a simulated finger taps the buttons, and the program prints
// timing over USB serial.
package main

import (
	"time"

	"github.com/tinywidget/tinywidget/backend/jc4880"
	"github.com/tinywidget/tinywidget/examples/counter"
)

func main() {
	time.Sleep(2 * time.Second) // let the USB serial port come back
	println("counter: start")
	board, err := jc4880.Open()
	if err == nil {
		err = run(board, counter.New())
	}
	for {
		println("FAIL", err.Error())
		time.Sleep(time.Second)
	}
}
