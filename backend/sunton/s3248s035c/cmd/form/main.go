//go:build esp32

// form runs the form example on the board. From backend/sunton:
//
//	tinygo flash -target=targets/sunton-3248s035c.json -port /dev/ttyUSB0 ./s3248s035c/cmd/form
package main

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/sunton/s3248s035c"
	"github.com/tinywidget/tinywidget/examples/form"
)

func main() {
	println("form: start")
	board, err := s3248s035c.Open()
	if err == nil {
		println("form: display ready, touch:", board.HasTouch())
		err = tw.NewApp(board, board, form.New()).Run()
	}
	for { // only after an error
		println("FAIL", err.Error())
		time.Sleep(time.Second)
	}
}
