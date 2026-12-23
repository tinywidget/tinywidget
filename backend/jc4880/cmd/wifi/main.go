//go:build esp32p4

// wifi runs the Wi-Fi example on the board. From backend/jc4880:
//
//	tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 ./cmd/wifi
//
// The password you type stays in the memory of the P4 and the C6. It isn't
// printed or stored.
package main

import (
	"tinywidget/backend/jc4880/bench"
	"tinywidget/backend/jc4880/radio"
	"tinywidget/examples/wifi"
)

func main() { bench.Main("wifi", wifi.New(&radio.Radio{})) }
