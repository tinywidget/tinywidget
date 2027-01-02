package tinywidget

import (
	"slices"

	"github.com/tinywidget/tinywidget/paint"
)

// Focusable is a widget that can be used without touching it, with a keyboard
// or with buttons on the device. Tab and the arrow keys go from one to the
// next, and the app draws a line around the one that has the focus.
type Focusable interface {
	Widget
	// CanFocus is false while the widget can't be used, such as a button that
	// is greyed out.
	CanFocus() bool
	// Key gets the keys pressed while the widget has the focus. It returns
	// false for those it has no use for. An arrow or Tab then goes to another
	// widget, and KeyEscape goes back a page. KeyEnter should do what a tap does.
	Key(k Key) bool
}

// FocusShaper is a Focusable that isn't a plain rectangle. An empty one draws
// no line at all, for a widget that shows by itself that it has the focus.
type FocusShaper interface {
	FocusShape() (r paint.Rect, radius int)
}

// place is where the focus is on a page. It outlasts the widget, because the
// rows of a list come and go, and builders make new widgets.
type place struct {
	w    Widget // nil if there is none now
	nth  int    // which one of the page it is, or of its row
	lost bool   // w has left the page

	list *ListView // the one that w is in, or nil
	row  int
}

func (a *App) top() *page { return a.pages[len(a.pages)-1] }

// Press is for a backend with a real keyboard, and gets keys that aren't
// characters. They go to the text field or other widget that has the focus,
// or move the focus. Without either, KeyEscape goes back a page.
func (a *App) Press(k Key) { a.press(k, inputKeys) }

// PressButton is Press for a device without a keyboard, such as for a rotary
// encoder: KeyShiftTab and KeyTab when it turns, KeyEnter when it is pushed.
// The keyboard on the screen then comes up for text fields, and these keys
// pick a letter. For plain buttons, use AddButton.
func (a *App) PressButton(k Key) { a.press(k, inputButtons) }

func (a *App) press(k Key, in input) {
	if a.focus != nil && (in == inputButtons && a.keyboard.button(k) || a.edit(k)) {
		return
	}
	a.endSlide()
	p, first := a.top(), a.input == inputTouch
	if k != KeyEscape && k != KeyBackspace {
		a.setInput(in)
	}
	w := a.focused(p)
	if w != nil {
		// The first key after a touch shows where the focus is, instead of
		// using a widget that nothing pointed out.
		if !(first && k == KeyEnter) && w.Key(k) {
			return
		}
		if first && (k == KeyEnter || k == KeyUp || k == KeyDown || k == KeyLeft || k == KeyRight) {
			a.revealFocus = true
			return
		}
	}
	switch k {
	case KeyEscape:
		a.Pop()
	case KeyTab:
		a.tab(p, 1)
	case KeyShiftTab:
		a.tab(p, -1)
	case KeyUp, KeyDown, KeyLeft, KeyRight:
		a.move(p, k)
	}
}

// Focus makes w the widget that gets keys, such as the board of a game that
// has just been shown. w has to be on a page already: after Push, not before.
func (a *App) Focus(w Focusable) {
	if w.Base().app != a {
		panic("tinywidget: Focus on a widget that isn't on a page yet")
	}
	a.focusOn(w)
}

// HasFocus reports whether the keyboard or the buttons are at this widget. It
// is false while the user touches the screen instead.
func (n *Node) HasFocus() bool {
	if n.app == nil || n.app.input == inputTouch {
		return false
	}
	for _, p := range n.app.shown {
		if p.at.w != nil && p.at.w.Base() == n {
			return true
		}
	}
	return false
}

// tapKey is Focusable.Key for a widget that only knows taps.
func tapKey(k Key, tap func()) bool {
	if k != KeyEnter || tap == nil {
		return false
	}
	tap()
	return true
}

func (n *Node) whole() paint.Rect { return paint.XYWH(0, 0, n.size.W, n.size.H) }

func (a *App) paintFocus(w Widget) {
	n := w.Base()
	if f, ok := w.(Focusable); !ok || !f.CanFocus() {
		return
	}
	r, radius := n.whole(), n.theme.Grid
	if s, ok := w.(FocusShaper); ok {
		r, radius = s.FocusShape()
	}
	if !r.Empty() {
		focusRing(&a.canvas, r, radius, n.theme)
	}
}

