//go:build js

// wifi runs the Wi-Fi example in a browser, with a pretend radio. The password
// of its networks is "password".
//
//	go run ./cmd/pad ./backend/web/cmd/wifi
package main

import (
	"log"
	"time"

	"github.com/tinywidget/tinywidget/backend/web"
	"github.com/tinywidget/tinywidget/examples/wifi"
)

func main() {
	log.Fatal(web.Run(wifi.New(&wifi.Fake{Delay: 1500 * time.Millisecond})))
}
