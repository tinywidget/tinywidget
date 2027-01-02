package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// RepaintAll makes the next frame paint everything afresh.
func (a *App) RepaintAll() {
	for _, v := range a.views.all {
		v.mark(v.bounds)
		v.node.MarkPaint()
	}
	for _, p := range a.shown {
		p.mark(p.bounds)
		p.stale = true
	}
	if k := &a.keyboard; k.app != nil {
		k.paint(paint.Rect{X1: k.img.W, Y1: k.img.H})
	}
	a.screen.mark(a.screen.bounds)
}

// FindKey returns where a character is on the screen's keyboard, or whether
// it isn't on the present page.
func (a *App) FindKey(r rune) (x, y int, ok bool) {
	k := &a.keyboard
	for _, s := range k.keys {
		if s.r == r {
			return (s.at.X0 + s.at.X1) / 2, k.top + (s.at.Y0+s.at.Y1)/2, true
		}
	}
	return
}

const (
	ShiftKey, DeleteKey, PageKey, MoreKey, HideKey, EnterKey = keyShift, keyDelete, keyPage, keyMore, keyHide, keyEnter
	KeyboardHeight                                           = 4*72 + 2*4 // with Regular
)

// Listeners is how many are told when v changes.
func (v *Value[T]) Listeners() int { return len(v.listeners) }

// Shown is how many pages can be seen, and Spare how many layers are unused.
func (a *App) Shown() int { return len(a.shown) }
func (a *App) Spare() int { return len(a.spare) }

func (a *App) Sliding() bool { return a.slide.page != nil }

// Pressed reports whether a finger is holding a button down.
func (p *press) Pressed() bool { return p.pressed }

// Numbers are all sizes except the fonts and the scale.
func (s *Sizes) Numbers() [23]*int { return s.numbers() }

// After reports whether a letter typed after s should be a capital.
func (c TextCapitalization) After(s string) bool { return c.after(s) }

// Tickers is how many widgets move by themselves.
func (a *App) Tickers() int { return len(a.tickers.all) }

// Focused reports whether the keyboard types into the field.
func (t *TextField) Focused() bool { return t.app != nil && t.app.focus == t }

// Picked is the character of the key that buttons are at.
func (a *App) Picked() rune { return a.keyboard.picked().r }

// KeyboardUp reports whether the keyboard is on the screen.
func (a *App) KeyboardUp() bool { return a.keyboard.up }
