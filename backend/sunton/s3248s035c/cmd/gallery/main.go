//go:build esp32

// gallery runs the gallery example on the board. From backend/sunton:
//
//	tinygo flash -target=targets/sunton-3248s035c.json -port /dev/ttyUSB0 ./s3248s035c/cmd/gallery
package main

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/sunton/s3248s035c"
	"github.com/tinywidget/tinywidget/examples/gallery"
)

func main() {
	println("gallery: start")
	board, err := s3248s035c.Open()
	if err == nil {
		println("gallery: display ready, touch:", board.HasTouch())
		err = tw.NewApp(board, board, gallery.New()).Run()
	}
	for { // only after an error
		println("FAIL", err.Error())
		time.Sleep(time.Second)
	}
}
