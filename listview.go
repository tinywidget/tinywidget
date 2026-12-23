package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// ListView scrolls through rows of equal height. Only the rows on the screen
// and a few around them exist, so the list can be very long. It takes all the
// room it can get, so in a Column it has to be in an Expanded.
type ListView struct {
	Node
	ItemCount int
	// ItemBuilder returns the widget for row i. old is nil, or a row that has
	// scrolled away. Changing old and returning it saves memory. Its Values
	// may be others then, but its children must stay the same widgets. See
	// examples/elements.
	ItemBuilder func(i int, old Widget) Widget
	ItemExtent  int  // height of a row; the theme's TileHeight if 0
	Separated   bool // draw a line below each row

	view viewport
	rows []Widget // for each slot of the view
}

// Refresh builds the rows again, after ItemCount or what they show changed.
func (l *ListView) Refresh() {
	if l.app != nil {
		l.view.setHeight(l.ItemCount * l.extent())
		l.view.repaint()
	}
}

// Offset is how far the list is scrolled, in pixels. It is less than 0 while
// the list is pulled past its start.
func (l *ListView) Offset() int { return l.view.offset }

// ScrollTo moves smoothly until the offset is y, or as close to that as the
// ends allow. Row i is at i times the height of a row.
func (l *ListView) ScrollTo(y int) { l.view.pos.ScrollTo(float32(y)) }

// Item returns the widget that shows row i, or nil if there is none now,
// because the row is too far off the screen.
func (l *ListView) Item(i int) Widget {
	if len(l.rows) == 0 || i < 0 || l.view.slots[i%len(l.rows)] != i+1 {
		return nil
	}
	return l.rows[i%len(l.rows)]
}

func (l *ListView) extent() int {
	if l.ItemExtent > 0 {
		return l.ItemExtent
	}
	return l.Theme().TileHeight
}

func (l *ListView) viewport() *viewport { return &l.view }
func (l *ListView) Mount()              { l.view.mount(&l.Node, l) }

func (l *ListView) Unmount() {
	l.dropRows()
	l.view.unmount()
}

func (l *ListView) dropRows() {
	for _, w := range l.rows {
		if w != nil {
			unmount(w)
		}
	}
	l.rows = nil
}

func (l *ListView) Layout(c Constraints) Size {
	l.size = viewSize(c)
	if l.view.resize(l.size, l.extent()) {
		l.dropRows()
		l.rows = make([]Widget, len(l.view.slots))
	}
	l.view.setHeight(l.ItemCount * l.extent())
	return l.size
}

func (l *ListView) Opaque() bool          { return true }
func (l *ListView) Paint(c *paint.Canvas) { l.view.show(c) }

func (l *ListView) arrange() {
	if !l.view.needsLayout {
		return
	}
	l.view.needsLayout = false
	for slot, t := range l.view.slots {
		if t > 0 && l.rows[slot].Base().needsLayout {
			l.place(l.rows[slot], t-1)
		}
	}
}

func (l *ListView) place(w Widget, i int) {
	LayoutChild(w, Tight(l.size.W, l.view.tile))
	PlaceChild(w, 0, i*l.view.tile)
	locate(w, paint.Point{})
}

func (l *ListView) bind(i, slot int) {
	old := l.rows[slot]
	w := l.ItemBuilder(i, old)
	switch {
	case w != old:
		if old != nil {
			unmount(old)
		}
		mount(l.app, &l.view.layer, nil, w)
		l.rows[slot] = w
	default:
		relayout(w)
	}
	l.place(w, i)
}

func (l *ListView) paint(i int, clip paint.Rect) {
	l.app.paint(l.rows[i%len(l.rows)], clip)
	if l.Separated {
		y := (i + 1) * l.view.tile
		c := &l.app.canvas
		c.Clip, c.Origin = clip.Add(l.app.shift), l.app.shift
		c.Fill(paint.Rect{X0: l.Theme().TilePad, Y0: y - 1, X1: l.size.W, Y1: y}, l.Theme().Colors.OutlineVariant)
	}
}

func (l *ListView) hit(p paint.Point, f *found) {
	if p.Y < 0 || p.Y >= l.view.bounds.Y1 {
		return
	}
	i := p.Y / l.view.tile
	if slot := i % len(l.rows); l.view.slots[slot] == i+1 {
		hit(l.rows[slot], p, f)
	}
}

// SingleChildScrollView scrolls a child that may be taller than the screen.
// All of the child exists all the time; for many rows, use a ListView. It
// takes all the room it can get, so in a Column it has to be in an Expanded.
type SingleChildScrollView struct {
	Node
	Child Widget
	view  viewport
}

// Offset is how far the child is scrolled, in pixels.
func (s *SingleChildScrollView) Offset() int { return s.view.offset }

// ScrollTo moves smoothly until the offset is y, or as close to that as the
// ends allow.
func (s *SingleChildScrollView) ScrollTo(y int) { s.view.pos.ScrollTo(float32(y)) }

func (s *SingleChildScrollView) viewport() *viewport { return &s.view }

func (s *SingleChildScrollView) Mount() {
	s.view.mount(&s.Node, s)
	mount(s.app, &s.view.layer, nil, s.Child)
}

func (s *SingleChildScrollView) Unmount() {
	unmount(s.Child)
	s.view.unmount()
}

func (s *SingleChildScrollView) Layout(c Constraints) Size {
	const tile = 64
	s.size = viewSize(c)
	s.view.resize(s.size, tile)
	s.view.needsLayout = true
	return s.size
}

func (s *SingleChildScrollView) Opaque() bool          { return true }
func (s *SingleChildScrollView) Paint(c *paint.Canvas) { s.view.show(c) }

func (s *SingleChildScrollView) arrange() {
	if !s.view.needsLayout {
		return
	}
	s.view.needsLayout = false
	h := LayoutChild(s.Child, Constraints{s.size.W, s.size.W, 0, Inf}).H
	if h != s.view.bounds.Y1 || s.view.bounds.X1 != s.size.W {
		// The scroll bar changes too, and what is past the end.
		s.view.setHeight(max(h, s.view.bounds.Y1))
		s.view.repaint()
	}
	PlaceChild(s.Child, 0, 0)
	locate(s.Child, paint.Point{})
	s.view.setHeight(h)
}

func (s *SingleChildScrollView) bind(int, int) {}

func (s *SingleChildScrollView) paint(_ int, clip paint.Rect) { s.app.paint(s.Child, clip) }

func (s *SingleChildScrollView) hit(p paint.Point, f *found) { hit(s.Child, p, f) }

// viewSize is the size of a scroll view, which has to have limits. Without
// them it would be invisible.
func viewSize(c Constraints) Size {
	if c.MaxW == Inf || c.MaxH == Inf {
		panic("tinywidget: a scroll view has no limit to its size; in a Row or Column, put it in an Expanded")
	}
	return Size{c.MaxW, c.MaxH}
}

// fill is the biggest size c allows, or the smallest where it has no limit.
func fill(c Constraints) Size {
	s := Size{c.MaxW, c.MaxH}
	if c.MaxW == Inf {
		s.W = c.MinW
	}
	if c.MaxH == Inf {
		s.H = c.MinH
	}
	return s
}
