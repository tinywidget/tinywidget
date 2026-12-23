package tinywidget

import (
	"time"

	"github.com/tinywidget/tinywidget/paint"
)

// pressDelay is how long a finger rests on something in a scroll view before
// that looks pressed. Without it, everything one drags the view by would flash.
const pressDelay = 60 * time.Millisecond

// finger follows one touch from landing to lifting. It belongs to the widget
// under it, until it moves so far that the scroll view around that takes over.
type finger struct {
	found
	down     bool
	start    paint.Point
	since    time.Time
	told     bool // the target got a PointerDown
	dragging bool // the view follows the finger
	typing   bool // it landed on the keyboard
}

func (a *App) readPointer(now time.Time) {
	if a.pointer == nil {
		return
	}
	x, y, down, err := a.pointer.Read()
	if err != nil {
		a.Stats.PointerErrors++
		return
	}
	f := &a.finger
	p := paint.Point{X: x, Y: y}
	switch {
	case f.typing:
		if down {
			a.keyboard.pointer(PointerMove, x, y, now)
		} else {
			f.down = false
			a.keyboard.pointer(PointerUp, f.start.X, f.start.Y, now)
		}
	case down && !f.down && a.keyboard.app != nil && y >= a.keyboard.top:
		*f = finger{down: true, start: p, typing: true}
		if a.keyboard.up && a.keyboard.slide == slideTime { // not while it slides
			a.keyboard.pointer(PointerDown, x, y, now)
		}
	case down && !f.down && a.snack.at.Contains(p):
		*f = finger{down: true, start: p} // not for what the message covers
	case down && !f.down:
		*f = finger{down: true, start: p, since: now}
		if a.slide.page == nil { // pages that move can't be tapped
			hit(a.pages[len(a.pages)-1].root, p, &f.found)
		}
		if f.view != nil {
			if !f.view.canScroll() {
				f.view = nil
			} else if f.target == nil || f.view.pos.Moving() {
				// Nothing to tap, or this finger stops a gliding list.
				f.drag(p)
			}
		}
		if f.view == nil {
			f.tell(PointerDown, p)
		}

	case down:
		moved := max(p.Y-f.start.Y, f.start.Y-p.Y)
		switch {
		case f.dragging:
			f.view.pos.Move(float32(y))
		case f.view != nil && moved > a.theme.DragSlop:
			if f.told {
				f.tell(PointerCancel, p)
			}
			f.drag(p)
		case f.told:
			f.tell(PointerMove, p)
		case now.Sub(f.since) >= pressDelay:
			f.tell(PointerDown, f.start)
		}

	case f.down:
		f.down = false
		if f.dragging {
			f.view.pos.Release()
			break
		}
		if !f.told {
			f.tell(PointerDown, f.start)
		}
		f.tell(PointerUp, p)
	}
	if !f.down {
		*f = finger{} // don't keep the widgets
	}
}

// drag hands the finger to the scroll view.
func (f *finger) drag(p paint.Point) {
	f.dragging, f.target = true, nil
	f.view.pos.Press(float32(p.Y))
}

// cancel lets go of what the finger is on. It does nothing more until it
// lifts, except on the keyboard.
func (f *finger) cancel() {
	if f.dragging {
		f.view.pos.Release()
	}
	if f.told {
		f.told = false
		f.tell(PointerCancel, f.start)
	}
	f.found, f.dragging, f.told = found{}, false, false
}

func (f *finger) tell(kind PointerKind, p paint.Point) {
	if f.target == nil || f.target.Base().app == nil { // gone, or taken off the screen
		return
	}
	f.told = true
	at := f.target.Base().abs
	f.target.(PointerHandler).Pointer(PointerEvent{kind, p.X - f.shift.X - at.X0, p.Y - f.shift.Y - at.Y0})
}
