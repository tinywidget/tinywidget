//go:build esp32p4

// wifi runs the Wi-Fi example on the board. From backend/jc4880/wifi:
//
//	tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 .
//
// The password you type stays in the memory of the P4 and the C6. It isn't
// printed or stored.
package main

import (
	"github.com/tinywidget/tinywidget/backend/jc4880/bench"
	"github.com/tinywidget/tinywidget/backend/jc4880/wifi/radio"
	"github.com/tinywidget/tinywidget/examples/wifi"
)

func main() { bench.Main("wifi", wifi.New(&radio.Radio{})) }
