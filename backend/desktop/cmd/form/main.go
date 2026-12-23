// form runs the form example in a window:
//
//	cd backend/desktop && go run ./cmd/form
package main

import (
	"log"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/desktop"
	"github.com/tinywidget/tinywidget/examples/form"
)

func main() {
	win := desktop.Open("Form", 480, 800)
	if err := win.Run(tw.NewApp(win, win, form.New())); err != nil {
		log.Fatal(err)
	}
}
