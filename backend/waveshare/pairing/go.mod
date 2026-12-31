// A module of its own, so that only Bluetooth needs its drivers.
module github.com/tinywidget/tinywidget/backend/waveshare/pairing

go 1.27.5

require (
	github.com/tinywidget/tiny_esp_hosted v0.0.0-20261224000604-a78a6c60f9d0
	github.com/tinywidget/tinywidget v0.1.0
	github.com/tinywidget/tinywidget/input/ble/esp v0.1.0
)

require (
	github.com/soypat/lneto v0.4.1-0.20261222195253-4a1a0a057bc1 // indirect
	tinygo.org/x/espradio v0.6.0 // indirect
)

replace (
	github.com/tinywidget/tiny_esp_hosted => ../../../../tiny_esp_hosted
	github.com/tinywidget/tinywidget => ../../..
	github.com/tinywidget/tinywidget/input/ble/esp => ../../../input/ble/esp
)
