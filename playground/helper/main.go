//go:build js

// helper is what the playground's worker runs before the compiler.
package main

import (
	"encoding/json"
	"errors"
	"go/format"
	"go/scanner"
	"syscall/js"

	"github.com/tinywidget/tinywidget/playground/prepare"
)

func main() {
	call := func(f func(files []prepare.File) any) js.Func {
		return js.FuncOf(func(_ js.Value, args []js.Value) any {
			var files []prepare.File
			if err := json.Unmarshal([]byte(args[0].String()), &files); err != nil {
				panic(err)
			}
			answer, err := json.Marshal(f(files))
			if err != nil {
				panic(err)
			}
			return string(answer)
		})
	}
	js.Global().Set("playgroundMake", call(func(files []prepare.File) any { return prepare.Make(files) }))
	js.Global().Set("playgroundFormat", call(func(files []prepare.File) any { return formatted(files) }))
	select {}
}

// formatted is gofmt.
func formatted(files []prepare.File) (p prepare.Program) {
	for _, f := range files {
		text, err := format.Source([]byte(f.Text))
		var list scanner.ErrorList
		if errors.As(err, &list) {
			for _, e := range list {
				p.Problems = append(p.Problems, prepare.Problem{File: f.Name, Line: e.Pos.Line, Col: e.Pos.Column, Text: e.Msg})
			}
			text = []byte(f.Text)
		}
		p.Files = append(p.Files, prepare.File{Name: f.Name, Text: string(text)})
	}
	return p
}
