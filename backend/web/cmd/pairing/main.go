//go:build js

// pairing runs the Bluetooth pairing example in the browser, with pretend
// devices.
//
//	go run ./cmd/pad ./backend/web/cmd/pairing
package main

import (
	"time"

	"github.com/tinywidget/tinywidget/backend/web"
	"github.com/tinywidget/tinywidget/examples/pairing"
)

func main() {
	if err := web.Run(pairing.NewFake(1500 * time.Millisecond)); err != nil {
		println(err.Error())
	}
}
