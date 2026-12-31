// pairing runs the Bluetooth pairing example in a window, with pretend
// devices.
//
//	cd backend/desktop && go run ./cmd/pairing
package main

import (
	"log"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/desktop"
	"github.com/tinywidget/tinywidget/examples/pairing"
)

func main() {
	win := desktop.Open("Bluetooth", 480, 800)
	if err := win.Run(tw.NewApp(win, win, pairing.NewFake(1500*time.Millisecond))); err != nil {
		log.Fatal(err)
	}
}
