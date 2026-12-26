module github.com/tinywidget/tinywidget/backend/lyra

go 1.27.5

require (
	github.com/tinywidget/tinywidget v0.1.0
	tinygo_rk3506 v0.0.0
)

replace (
	github.com/tinywidget/tinywidget => ../..
	tinygo_rk3506 => ../../../tinygo_rk3506
)
