//go:build esp32p4 && !demo

package main

import (
	tw "tinywidget"
	"tinywidget/backend/jc4880"
)

func run(board *jc4880.Board, root tw.Widget) error {
	return tw.NewApp(board, board, root).Run()
}
