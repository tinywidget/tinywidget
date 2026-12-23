// A module of its own, so that only Wi-Fi needs tiny_esp_hosted.
module tinywidget/backend/jc4880/wifi

go 1.27.5

require (
	tiny_esp_hosted v0.0.0
	tinywidget v0.0.0
	tinywidget/backend/jc4880 v0.0.0
)

require github.com/soypat/lneto v0.4.1-0.20261222195253-4a1a0a057bc1 // indirect

replace (
	tiny_esp_hosted => ../../../../tiny_esp_hosted
	tinywidget => ../../..
	tinywidget/backend/jc4880 => ..
)
