package tinywidget

import (
	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/icons"
)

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
	c.Fill(paint.XYWH(0, 0, s.size.W, s.size.H), s.BackgroundColor.Or(s.Theme().Colors.Surface).WithOpacity(100))
}

// AppBar is the bar at the top of a page. On a page that was pushed it has a
// button to go back.
type AppBar struct {
	Node
	Title   string
	Actions []Widget // on the right, such as IconButtons

	back IconButton
}

func (b *AppBar) Mount() {
	b.back.Icon = icons.ArrowBack
	b.back.OnPressed = func() { b.app.Pop() }
}

// hasBack is known once the bar is mounted, before its children are.
func (b *AppBar) hasBack() bool {
	return b.layer != nil && b.layer.page != nil && b.layer.page.level > 0
}

func (b *AppBar) ChildCount() int {
	if b.hasBack() {
		return len(b.Actions) + 1
	}
	return len(b.Actions)
}

func (b *AppBar) ChildAt(i int) Widget {
	if b.hasBack() {
		if i == 0 {
			return &b.back
		}
		i--
	}
	return b.Actions[i]
}

func (b *AppBar) Layout(c Constraints) Size {
	grid := b.Theme().Grid
	size := Size{c.MaxW, b.Theme().AppBarHeight}
	loose := Constraints{0, size.W, 0, size.H}
	if b.hasBack() {
		s := LayoutChild(&b.back, loose)
		PlaceChild(&b.back, grid, (size.H-s.H)/2)
	}
	before := b.titleEnd()
	x := size.W - 2*grid
	for i := len(b.Actions) - 1; i >= 0; i-- {
		s := LayoutChild(b.Actions[i], loose)
		x -= s.W
		PlaceChild(b.Actions[i], x, (size.H-s.H)/2)
	}
	if b.titleEnd() != before {
		b.needsPaint = true
	}
	return size
}

// titleEnd is where the actions begin.
func (b *AppBar) titleEnd() int {
	if len(b.Actions) == 0 {
		return 0
	}
	return b.Actions[0].Base().pos.X
}

func (b *AppBar) Opaque() bool { return true }

func (b *AppBar) Paint(c *paint.Canvas) {
	t := b.Theme()
	f := t.Fonts[TitleLarge]
	c.Fill(paint.XYWH(0, 0, b.size.W, b.size.H), t.Colors.SurfaceContainer)
	x, right := 6*t.Grid, b.size.W-4*t.Grid
	if b.hasBack() {
		x = b.back.size.W + 3*t.Grid
	}
	if len(b.Actions) > 0 {
		right = b.Actions[0].Base().pos.X - 2*t.Grid
	}
	oneLine(c, f, x, (b.size.H-f.Height())/2, right-x, b.Title, t.Colors.OnSurface)
}
