// A module of its own, so that only Bluetooth needs its drivers.
module github.com/tinywidget/tinywidget/backend/jc4880/pairing

go 1.27.5

require (
	github.com/tinywidget/tiny_esp_hosted v0.0.0-20261224000604-a78a6c60f9d0
	github.com/tinywidget/tinywidget v0.1.0
	github.com/tinywidget/tinywidget/backend/jc4880 v0.1.0
	github.com/tinywidget/tinywidget/input/ble/esp v0.1.0
)

replace (
	github.com/tinywidget/tiny_esp_hosted => ../../../../tiny_esp_hosted
	github.com/tinywidget/tinywidget => ../../..
	github.com/tinywidget/tinywidget/backend/jc4880 => ..
	github.com/tinywidget/tinywidget/input/ble/esp => ../../../input/ble/esp
)
