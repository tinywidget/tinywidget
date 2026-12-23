// elements runs the elements example in a window:
//
//	cd backend/desktop && go run ./cmd/elements
package main

import (
	"log"

	tw "tinywidget"
	"tinywidget/backend/desktop"
	"tinywidget/examples/elements"
)

func main() {
	win := desktop.Open("Elements", 480, 800)
	if err := win.Run(tw.NewApp(win, win, elements.New())); err != nil {
		log.Fatal(err)
	}
}
