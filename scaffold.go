package tinywidget

import "tinywidget/paint"

// Scaffold is a page: a bar at the top and a body below it. While the
// keyboard is up, the body gets the room above it.
type Scaffold struct {
	Node
	AppBar          Widget // usually an *AppBar
	Body            Widget
	BackgroundColor paint.Color // the theme's Surface if not set
}

func (s *Scaffold) ChildCount() int { return one(s.AppBar) + one(s.Body) }

func (s *Scaffold) ChildAt(i int) Widget {
	if i == 0 && s.AppBar != nil {
		return s.AppBar
	}
	return s.Body
}

func (s *Scaffold) Layout(c Constraints) Size {
	size := c.Constrain(Size{c.MaxW, c.MaxH})
	top := 0
	if s.AppBar != nil {
		top = LayoutChild(s.AppBar, Constraints{size.W, size.W, 0, size.H}).H
		PlaceChild(s.AppBar, 0, 0)
	}
	if s.Body != nil {
		LayoutChild(s.Body, Constraints{0, size.W, 0, max(size.H-top-s.app.inset, 0)})
		PlaceChild(s.Body, 0, top)
	}
	return size
}

func (s *Scaffold) Opaque() bool { return true }

func (s *Scaffold) Paint(c *paint.Canvas) {
	c.Fill(paint.XYWH(0, 0, s.size.W, s.size.H), s.BackgroundColor.Or(s.Theme().Colors.Surface))
}

// AppBar is the bar at the top of a page.
type AppBar struct {
	Node
	Title string
}

func (b *AppBar) Layout(c Constraints) Size { return Size{c.MaxW, b.Theme().AppBarHeight} }

func (b *AppBar) Opaque() bool { return true }

func (b *AppBar) Paint(c *paint.Canvas) {
	t := b.Theme()
	f := t.Fonts[TitleLarge]
	c.Fill(paint.XYWH(0, 0, b.size.W, b.size.H), t.Colors.SurfaceContainer)
	c.Text(f, 24, (b.size.H-f.Height())/2, b.Title, t.Colors.OnSurface)
}
