// Package elements shows the chemical elements in a list, with a button in
// each row to mark favourites.
package elements

import (
	"strconv"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/paint"
)

type page struct {
	favourite [len(elements)]bool
	count     int
	status    *tw.Value[string]
	details   [len(elements)]string // made once, so that scrolling needs no memory
}

// row is a list row that can be used again for another element.
type row struct {
	tw.ListTile
	p      *page
	i      int
	symbol tw.Text
	button tw.TextButton
}

// New builds the app's screen.
func New() tw.Widget {
	p := &page{status: tw.NewValue("No favourites")}
	for i := range p.details {
		p.details[i] = "Atomic number " + strconv.Itoa(i+1)
	}
	return &tw.Scaffold{
		AppBar: &tw.AppBar{Title: "Elements"},
		Body: &tw.Column{
			CrossAxisAlignment: tw.CrossAxisStretch,
			Children: []tw.Widget{
				&tw.Builder{Builder: func(t *tw.Theme) tw.Widget {
					return &tw.Container{
						Color:   paint.Hex(0xE8DEF8),
						Padding: tw.Symmetric(t.Px(24), t.Px(8)),
						Child:   &tw.Text{Value: p.status, Style: tw.BodySmall, Color: paint.Hex(0x1D192B)},
					}
				}},
				&tw.Expanded{Child: &tw.ListView{
					ItemCount:   len(elements),
					ItemBuilder: p.row,
					Separated:   true,
				}},
			},
		},
	}
}

func (p *page) row(i int, old tw.Widget) tw.Widget {
	r, ok := old.(*row)
	if !ok {
		r = &row{p: p}
		r.symbol.Style = tw.TitleLarge
		r.button.OnPressed = r.toggle
		r.Leading, r.Trailing = &r.symbol, &r.button
	}
	r.i = i
	r.symbol.Data = elements[i].Symbol
	r.Title, r.Subtitle = elements[i].Name, p.details[i]
	r.label()
	return r
}

// Layout sets the width that lines the names up, for the theme's sizes.
func (r *row) Layout(c tw.Constraints) tw.Size {
	r.LeadingWidth = r.Theme().Px(48)
	return r.ListTile.Layout(c)
}

func (r *row) label() {
	r.button.Label = "Add"
	if r.p.favourite[r.i] {
		r.button.Label = "Added"
	}
}

func (r *row) toggle() {
	p := r.p
	p.favourite[r.i] = !p.favourite[r.i]
	if p.favourite[r.i] {
		p.count++
	} else {
		p.count--
	}
	r.label()
	r.button.MarkLayout()
	switch p.count {
	case 0:
		p.status.Set("No favourites")
	case 1:
		p.status.Set("1 favourite")
	default:
		p.status.Set(strconv.Itoa(p.count) + " favourites")
	}
}
