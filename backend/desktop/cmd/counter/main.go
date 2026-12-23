// counter runs the counter example in a window:
//
//	cd backend/desktop && go run ./cmd/counter
package main

import (
	"log"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/desktop"
	"github.com/tinywidget/tinywidget/examples/counter"
)

func main() {
	win := desktop.Open("Counter", 480, 800)
	if err := win.Run(tw.NewApp(win, win, counter.New())); err != nil {
		log.Fatal(err)
	}
}
