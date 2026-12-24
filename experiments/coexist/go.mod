module github.com/tinywidget/tinywidget/experiments/coexist

go 1.27.5

require (
	github.com/tinywidget/tiny_esp_hosted v0.0.0
	tinygo_gui_playground v0.0.0
)

replace (
	github.com/tinywidget/tiny_esp_hosted => ../../../tiny_esp_hosted
	tinygo_gui_playground => ../../../tinygo_gui_playground
)
