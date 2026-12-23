module tinywidget/backend/jc4880

go 1.27.5

require (
	tiny_esp_hosted v0.0.0
	tinygo_gui_playground v0.0.0
	tinywidget v0.0.0
)

require github.com/soypat/lneto v0.4.1-0.20261222195253-4a1a0a057bc1 // indirect

replace (
	tinygo_gui_playground => ../../../tinygo_gui_playground
	tinywidget => ../..
)

replace tiny_esp_hosted => ../../../tiny_esp_hosted
