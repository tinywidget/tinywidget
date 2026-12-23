//go:build esp32p4 && !demo

// Package bench runs an app on the board: as it is, or, with -tags=demo, with
// a simulated finger and timing on USB serial.
package bench

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/jc4880"
)

// Main shows root and doesn't return.
func Main(name string, root tw.Widget) {
	time.Sleep(2 * time.Second) // let the USB serial port come back
	println(name + ": start")
	board, err := jc4880.Open()
	if err == nil {
		err = tw.NewApp(board, board, root).Run()
	}
	for {
		println("FAIL", err.Error())
		time.Sleep(time.Second)
	}
}
