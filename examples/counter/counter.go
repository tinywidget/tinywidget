// Package counter is a small tinywidget app: a number and buttons to change
// it. The programs that show it are in the backends:
// backend/desktop/cmd/counter and backend/jc4880/cmd/counter.
package counter

import (
	"strconv"

	tw "github.com/tinywidget/tinywidget"
)

// New builds the app's screen.
func New() tw.Widget {
	count := tw.NewValue(0)
	return &tw.Scaffold{
		AppBar: &tw.AppBar{Title: "Counter"},
		Body: &tw.Builder{Builder: func(t *tw.Theme) tw.Widget {
			return &tw.Center{Child: &tw.Column{
				MainAxisSize: tw.MainAxisMin,
				Spacing:      t.Px(24),
				Children: []tw.Widget{
					&tw.Padding{Padding: tw.Symmetric(t.Px(24), 0), Child: &tw.Text{
						Data: "You have pushed the button this many times:", TextAlign: tw.AlignCenter,
					}},
					&tw.Text{Value: tw.Map(count, strconv.Itoa), Style: tw.DisplayLarge},
					&tw.Row{
						MainAxisSize: tw.MainAxisMin,
						Spacing:      t.Px(16),
						Children: []tw.Widget{
							&tw.TextButton{Label: "Reset", OnPressed: func() { count.Set(0) }},
							&tw.FilledButton{Label: "Add one", OnPressed: func() { count.Set(count.Get() + 1) }},
						},
					},
				},
			}}
		}},
	}
}
