// Package gallery shows every widget on one scrolling page.
package gallery

import (
	"strconv"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
)

// New builds the app's screen.
func New() tw.Widget {
	taps := tw.NewValue(0)
	tap := func() { taps.Set(taps.Get() + 1) }
	page := &tw.Scaffold{AppBar: &tw.AppBar{Title: "Gallery"}}
	on, percent := tw.NewValue(true), tw.NewValue(40)
	dark := tw.NewValue(false)
	setTheme := func(on bool) {
		if on {
			page.App().SetTheme(&tw.Dark)
		} else {
			page.App().SetTheme(&tw.Light)
		}
	}
	dialog := func() {
		page.App().ShowDialog(&tw.AlertDialog{
			Title: "Start again?", Text: "This sets the count of taps back to zero.",
			Actions: []tw.Widget{
				&tw.TextButton{Label: "Cancel", OnPressed: page.App().Pop},
				&tw.TextButton{Label: "Start again", OnPressed: func() {
					taps.Set(0)
					page.App().Pop()
				}},
			},
		})
	}
	page.Body = &tw.Builder{Builder: func(t *tw.Theme) tw.Widget {
		px := t.Px
		section := func(title string, w ...tw.Widget) tw.Widget {
			return &tw.Column{
				CrossAxisAlignment: tw.CrossAxisStart, MainAxisSize: tw.MainAxisMin, Spacing: px(16),
				Children: append([]tw.Widget{&tw.Text{Data: title, Style: tw.TitleLarge}}, w...),
			}
		}
		box := func(rgb uint32, w, h int) tw.Widget {
			return &tw.Container{Color: paint.Hex(rgb), BorderRadius: px(12), Width: px(w), Height: px(h)}
		}
		return &tw.SingleChildScrollView{Child: &tw.Padding{Padding: tw.All(px(24)), Child: &tw.Column{
			CrossAxisAlignment: tw.CrossAxisStretch,
			Spacing:            px(32),
			Children: []tw.Widget{
				section("Pages and dialogs",
					&tw.SingleChildScrollView{ScrollDirection: tw.Horizontal, Child: &tw.Row{Spacing: px(8), Children: []tw.Widget{
						&tw.FilledButton{Label: "Page", OnPressed: func() { page.App().Push(list()) }},
						&tw.FilledButton{Label: "Dialog", OnPressed: dialog},
						&tw.TextButton{Label: "Message", OnPressed: func() { page.App().ShowSnackBar("A message for four seconds") }},
					}}},
					&tw.ListTile{Title: "Dark theme", Trailing: &tw.Switch{Value: dark, OnChanged: setTheme}},
				),
				&tw.Divider{},
				section("Checkbox, Switch and progress",
					&tw.Row{Spacing: px(16), Children: []tw.Widget{
						&tw.Checkbox{Value: on}, &tw.Switch{Value: on}, &tw.CircularProgressIndicator{},
						&tw.TextButton{Label: "+10 %", OnPressed: func() { percent.Set((percent.Get() + 10) % 110) }},
					}},
					&tw.LinearProgressIndicator{Value: percent},
				),
				&tw.Divider{},
				section("Stack",
					&tw.Stack{Children: []tw.Widget{
						box(0x0061A4, 200, 90),
						&tw.Padding{Padding: tw.All(px(24)), Child: &tw.Text{Data: "Text on top", Color: paint.Hex(0xFFFFFF)}},
					}},
				),
				&tw.Divider{},
				section("Text",
					&tw.Text{Data: "Body text breaks into lines where it doesn't fit, like this sentence does."},
					&tw.Text{Data: "Small text: Größe, café, “quotes”, 20 €", Style: tw.BodySmall},
					&tw.Text{Data: "This one is limited to a single line, so its end is cut off", MaxLines: 1},
				),
				&tw.Divider{},
				section("Buttons",
					&tw.Row{Spacing: px(12), Children: []tw.Widget{
						&tw.FilledButton{Label: "Filled", OnPressed: tap},
						&tw.TextButton{Label: "Text", OnPressed: tap},
						&tw.FilledButton{Label: "Off"},
					}},
					&tw.Text{Value: tw.Map(taps, func(n int) string { return "Tapped " + strconv.Itoa(n) + " times" })},
				),
				&tw.Divider{},
				section("Row, Expanded and Spacer",
					&tw.Row{Spacing: px(8), Children: []tw.Widget{
						box(0xB3261E, 60, 60), &tw.Expanded{Child: box(0x386A20, 0, 60)}, &tw.Expanded{Flex: 2, Child: box(0x0061A4, 0, 60)},
					}},
					&tw.Row{Children: []tw.Widget{box(0xB3261E, 60, 60), &tw.Spacer{}, box(0x0061A4, 60, 60)}},
				),
				&tw.Divider{},
				section("Container",
					&tw.Container{
						Color: paint.Hex(0xE8DEF8), BorderRadius: px(28), Padding: tw.All(px(24)),
						Child: &tw.Text{Data: "A box with round corners around its text.", Color: paint.Hex(0x1D192B)},
					},
				),
				&tw.Divider{},
				section("ListTile",
					&tw.ListTile{Title: "A title", Subtitle: "and a subtitle", Leading: box(0x6750A4, 40, 40), OnTap: tap},
					&tw.ListTile{Title: "With a button", Trailing: &tw.TextButton{Label: "Tap", OnPressed: tap}},
				),
				&tw.Divider{},
				section("Large text", &tw.Text{Data: "21:45", Style: tw.DisplayLarge}),
			},
		}}}
	}}
	return page
}

// list is a page to go to and back from.
func list() tw.Widget {
	return &tw.Scaffold{
		AppBar: &tw.AppBar{Title: "Another page"},
		Body: &tw.ListView{ItemCount: 1000, ItemBuilder: func(i int, old tw.Widget) tw.Widget {
			row, _ := old.(*tw.ListTile)
			if row == nil {
				row = &tw.ListTile{}
			}
			row.Title = "Row " + strconv.Itoa(i+1)
			return row
		}},
	}
}
