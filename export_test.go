package tinywidget

import "tinywidget/paint"

// RepaintAll makes the next frame paint everything afresh.
func (a *App) RepaintAll() {
	for _, v := range a.views {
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
	KeyboardHeight                                           = keysHeight
)

// Listeners is how many are told when v changes.
func (v *Value[T]) Listeners() int { return len(v.listeners) }

// OnScreen is where a widget in a scroll view is on the screen.
func (a *App) OnScreen(w Widget) paint.Rect {
	n := w.Base()
	for _, v := range a.views {
		if n.layer == &v.layer {
			return n.abs.Add(paint.Point{X: v.node.abs.X0, Y: v.node.abs.Y0 - v.offset})
		}
	}
	return n.abs
}

// Shown is how many pages can be seen, and Spare how many layers are unused.
func (a *App) Shown() int { return len(a.shown) }
func (a *App) Spare() int { return len(a.spare) }

func (a *App) Sliding() bool { return a.slide.page != nil }
