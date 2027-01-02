// Package tinywidget is a UI toolkit for microcontrollers with a touchscreen,
// with Flutter's widget names and layout rules.
//
// Unlike in Flutter, widgets are not rebuilt. An app builds its screen once,
// and shows changing content through a Value:
//
//	count := tw.NewValue("0")
//	page := &tw.Center{Child: &tw.Text{Value: count}}
//	...
//	count.Set("1") // redraws just that text
//
// Widgets, values and the app belong to one goroutine, the one that calls
// App.Run. Others hand it work with App.Post.
package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// Widget is a part of the screen. To make your own, embed Node, which has
// everything except Layout, and add the methods you need:
//
//   - ChildCount and ChildAt, if it has children
//   - Paint, from Painter, if it draws something itself
//   - Pointer, from PointerHandler, if it reacts to touch
//   - CanFocus and Key, from Focusable, if a keyboard or buttons can reach it
//   - Opaque, from Opaquer, if it hides everything behind it
//   - Mount, from Mounter, if it has to prepare, such as listen to a Value
type Widget interface {
	// Layout picks a size within c. A widget with children calls LayoutChild
	// and PlaceChild for each of them.
	Layout(c Constraints) Size
	ChildCount() int
	ChildAt(i int) Widget
	Base() *Node
}

// Painter is a widget that draws. Its children are painted on top.
type Painter interface {
	// Paint draws the widget with its top left at 0, 0. Drawing outside its
	// size has no effect. It is called again for every part of the screen
	// that has to be redrawn, so it must not change anything.
	Paint(c *paint.Canvas)
}

// Opaquer is a Painter that can say that it covers its whole rectangle. What
// is behind it then doesn't have to be painted.
type Opaquer interface{ Opaque() bool }

// PointerHandler is a widget that reacts to touch.
type PointerHandler interface{ Pointer(e PointerEvent) }

// Mounter is a widget that is told when it becomes part of an app.
type Mounter interface{ Mount() }

// Unmounter is a widget that is told when it leaves the app, such as a list
// row that scrolled away.
type Unmounter interface{ Unmount() }

// PointerKind says what a finger did.
type PointerKind uint8

const (
	PointerDown PointerKind = iota
	PointerMove
	PointerUp
	PointerCancel // a scroll view took the finger over
)

// PointerEvent goes to the widget that was under the finger when it landed,
// until it lifts, even if it has moved away by then. If the finger starts to
// scroll instead, the last event is a PointerCancel.
type PointerEvent struct {
	Kind PointerKind
	X, Y int // from the widget's top left
}

// Node is the part all widgets share. Embed it by value and leave it alone.
type Node struct {
	app     *App
	layer   *layer // the pixels it is painted in
	parent  *Node  // nil at the top of a layer
	theme   *Theme // of the app, or of the Themed around it
	painter Painter
	opaquer Opaquer

	cons        Constraints // that size was the answer to
	size        Size
	pos         paint.Point // in the parent
	needsLayout bool
	needsPaint  bool
	kept        bool // stays mounted while a builder replaces what is around it

	abs   paint.Rect // in the layer
	drawn paint.Rect // where it was last painted; empty if never
}

func (n *Node) Base() *Node        { return n }
func (n *Node) ChildCount() int    { return 0 }
func (n *Node) ChildAt(int) Widget { return nil }

// Size is the size the last layout gave the widget.
func (n *Node) Size() Size { return n.size }

// Bounds is where the widget is on the screen, or, inside a scroll view, in
// its contents. See also App.OnScreen.
func (n *Node) Bounds() paint.Rect { return n.abs }

// App is the app the widget is in, or nil.
func (n *Node) App() *App { return n.app }

// Theme is the theme of the Themed around the widget, or the app's. It is only
// there once the widget is mounted.
func (n *Node) Theme() *Theme { return n.theme }

// MarkPaint asks for the widget to be redrawn at its present size.
func (n *Node) MarkPaint() {
	if n.app != nil {
		n.layer.mark(n.abs)
	}
}

// MarkLayout asks for the widget to be laid out and redrawn.
func (n *Node) MarkLayout() {
	n.needsPaint = true
	n.markChildren()
}

// markChildren asks for a new layout, but only what moves is redrawn.
func (n *Node) markChildren() {
	for p := n; p != nil; p = p.parent {
		p.needsLayout = true
	}
	if n.app != nil {
		n.layer.needsLayout = true
	}
}

// layer is a set of pixels that widgets are painted in: a page, or the
// contents of a scroll view.
type layer struct {
	page        *page // nil for a scroll view's contents
	theme       *Theme
	needsLayout bool
	bounds      paint.Rect
	damage      region
	strips      []*SingleChildScrollView // the horizontal ones in it
}

// mark asks for the part of r that is in the layer to be repainted.
func (l *layer) mark(r paint.Rect) {
	r = r.Intersect(l.bounds)
	l.damage.add(r)
	for _, s := range l.strips {
		if s.behindOK && !r.Intersect(s.abs).Empty() {
			s.behindOK = false // it may be what is behind that changed
		}
	}
}

