// A module of its own, so that only Wi-Fi needs tiny_esp_hosted and lneto.
module github.com/tinywidget/tinywidget/backend/jc4880/wifi

go 1.27.5

require (
	github.com/tinywidget/tiny_esp_hosted v0.0.0-20261224000604-a78a6c60f9d0
	github.com/tinywidget/tinywidget v0.1.0
	github.com/tinywidget/tinywidget/backend/jc4880 v0.1.0
)

require github.com/soypat/lneto v0.4.1-0.20261222195253-4a1a0a057bc1 // indirect

replace (
	github.com/tinywidget/tinywidget => ../../..
	github.com/tinywidget/tinywidget/backend/jc4880 => ..
)
