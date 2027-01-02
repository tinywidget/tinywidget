package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// TextAlign places lines within the text's width.
type TextAlign uint8

const (
	AlignLeft TextAlign = iota
	AlignCenter
	AlignRight
)

// Text shows a string, broken into lines where it doesn't fit.
type Text struct {
	Node
	Data  string
	Value *Value[string] // if set, is shown instead of Data

	Style     TextRole
	Font      *paint.Font // instead of the one that Style picks
	Height    int         // from line to line, in pixels; the font's if 0
	Color     paint.Color // the theme's OnSurface if not set
	TextAlign TextAlign
	MaxLines  int // 0 is no limit; text that is cut off ends in "…"

	follower[string]
}

func (t *Text) Mount()   { t.follow(t.Value, &t.Node, (*Node).MarkLayout) }
func (t *Text) Unmount() { t.follow(nil, &t.Node, nil) }

func (t *Text) text() string {
	if t.Value != nil {
		return t.Value.Get()
	}
	return t.Data
}

// font returns the font and how far apart the lines are.
func (t *Text) font() (f *paint.Font, line int) {
	f = t.Font
	if f == nil {
		f = t.Theme().Fonts[t.Style]
	}
	line = t.Height
	if line == 0 {
		line = f.Height()
	}
	return f, line
}

func (t *Text) Layout(c Constraints) Size {
	t.Mount() // the value may be another one
	f, height := t.font()
	lines, w := 0, 0
	for rest := t.text(); lines == 0 || rest != ""; {
		var line string
		line, rest = f.Line(rest, c.MaxW)
		lines++
		if lines == t.MaxLines && rest != "" {
			w = c.MaxW         // cut off, so it needs all there is
			if c.MaxW == Inf { // then only a newline can have cut it
				w = f.Width(line) + f.Width("…")
			}
			break
		}
		w = max(w, f.Width(line))
	}
	return Size{w, lines * height}
}

func (t *Text) Paint(c *paint.Canvas) {
	f, height := t.font()
	col := t.Color.Or(t.Theme().Colors.OnSurface)
	y := (height - f.Height()) / 2
	for n, rest := 1, t.text(); rest != ""; n++ {
		var line string
		all := rest
		line, rest = f.Line(rest, t.size.W)
		cut := n == t.MaxLines && rest != ""
		w := f.Width(line)
		if cut {
			dots := f.Width("…")
			line, _ = f.Line(all, Inf) // up to a newline
			line = f.Fit(line, t.size.W-dots)
			w = f.Width(line) + dots
		}
		x := 0
		switch t.TextAlign {
		case AlignCenter:
			x = (t.size.W - w) / 2
		case AlignRight:
			x = t.size.W - w
		}
		x = c.Text(f, x, y, line, col)
		if cut {
			c.Text(f, x, y, "…", col)
			return
		}
		y += height
	}
}
