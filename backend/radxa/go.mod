module github.com/tinywidget/tinywidget/backend/radxa

go 1.27.5

require (
	github.com/tinywidget/tinywidget v0.1.0
	tinygo_rk3566 v0.0.0
)

replace (
	github.com/tinywidget/tinywidget => ../..
	tinygo_rk3566 => ../../../tinygo_rk3566
)