// focusRing draws a line and a gap inside it, so that it stands out on a
// button of the same colour too.
func focusRing(c *paint.Canvas, r paint.Rect, radius int, t *Theme) {
	line := t.Outline
	radius = min(radius, r.W()/2, r.H()/2)
	c.RRectOutline(r, radius, line, t.Colors.Primary)
	r = paint.Rect{X0: r.X0 + line, Y0: r.Y0 + line, X1: r.X1 - line, Y1: r.Y1 - line}
	c.RRectOutline(r, radius-line, max(line-1, 1), t.Colors.Surface)
}

// setInput notes what the user uses. The mark for the focus comes and goes
// with it.
func (a *App) setInput(in input) {
	if a.input == in {
		return
	}
	a.input = in
	for _, p := range a.pages {
		p.markFocus()
	}
	if a.slide.out { // that page is not among them any more
		a.slide.page.markFocus()
	}
	if a.keyboard.app != nil {
		a.keyboard.stale = true
	}
}

// markFocus repaints the widget that has the focus on p.
func (p *page) markFocus() {
	if p.at.w != nil {
		p.at.w.Base().MarkPaint()
	}
}

// focused returns the widget on p that has the focus, or nil if there is none
// that can be used.
func (a *App) focused(p *page) Focusable {
	f, ok := p.at.w.(Focusable)
	if !ok || !f.CanFocus() || p.at.list != nil && p.at.list.Item(p.at.row) == nil {
		return nil
	}
	return f
}

// focusOn moves the focus to w. With a real keyboard, one can type in a field
// at once. With buttons, only after KeyEnter, or there would be no way past it.
func (a *App) focusOn(w Widget) {
	t, isField := w.(*TextField)
	if a.focus != nil && a.focus != t {
		a.Unfocus()
	}
	a.setPlace(w)
	a.revealFocus = true
	if isField && a.input == inputKeys {
		a.setFocus(t)
	}
}

// setPlace makes w the place where the focus is on its page.
func (a *App) setPlace(w Widget) {
	n := w.Base()
	v := a.viewOf(w)
	p := n.layer.page
	if v != nil {
		p = v.node.layer.page
	}
	if old := p.at.w; old != nil {
		old.Base().MarkPaint()
	}
	at := place{w: w}
	if v != nil {
		at.list, _ = v.src.(*ListView)
	}
	if at.list != nil {
		at.row = n.abs.Y0 / v.tile
		a.some = gather(a.some[:0], at.list.rows[at.row%len(at.list.rows)])
		at.nth = max(slices.Index(a.some, w), 0)
	} else {
		a.order = gather(a.order[:0], p.root)
		at.nth = max(slices.Index(a.order, w), 0)
	}
	p.at = at
	n.MarkPaint()
}

// viewOf returns the vertical scroll view that w is in, or nil.
func (a *App) viewOf(w Widget) *viewport {
	for _, v := range a.views.all {
		if v != nil && w.Base().layer == &v.layer {
			return v
		}
	}
	return nil
}

// loseFocus is called before the widget leaves the app.
func (n *Node) loseFocus() {
	if n.app == nil {
		return
	}
	for _, p := range n.app.pages {
		if p.at.w != nil && p.at.w.Base() == n {
			p.at.w, p.at.lost = nil, true
		}
	}
}

// restoreFocus puts the focus on what has taken the place of a widget that is
// gone, such as the Stop button that replaced Start.
func (a *App) restoreFocus() {
	p := a.top()
	if !p.at.lost || p.at.list != nil || a.input == inputTouch {
		return
	}
	p.at.lost = false
	a.order = gather(a.order[:0], p.root)
	if n := len(a.order); n > 0 {
		w := a.order[min(p.at.nth, n-1)]
		if _, ok := w.(*ListView); !ok {
			p.at.w = w
			w.Base().MarkPaint()
		}
	}
}

// gather adds the widgets in w that can have the focus to to, in the order in
// which Tab goes through them. A ListView stands for its rows.
func gather(to []Widget, w Widget) []Widget {
	if w == nil { // a scroll view without a child
		return to
	}
	switch s := w.(type) {
	case *ListView:
		return append(to, s)
	case *SingleChildScrollView:
		if !s.sideways() {
			return gather(to, s.Child)
		}
	case Focusable:
		if s.CanFocus() {
			to = append(to, w)
		}
	}
	for i := range w.ChildCount() {
		to = gather(to, w.ChildAt(i))
	}
	return to
}

