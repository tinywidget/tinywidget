package tinywidget

import (
	"unicode/utf8"

	"github.com/tinywidget/tinywidget/paint"
)

// Key is a key that isn't a character, for App.Press and App.AddButton.
type Key uint8

const (
	KeyBackspace Key = iota
	KeyEnter
	KeyLeft
	KeyRight
	KeyEscape // goes back a page if nothing else needs it
	KeyUp
	KeyDown
	KeyTab // to the next widget
	KeyShiftTab
)

// input is what the user touched last. A finger needs no mark on the widget
// that has the focus, and buttons can't type without the keyboard on the screen.
type input uint8

const (
	inputTouch   input = iota
	inputKeys          // a real keyboard
	inputButtons       // buttons on the device
)

// setFocus makes t the field that gets what is typed, or none if it is nil.
func (a *App) setFocus(t *TextField) {
	if a.focus == t {
		if t != nil && !a.keyboard.up && a.input != inputKeys {
			a.keyboard.show(true)
			a.revealFocus = true
		}
		return
	}
	if old := a.focus; old != nil {
		old.focused = false
		old.MarkPaint()
	}
	a.focus = t
	a.keyboard.show(t != nil && a.input != inputKeys)
	if t == nil {
		return
	}
	t.focused, t.blinkOn, t.since = true, true, a.last
	t.MarkPaint()
	a.setPlace(t)
	a.revealFocus = true
}

// Unfocus ends typing and puts the keyboard away.
func (a *App) Unfocus() { a.setFocus(nil) }

// Typing reports whether a text field gets what is typed.
func (a *App) Typing() bool { return a.focus != nil }

// Type is for a backend with a real keyboard: it types s into the field that
// has the focus. A space without one works like KeyEnter.
func (a *App) Type(s string) {
	if a.focus == nil && a.input != inputTouch {
		if t, ok := a.focused(a.top()).(*TextField); ok {
			a.setFocus(t)
		}
	}
	if a.focus != nil {
		a.focus.insert(s)
	} else if s == " " {
		a.Press(KeyEnter)
	}
}

// edit does what a key means to the field that has the focus. It returns
// false for keys that mean nothing there.
func (a *App) edit(k Key) bool {
	t := a.focus
	if t == nil {
		return false
	}
	c := t.Controller
	switch k {
	case KeyBackspace:
		if c.cursor > 0 {
			c.backspace()
		}
	case KeyLeft:
		c.set(c.text, c.cursor-lastRune(c.text[:c.cursor]))
	case KeyRight:
		c.set(c.text, c.cursor+firstRune(c.text[c.cursor:]))
	case KeyEscape:
		a.Unfocus()
	case KeyEnter:
		a.Unfocus()
		if t.OnSubmitted != nil {
			t.OnSubmitted(c.text)
		}
	default:
		return false
	}
	return true
}

func firstRune(s string) int { _, n := utf8.DecodeRuneInString(s); return n }
func lastRune(s string) int  { _, n := utf8.DecodeLastRuneInString(s); return n }

// setInset gives the bottom h pixels to the keyboard, or takes them back.
func (a *App) setInset(h int) {
	if a.inset != h {
		a.inset = h
		for _, p := range a.pages {
			insetChanged(p.root)
		}
	}
}

// insetUser is a widget whose layout depends on App.inset.
type insetUser interface{ insetChanged() }

func (s *Scaffold) insetChanged()   { s.markChildren() }
func (d *dialogHost) insetChanged() { d.markChildren() }

func insetChanged(w Widget) {
	if s, ok := w.(insetUser); ok {
		s.insetChanged()
	}
	for i := range w.ChildCount() {
		insetChanged(w.ChildAt(i))
	}
}

// showFocus scrolls the widget with the focus into view.
func (a *App) showFocus() {
	w := a.top().at.w
	if a.focus != nil {
		w = a.focus
	}
	if w == nil {
		// Its row may have made room for one on the screen in the meantime.
		if at := &a.top().at; at.list != nil {
			h := at.list.view.tile
			at.list.view.reveal(at.row*h, (at.row+1)*h)
		}
		return
	}
	n := w.Base()
	for p := n.parent; p != nil && len(n.layer.strips) > 0; p = p.parent {
		for _, s := range n.layer.strips {
			if p == &s.Node {
				s.reveal(n.abs)
			}
		}
	}
	if v := a.viewOf(w); v != nil {
		v.reveal(n.abs.Y0, n.abs.Y1)
	}
}

// reveal scrolls a horizontal view until r, in its layer, can be seen.
func (s *SingleChildScrollView) reveal(r paint.Rect) {
	margin := 4 * s.Theme().Grid
	from := s.view.offset - s.abs.X0
	x0, x1 := r.X0+from-margin, r.X1+from+margin
	at, w := int(s.view.pos.Goal()), s.abs.W()
	switch {
	case x0 < at:
		s.ScrollTo(x0)
	case x1 > at+w:
		s.ScrollTo(x1 - w)
	}
}
