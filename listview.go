package tinywidget

import (
	"slices"
	"time"

	"github.com/tinywidget/tinywidget/paint"
)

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
	if at := &l.layer.page.at; at.list == l {
		*at = place{}
	}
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
	l.bindFocus(i, slot)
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

// Axis is a direction to scroll in.
type Axis uint8

const (
	Vertical Axis = iota
	Horizontal
)

// SingleChildScrollView scrolls a child that may be bigger than the screen.
// All of the child exists all the time; for many rows, use a ListView. It
// takes all the room it can get, so in a Column it has to be in an Expanded.
//
// A Horizontal one is as high as its child. It can be inside a vertical one,
// and what is behind it shines through.
type SingleChildScrollView struct {
	Node
	ScrollDirection Axis // can't change while the widget is on a page
	Child           Widget
	HideScrollBar   bool // of a vertical one; a horizontal one never has any
	// OnScroll is called when the offset has changed, before the next layout.
	OnScroll func(offset int)
	// OnPull is called when a finger lets go of a vertical one that it has
	// pulled down past its start, with the pixels it has pulled for. It can
	// close the page if that is enough, for example.
	OnPull func(by int)

	view viewport

	// For a horizontal one:
	last     time.Time   // of the last tick
	moved    bool        // since the last frame
	behind   paint.Image // what is behind it, so that moving it is quick
	behindOK bool        // that is up to date
}

// Offset is how far the child is scrolled, in pixels.
func (s *SingleChildScrollView) Offset() int { return s.view.offset }

// ScrollTo moves smoothly until the offset is at, or as close to that as the
// ends allow.
func (s *SingleChildScrollView) ScrollTo(at int) { s.view.pos.ScrollTo(float32(at)) }

// JumpTo goes to an offset at once.
func (s *SingleChildScrollView) JumpTo(at int) {
	p := &s.view.pos
	p.Jump(min(max(float32(at), 0), max(p.Content-p.View, 0)))
	p.Nudge()
}

func (s *SingleChildScrollView) sideways() bool { return s.ScrollDirection == Horizontal }

func (s *SingleChildScrollView) viewport() *viewport { return &s.view }

// A vertical view's child is in a layer of its own, so for its parents it has
// none. A horizontal one's is painted with everything else, only further left.

func (s *SingleChildScrollView) ChildCount() int {
	if s.sideways() {
		return one(s.Child)
	}
	return 0
}

func (s *SingleChildScrollView) ChildAt(int) Widget { return s.Child }

func (s *SingleChildScrollView) Mount() {
	if s.sideways() {
		s.app.addTicker(s)
		s.layer.strips = append(s.layer.strips, s)
		return
	}
	s.view.mount(&s.Node, s)
	if s.Child != nil {
		mount(s.app, &s.view.layer, nil, s.Child)
	}
}

func (s *SingleChildScrollView) Unmount() {
	if s.sideways() {
		s.app.dropTicker(s)
		if i := slices.Index(s.layer.strips, s); i >= 0 {
			s.layer.strips = slices.Delete(s.layer.strips, i, i+1)
		}
		s.app.freeLayer(s.behind.Pix)
		s.behind, s.behindOK = paint.Image{}, false
		return
	}
	if s.Child != nil {
		unmount(s.Child)
	}
	s.view.unmount()
}

func (s *SingleChildScrollView) Layout(c Constraints) Size {
	if s.sideways() {
		return s.layoutSideways(c)
	}
	const tile = 64
	s.size = viewSize(c)
	s.view.resize(s.size, tile)
	s.view.needsLayout = true
	return s.size
}

func (s *SingleChildScrollView) layoutSideways(c Constraints) Size {
	if c.MaxW == Inf {
		noLimit()
	}
	size := Size{W: c.MaxW, H: c.MinH}
	if s.Child != nil {
		n := LayoutChild(s.Child, Constraints{0, Inf, c.MinH, c.MaxH})
		PlaceChild(s.Child, -s.view.offset, 0)
		size.H = n.H
		s.view.pos.Content = float32(n.W)
	}
	s.view.pos.View = float32(size.W)
	return size
}

