package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// ListTile is a row with one or two lines of text and room for a widget on
// each side.
type ListTile struct {
	Node
	Title, Subtitle   string
	Leading, Trailing Widget
	LeadingWidth      int // so that titles line up; the widget's own if 0
	OnTap             func()
	press
}

func (t *ListTile) ChildCount() int { return one(t.Leading) + one(t.Trailing) }

func (t *ListTile) ChildAt(i int) Widget {
	if i == 0 && t.Leading != nil {
		return t.Leading
	}
	return t.Trailing
}

func (t *ListTile) Pointer(e PointerEvent) { t.handle(&t.Node, e, t.OnTap) }

func (t *ListTile) CanFocus() bool                { return t.OnTap != nil }
func (t *ListTile) Key(k Key) bool                { return tapKey(k, t.OnTap) }
func (t *ListTile) FocusShape() (paint.Rect, int) { return t.whole(), 0 }

func (t *ListTile) Layout(c Constraints) Size {
	th := t.Theme()
	size := c.Constrain(Size{c.MaxW, th.TileHeight})
	loose := Constraints{0, size.W / 2, 0, size.H}
	before := t.sides()
	if t.Leading != nil {
		s := LayoutChild(t.Leading, loose)
		PlaceChild(t.Leading, th.TilePad+max(t.LeadingWidth-s.W, 0)/2, (size.H-s.H)/2)
	}
	if t.Trailing != nil {
		s := LayoutChild(t.Trailing, loose)
		PlaceChild(t.Trailing, size.W-th.TilePad-s.W, (size.H-s.H)/2)
	}
	if t.sides() != before {
		t.needsPaint = true // the text has more or less room now
	}
	return size
}

// sides is how wide the widgets beside the text are.
func (t *ListTile) sides() (w [2]int) {
	if t.Leading != nil {
		w[0] = t.Leading.Base().size.W
	}
	if t.Trailing != nil {
		w[1] = t.Trailing.Base().size.W
	}
	return w
}

func (t *ListTile) Paint(c *paint.Canvas) {
	th := t.Theme()
	if t.pressed {
		c.Fill(paint.XYWH(0, 0, t.size.W, t.size.H), th.Colors.SurfacePressed)
	}
	x0, x1 := th.TilePad, t.size.W-th.TilePad
	if t.Leading != nil {
		x0 += max(t.LeadingWidth, t.Leading.Base().size.W) + th.TilePad
	}
	if t.Trailing != nil {
		x1 -= t.Trailing.Base().size.W + th.TilePad/2
	}
	title, sub := th.Fonts[BodyMedium], th.Fonts[BodySmall]
	y := (t.size.H - title.Height()) / 2
	if t.Subtitle != "" {
		y -= sub.Height() / 2
		oneLine(c, sub, x0, y+title.Height(), x1-x0, t.Subtitle, th.Colors.OnSurfaceVariant)
	}
	oneLine(c, title, x0, y, x1-x0, t.Title, th.Colors.OnSurface)
}

// oneLine draws s, ending in "…" if it is wider than w.
func oneLine(c *paint.Canvas, f *paint.Font, x, y, w int, s string, col paint.Color) {
	if f.Width(s) > w {
		x = c.Text(f, x, y, f.Fit(s, w-f.Width("…")), col)
		s = "…"
	}
	c.Text(f, x, y, s, col)
}

// Divider is a thin line across its parent.
type Divider struct {
	Node
	Height int // the space it takes, with the line in the middle; 1 if 0
}

func (d *Divider) Layout(c Constraints) Size { return Size{fill(c).W, max(d.Height, 1)} }

func (d *Divider) Paint(c *paint.Canvas) {
	c.Fill(paint.XYWH(0, d.size.H/2, d.size.W, 1), d.Theme().Colors.OutlineVariant)
}
