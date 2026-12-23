// gallery runs the gallery example in a window:
//
//	cd backend/desktop && go run ./cmd/gallery
package main

import (
	"log"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/desktop"
	"github.com/tinywidget/tinywidget/examples/gallery"
)

func main() {
	win := desktop.Open("Gallery", 480, 800)
	if err := win.Run(tw.NewApp(win, win, gallery.New())); err != nil {
		log.Fatal(err)
	}
}