// tab goes to the next widget, or to the one before if dir is -1.
func (a *App) tab(p *page, dir int) {
	at := &p.at
	w := a.focused(p)
	var from Widget = at.w
	if l := at.list; l != nil {
		from = l
		if w == nil { // its row has scrolled away
			if found := l.seek(min(at.row, l.ItemCount-1), 1); found != nil {
				a.focusOn(found[min(at.nth, len(found)-1)])
				return
			}
		} else {
			a.some = gather(a.some[:0], l.Item(at.row))
			if i := slices.Index(a.some, at.w) + dir; i >= 0 && i < len(a.some) {
				a.focusOn(a.some[i])
				return
			}
			if found := l.seek(at.row+dir, dir); found != nil {
				a.focusOn(end(found, dir))
				return
			}
		}
	}

	a.order = gather(a.order[:0], p.root)
	i := slices.Index(a.order, from)
	if i < 0 {
		i = at.nth
		if dir > 0 {
			i--
		}
		i = min(i, len(a.order)-1)
	}
	for range a.order {
		i = (i + dir + len(a.order)) % len(a.order)
		l, ok := a.order[i].(*ListView)
		if !ok {
			a.focusOn(a.order[i])
			return
		}
		row := l.edge(dir)
		if l == at.list { // all the way round
			row = 0
			if dir < 0 {
				row = l.ItemCount - 1
			}
		}
		if found := l.seek(row, dir); found != nil {
			a.focusOn(end(found, dir))
			return
		}
	}
}

// end returns the first one when going forward, and the last one otherwise.
func end(ws []Widget, dir int) Widget {
	if dir > 0 {
		return ws[0]
	}
	return ws[len(ws)-1]
}

// edge returns the first row that can be seen whole, or the last if dir is -1.
func (l *ListView) edge(dir int) int {
	if l.view.tile == 0 {
		return 0
	}
	top := max(int(l.view.pos.Goal()), 0)
	if dir > 0 {
		return (top + l.view.tile - 1) / l.view.tile
	}
	return max(min((top+l.size.H)/l.view.tile, l.ItemCount)-1, 0)
}

// seek looks for a row with something that can have the focus, starting with
// the given one, and returns what is in it. It makes the rows it needs. After
// about a screenful without any it gives up, because a list can be very long.
func (l *ListView) seek(row, dir int) []Widget {
	if l.view.ring.Pix == nil || l.size.H == 0 {
		return nil
	}
	for range len(l.rows) - 1 {
		if row < 0 || row >= l.ItemCount {
			return nil
		}
		changed := l.view.damage // ensure starts afresh with it
		l.view.ensure(row)
		l.view.damage = changed
		a := l.app
		if a.some = gather(a.some[:0], l.Item(row)); len(a.some) > 0 {
			return a.some
		}
		row += dir
	}
	return nil
}

// bindFocus is called when a slot got the widgets of row i.
func (l *ListView) bindFocus(i, slot int) {
	at := &l.layer.page.at
	if at.list != l || at.row%len(l.rows) != slot {
		return
	}
	at.w = nil
	if at.row != i {
		return
	}
	a := l.app
	if a.some = gather(a.some[:0], l.rows[slot]); len(a.some) > 0 {
		at.w = a.some[min(at.nth, len(a.some)-1)]
	}
}