// mount makes w and everything below it part of an app.
func mount(app *App, l *layer, parent *Node, w Widget) {
	n := w.Base()
	theme := l.theme
	if parent != nil {
		theme = parent.theme
	}
	if n.kept {
		n.kept = false
		if n.layer == l {
			n.parent = parent
			if themeAround(w) != theme {
				retheme(w, theme)
			}
			return
		}
		unmount(w) // its pixels are elsewhere now
	}
	if n.app != nil {
		panic("tinywidget: a widget is used in two places")
	}
	n.app, n.layer, n.parent, n.theme = app, l, parent, theme
	n.painter, _ = w.(Painter)
	n.opaquer, _ = w.(Opaquer)
	n.drawn = paint.Rect{}
	n.needsLayout, n.needsPaint = true, true
	app.mountTicker(w)
	if m, ok := w.(Mounter); ok {
		m.Mount()
	}
	for i := range w.ChildCount() {
		mount(app, l, n, w.ChildAt(i))
	}
}

// unmount takes w and everything below it out of its app.
func unmount(w Widget) {
	if w.Base().kept {
		return
	}
	for i := range w.ChildCount() {
		unmount(w.ChildAt(i))
	}
	if u, ok := w.(Unmounter); ok {
		u.Unmount()
	}
	w.Base().app.unmountTicker(w)
	w.Base().loseFocus()
	w.Base().app = nil
}

// swapChildren mounts and unmounts what it takes for n to have other children.
func swapChildren(n *Node, old, children []Widget) {
	if n.app == nil {
		return // mount does it all later
	}
	for _, w := range children {
		if b := w.Base(); b.app != nil && b.parent == n {
			b.kept = true
		}
	}
	for _, w := range old {
		if w == nil {
			panic("tinywidget: Children was changed before SetChildren; give it a new slice")
		}
		if b := w.Base(); b.app != nil && !b.kept { // without an app, it was only just added
			b.MarkPaint() // what it covered
			unmount(w)
		}
	}
	for _, w := range children {
		mount(n.app, n.layer, n, w)
	}
	n.markChildren()
}

// LayoutChild lays w out and returns its size. If nothing in it changed since
// the last time, that costs almost nothing.
func LayoutChild(w Widget, c Constraints) Size {
	n := w.Base()
	if n.app == nil {
		panic("tinywidget: a widget was put in another that is already in an app; use SetChildren or a ValueListenableBuilder")
	}
	if n.needsLayout || n.cons != c {
		n.needsLayout, n.cons = false, c
		n.size = c.Constrain(w.Layout(c))
	}
	return n.size
}

// PlaceChild puts w at x, y in its parent.
func PlaceChild(w Widget, x, y int) { w.Base().pos = paint.Point{X: x, Y: y} }

// locate finds where w is in its layer after a layout, and marks what has to
// be redrawn because it moved, grew, shrank or changed.
func locate(w Widget, origin paint.Point) {
	n := w.Base()
	at := paint.Point{X: origin.X + n.pos.X, Y: origin.Y + n.pos.Y}
	n.abs = paint.XYWH(at.X, at.Y, n.size.W, n.size.H)
	if n.painter != nil && (n.needsPaint || n.abs != n.drawn) {
		n.layer.mark(n.abs)
		// What it no longer covers. Keeping that apart matters when a big
		// widget shrinks a little: only what is behind that part is painted.
		for _, r := range n.drawn.Minus(n.abs) {
			n.layer.mark(r)
		}
		n.drawn = n.abs
	}
	n.needsPaint = false
	for i := range w.ChildCount() {
		locate(w.ChildAt(i), at)
	}
}

// found is what a finger landed on.
type found struct {
	target Widget      // the innermost widget that reacts to touch, or nil
	shift  paint.Point // from the target's layer to the screen
	view   *viewport   // the scroll view around it, or nil

	strip *SingleChildScrollView // the horizontal one around it, or nil
}

// hit looks for what is at p, a position in w's layer. It returns whether it
// found anything that reacts.
func hit(w Widget, p paint.Point, f *found) bool {
	n := w.Base()
	if !n.abs.Contains(p) {
		return false
	}
	strip, _ := w.(*SingleChildScrollView)
	if strip != nil && !strip.sideways() {
		strip = nil
	}
	if s, ok := w.(scrollable); ok && strip == nil {
		v := s.viewport()
		f.view = v
		f.shift = paint.Point{X: n.abs.X0, Y: n.abs.Y0 - v.offset}
		v.src.hit(paint.Point{X: p.X - f.shift.X, Y: p.Y - f.shift.Y}, f)
		return true
	}
	for i := w.ChildCount() - 1; i >= 0; i-- { // the last child is on top
		if hit(w.ChildAt(i), p, f) {
			if f.strip == nil {
				f.strip = strip
			}
			return true
		}
	}
	if f.strip == nil {
		f.strip = strip
	}
	if _, ok := w.(PointerHandler); ok {
		f.target = w
		return true
	}
	return false
}

// one is ChildCount for widgets with an optional child.
func one(child Widget) int {
	if child == nil {
		return 0
	}
	return 1
}
