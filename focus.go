package tinywidget

import "unicode/utf8"

// Key is a key that isn't a character, for App.Press.
type Key uint8

const (
	KeyBackspace Key = iota
	KeyEnter
	KeyLeft
	KeyRight
	KeyEscape
)

// setFocus makes t the field that gets what is typed, or none if it is nil.
func (a *App) setFocus(t *TextField) {
	if a.focus == t {
		return
	}
	if old := a.focus; old != nil {
		old.focused = false
		old.MarkPaint()
	}
	a.focus = t
	a.keyboard.show(t != nil)
	if t == nil {
		return
	}
	t.focused, t.blinkOn, t.since = true, true, a.last
	t.MarkPaint()
	a.revealFocus = true
}

// Unfocus puts the keyboard away.
func (a *App) Unfocus() { a.setFocus(nil) }

// Type types s into the field that has the focus, if any. The keyboard on the
// screen uses this, and a backend with a real keyboard can too.
func (a *App) Type(s string) {
	if a.focus != nil {
		a.focus.insert(s)
	}
}

// Press is Type for keys that aren't characters. Without a focus, KeyEscape
// goes back a page.
func (a *App) Press(k Key) {
	t := a.focus
	if t == nil {
		if k == KeyEscape {
			a.Pop()
		}
		return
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
	}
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

// showFocus scrolls the field with the focus into view.
func (a *App) showFocus() {
	t := a.focus
	if t == nil {
		return
	}
	for _, v := range a.views {
		if t.layer == &v.layer {
			v.reveal(t.abs.Y0, t.abs.Y1)
		}
	}
}
