// wifi runs the Wi-Fi example in a window, with a pretend radio. The password
// of its networks is "password".
//
//	cd backend/desktop && go run ./cmd/wifi
package main

import (
	"log"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/desktop"
	"github.com/tinywidget/tinywidget/examples/wifi"
)

func main() {
	win := desktop.Open("Wi-Fi", 480, 800)
	radio := &wifi.Fake{Delay: 1500 * time.Millisecond}
	if err := win.Run(tw.NewApp(win, win, wifi.New(radio))); err != nil {
		log.Fatal(err)
	}
}