// tick moves the child of a horizontal view along.
func (s *SingleChildScrollView) tick(now time.Time) {
	dt := min(float32(now.Sub(s.last).Seconds()), 0.05)
	s.last = now
	if s.Child == nil || !s.view.pos.Moving() {
		return
	}
	s.view.pos.Step(dt)
	if at := s.view.pos.Offset(); at != s.view.offset {
		// Nothing changes its size, so there is no need for a new layout.
		shiftBy(s.Child, s.view.offset-at)
		s.Child.Base().pos.X = -at
		s.view.offset = at
		s.moved = true
		if s.OnScroll != nil {
			s.OnScroll(at)
		}
		s.layer.damage.add(s.abs.Intersect(s.layer.bounds)) // what is behind it stays
	}
}

// captureStrips gets what is behind the horizontal views that move. v is the
// viewport that l belongs to, or nil for a page.
func (l *layer) captureStrips(v *viewport) {
	for _, s := range l.strips {
		if s.moved && !s.behindOK {
			s.capture(v)
		}
		s.moved = false
	}
}

func (s *SingleChildScrollView) capture(v *viewport) {
	a, w, h := s.app, s.abs.W(), s.abs.H()
	if a.bands != nil || v == nil && s.layer.page.modal || w == 0 || h == 0 {
		return // it is painted the slow way
	}
	if s.behind.W != w || s.behind.H != h {
		a.freeLayer(s.behind.Pix)
		s.behind = paint.Image{Pix: a.tryLayer(w, h), W: w, H: h}
	}
	if s.behind.Pix == nil {
		return
	}
	a.canvas = paint.NewCanvas(s.behind.Pix, w, h)
	a.shift = paint.Point{X: -s.abs.X0, Y: -s.abs.Y0}
	all := a.canvas.Clip
	a.canvas.Fill(all, s.layer.theme.Colors.Surface.WithOpacity(100))
	a.until, a.done = &s.Node, false
	if v == nil {
		a.paint(s.layer.page.root, s.abs)
	} else {
		v.src.paint(s.abs.Y0/v.tile, s.abs)
	}
	a.until = nil
	a.blit.Flush(s.behind, all)
	s.behindOK = true
}

// shiftBy moves w and everything in it sideways in its layer.
func shiftBy(w Widget, dx int) {
	n := w.Base()
	n.abs = n.abs.Add(paint.Point{X: dx})
	n.drawn = n.drawn.Add(paint.Point{X: dx})
	for i := range w.ChildCount() {
		shiftBy(w.ChildAt(i), dx)
	}
}

// Opaque is true for a horizontal view while it paints what is behind it.
func (s *SingleChildScrollView) Opaque() bool { return !s.sideways() || s.behindOK }

func (s *SingleChildScrollView) Paint(c *paint.Canvas) {
	if !s.sideways() {
		s.view.show(c)
	} else if s.behindOK {
		s.app.copyTo(c.Clip, s.behind, c.Clip.Add(paint.Point{X: -c.Origin.X, Y: -c.Origin.Y}))
	}
}

func (s *SingleChildScrollView) arrange() {
	if !s.view.needsLayout {
		return
	}
	s.view.needsLayout = false
	h := 0
	if s.Child != nil {
		h = LayoutChild(s.Child, Constraints{s.size.W, s.size.W, 0, Inf}).H
	}
	if h != s.view.bounds.Y1 || s.view.bounds.X1 != s.size.W {
		// The scroll bar changes too, and what is past the end.
		s.view.setHeight(max(h, s.view.bounds.Y1))
		s.view.repaint()
	}
	if s.Child != nil {
		PlaceChild(s.Child, 0, 0)
		locate(s.Child, paint.Point{})
	}
	s.view.setHeight(h)
}

func (s *SingleChildScrollView) bind(int, int) {}

func (s *SingleChildScrollView) paint(_ int, clip paint.Rect) {
	if s.Child != nil {
		s.app.paint(s.Child, clip)
	}
}

func (s *SingleChildScrollView) hit(p paint.Point, f *found) {
	if s.Child != nil {
		hit(s.Child, p, f)
	}
}

// viewSize is the size of a scroll view, which has to have limits. Without
// them it would be invisible.
func viewSize(c Constraints) Size {
	if c.MaxW == Inf || c.MaxH == Inf {
		noLimit()
	}
	return Size{c.MaxW, c.MaxH}
}

func noLimit() {
	panic("tinywidget: a scroll view has no limit to its size; in a Row or Column, put it in an Expanded")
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