// move goes to the closest widget in the direction of an arrow key. Where
// there is none close by, it scrolls, so that one can read everything.
func (a *App) move(p *page, k Key) {
	w := a.focused(p)
	if w == nil {
		a.tab(p, 1)
		if a.focused(p) == nil {
			a.scrollPage(p, k)
		}
		return
	}
	dir := 0
	switch k {
	case KeyUp:
		dir = -1
	case KeyDown:
		dir = 1
	}
	at, n := &p.at, w.Base()
	v := a.viewOf(w)
	if l := at.list; l != nil {
		a.some = gather(a.some[:0], l.Item(at.row))
		if to := closest(a.some, n.abs, k, (*Node).Bounds); to != nil {
			a.focusOn(to)
			return
		}
		if dir != 0 {
			if found := l.seek(at.row+dir, dir); found != nil {
				to := closest(found, n.abs, k, (*Node).Bounds)
				if to == nil {
					to = end(found, dir)
				}
				a.focusOn(to)
				return
			}
		}
	} else if v != nil {
		a.some = gather(a.some[:0], v.src.(*SingleChildScrollView).Child)
		if to := closest(a.some, n.abs, k, (*Node).Bounds); to != nil {
			a.approach(to, dir)
			return
		}
	}
	if v != nil && v.scrollBy(dir) {
		return
	}

	// Outside of that scroll view.
	a.order = gather(a.order[:0], p.root)
	a.some = a.some[:0]
	for _, o := range a.order {
		if l, ok := o.(*ListView); ok {
			if at.list == l || l.view.tile == 0 {
				continue
			}
			for row := l.edge(1); row <= l.edge(-1); row++ {
				if r := l.Item(row); r != nil {
					a.some = gather(a.some, r)
				}
			}
		} else if v == nil || o.Base().layer != &v.layer {
			a.some = append(a.some, o)
		}
	}
	if to := closest(a.some, a.OnScreen(w), k, a.onScreen); to != nil {
		a.approach(to, dir)
		return
	}
	if v == nil {
		a.scrollPage(p, k)
	}
}

// approach moves the focus to w, or only scrolls towards it if it is far away.
func (a *App) approach(w Widget, dir int) {
	if v := a.viewOf(w); v != nil && dir != 0 {
		b := w.Base().abs
		if d := v.hidden(b.Y0, b.Y1) * dir; d > int(v.pos.View)/2 && v.scrollBy(dir) {
			return
		}
	}
	a.focusOn(w)
}

// scrollPage scrolls the first view on p that can go in the direction of k.
func (a *App) scrollPage(p *page, k Key) {
	dir := 0
	switch k {
	case KeyUp:
		dir = -1
	case KeyDown:
		dir = 1
	}
	for _, v := range a.views.all {
		if v != nil && v.node.layer.page == p && v.scrollBy(dir) {
			return
		}
	}
}

// scrollBy scrolls half a view. It returns false if it is at the end already.
func (v *viewport) scrollBy(dir int) bool {
	at := v.pos.Goal()
	to := min(max(at+float32(dir)*v.pos.View/2, 0), max(v.pos.Content-v.pos.View, 0))
	if (to-at)*float32(dir) < 1 {
		return false
	}
	v.pos.ScrollTo(to)
	return true
}

// closest returns the widget to go to from r with an arrow key, or nil.
func closest(ws []Widget, r paint.Rect, k Key, where func(*Node) paint.Rect) (best Widget) {
	least := Inf
	for _, w := range ws {
		if d, ok := distance(r, where(w.Base()), k); ok && d < least {
			best, least = w, d
		}
	}
	return best
}

// distance is how far it feels from one widget to another in the direction of
// an arrow key, or false if it isn't there.
func distance(from, to paint.Rect, k Key) (int, bool) {
	// Turn it so that the key is always down.
	turn := func(r paint.Rect) paint.Rect {
		switch k {
		case KeyUp:
			return paint.Rect{X0: r.X0, X1: r.X1, Y0: -r.Y1, Y1: -r.Y0}
		case KeyRight:
			return paint.Rect{X0: r.Y0, X1: r.Y1, Y0: r.X0, Y1: r.X1}
		case KeyLeft:
			return paint.Rect{X0: r.Y0, X1: r.Y1, Y0: -r.X1, Y1: -r.X0}
		}
		return r
	}
	inside := from.Covers(to) || to.Covers(from) // such as a Switch in a ListTile
	from, to = turn(from), turn(to)
	middle := (from.Y0 + from.Y1) / 2
	if (to.Y0+to.Y1)/2 <= middle || to.Y0 < middle && !inside {
		return 0, false
	}
	ahead := max(to.Y0-from.Y1, 0)
	aside := max(to.X0-from.X1, from.X0-to.X1, 0)
	off := (to.X0 + to.X1 - from.X0 - from.X1) / 2
	if (k == KeyLeft || k == KeyRight) && (to.X0 >= from.X1 || to.X1 <= from.X0) {
		aside += 10000 // sideways, the same row comes first
	}
	return ahead + 2*aside + max(off, -off)/4, true
}
