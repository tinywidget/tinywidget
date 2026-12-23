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

import "tinywidget/paint"

// Widget is a part of the screen. To make your own, embed Node, which has
// everything except Layout, and add the methods you need:
//
//   - ChildCount and ChildAt, if it has children
//   - Paint, from Painter, if it draws something itself
//   - Pointer, from PointerHandler, if it reacts to touch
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

// PointerHandler is a widget that reacts to touch.
type PointerHandler interface{ Pointer(e PointerEvent) }

// Mounter is a widget that is told when it becomes part of an app.
type Mounter interface{ Mount() }

// PointerKind says what a finger did.
type PointerKind uint8

const (
	PointerDown PointerKind = iota
	PointerMove
	PointerUp
)

// PointerEvent goes to the widget that was under the finger when it landed,
// until it lifts, even if it has moved away by then.
type PointerEvent struct {
	Kind PointerKind
	X, Y int // from the widget's top left
}

// Node is the part all widgets share. Embed it by value and leave it alone.
type Node struct {
	app     *App
	parent  *Node
	painter Painter

	cons        Constraints // that size was the answer to
	size        Size
	pos         paint.Point // in the parent
	needsLayout bool
	needsPaint  bool

	abs   paint.Rect // on the screen
	drawn paint.Rect // where it was last painted; empty if never
}

func (n *Node) Base() *Node        { return n }
func (n *Node) ChildCount() int    { return 0 }
func (n *Node) ChildAt(int) Widget { return nil }

// Size is the size the last layout gave the widget.
func (n *Node) Size() Size { return n.size }

// Bounds is where the widget is on the screen.
func (n *Node) Bounds() paint.Rect { return n.abs }

// Theme is the app's theme. It is only there once the widget is mounted.
func (n *Node) Theme() *Theme { return n.app.theme }

// MarkPaint asks for the widget to be redrawn at its present size.
func (n *Node) MarkPaint() {
	if n.app != nil {
		n.app.mark(n.abs)
	}
}

// MarkLayout asks for the widget to be laid out and redrawn.
func (n *Node) MarkLayout() {
	n.needsPaint = true
	for p := n; p != nil; p = p.parent {
		p.needsLayout = true
	}
	if n.app != nil {
		n.app.needsLayout = true
	}
}

// mount makes w and everything below it part of an app.
func mount(app *App, parent *Node, w Widget) {
	n := w.Base()
	if n.app != nil {
		panic("tinywidget: a widget is used in two places")
	}
	n.app, n.parent = app, parent
	n.painter, _ = w.(Painter)
	n.needsLayout, n.needsPaint = true, true
	if m, ok := w.(Mounter); ok {
		m.Mount()
	}
	for i := range w.ChildCount() {
		mount(app, n, w.ChildAt(i))
	}
}

// LayoutChild lays w out and returns its size. If nothing in it changed since
// the last time, that costs almost nothing.
func LayoutChild(w Widget, c Constraints) Size {
	n := w.Base()
	if n.needsLayout || n.cons != c {
		n.needsLayout, n.cons = false, c
		n.size = c.Constrain(w.Layout(c))
	}
	return n.size
}

// PlaceChild puts w at x, y in its parent.
func PlaceChild(w Widget, x, y int) { w.Base().pos = paint.Point{X: x, Y: y} }

// locate finds where w is on the screen after a layout, and marks what has to
// be redrawn because it moved, grew, shrank or changed.
func locate(w Widget, origin paint.Point) {
	n := w.Base()
	at := paint.Point{X: origin.X + n.pos.X, Y: origin.Y + n.pos.Y}
	n.abs = paint.XYWH(at.X, at.Y, n.size.W, n.size.H)
	if n.painter != nil && (n.needsPaint || n.abs != n.drawn) {
		n.app.mark(n.drawn)
		n.app.mark(n.abs)
		n.drawn = n.abs
	}
	n.needsPaint = false
	for i := range w.ChildCount() {
		locate(w.ChildAt(i), at)
	}
}

// hit returns the innermost widget at p that reacts to touch, or nil.
func hit(w Widget, p paint.Point) Widget {
	if !w.Base().abs.Contains(p) {
		return nil
	}
	for i := w.ChildCount() - 1; i >= 0; i-- { // the last child is on top
		if h := hit(w.ChildAt(i), p); h != nil {
			return h
		}
	}
	if _, ok := w.(PointerHandler); ok {
		return w
	}
	return nil
}

// one is ChildCount for widgets with an optional child.
func one(child Widget) int {
	if child == nil {
		return 0
	}
	return 1
}
