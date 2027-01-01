package tinywidget

import (
	"time"

	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/scroll"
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
	told     bool             // the target got a PointerDown
	dragging *scroll.Scroller // what follows the finger, or nil
	sideways bool             // it follows it left and right
	caught   bool             // it was gliding, and the finger hasn't picked a direction
	typing   bool             // it landed on the keyboard
	mouse    bool             // it is the mouse
}

func (a *App) readPointer(now time.Time) {
	x, y, down, mouse, ok := a.readPoint()
	if !ok {
		return
	}
	f := &a.finger
	p := paint.Point{X: x, Y: y}
	if down && !f.down {
		a.setInput(inputTouch)
	}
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
			if t, ok := f.target.(Focusable); ok && t.CanFocus() {
				a.setPlace(f.target) // keys go on from here
			}
		}
		if f.view != nil && !f.view.canScroll() && f.view.onPull() == nil {
			f.view = nil
		}
		if f.strip != nil && !f.strip.view.canScroll() {
			f.strip = nil
		}
		switch {
		case f.strip != nil && f.strip.view.pos.Moving():
			f.drag(p, true) // this finger stops a gliding view
			f.caught = true
		case f.view != nil && (f.view.pos.Moving() || f.target == nil && f.strip == nil):
			f.drag(p, false) // the same, or there is nothing to tap
			f.caught = true
		case f.view == nil && f.strip == nil:
			f.tell(PointerDown, p)
		}

	case down:
		dx, dy := max(p.X-f.start.X, f.start.X-p.X), max(p.Y-f.start.Y, f.start.Y-p.Y)
		slop := a.theme.DragSlop
		// Of two scroll views, the direction of the finger picks one.
		across := f.strip != nil && dx > slop && dx > dy
		along := f.view != nil && dy > slop && (f.strip == nil || dy >= dx)
		switch {
		case f.dragging != nil && (!f.caught || !across && !along || across == f.sideways):
			f.dragging.Move(f.follows(p))
			f.caught = f.caught && !across && !along
		case across || along:
			if f.told {
				f.tell(PointerCancel, p)
			}
			if f.dragging != nil { // the one it caught
				f.dragging.Release()
				f.caught = false
			}
			f.drag(p, across)
		case f.told:
			f.tell(PointerMove, p)
		case now.Sub(f.since) >= pressDelay:
			f.tell(PointerDown, f.start)
		}

	case f.down:
		f.down = false
		if f.dragging != nil {
			f.dragging.Release()
			if by := int(f.dragging.Pulled()); by > 0 && !f.sideways {
				if pulled := f.view.onPull(); pulled != nil {
					pulled(by)
				}
			}
			break
		}
		if !f.told {
			f.tell(PointerDown, f.start)
		}
		f.tell(PointerUp, p)
	}
	f.mouse = mouse
	if !f.down {
		*f = finger{} // don't keep the widgets
	}
}

// drag hands the finger to the scroll view, or to the horizontal one.
func (f *finger) drag(p paint.Point, sideways bool) {
	f.sideways, f.target = sideways, nil
	if sideways {
		f.dragging = &f.strip.view.pos
	} else {
		f.dragging = &f.view.pos
	}
	f.dragging.Press(f.follows(p))
}

// follows is the coordinate that what is dragged goes by.
func (f *finger) follows(p paint.Point) float32 {
	if f.sideways {
		return float32(p.X)
	}
	return float32(p.Y)
}

// cancel lets go of what the finger is on. It does nothing more until it
// lifts, except on the keyboard.
func (f *finger) cancel() {
	if f.dragging != nil {
		f.dragging.Release()
	}
	if f.told {
		f.told = false
		f.tell(PointerCancel, f.start)
	}
	f.found, f.dragging, f.told = found{}, nil, false
}

func (f *finger) tell(kind PointerKind, p paint.Point) {
	if f.target == nil || f.target.Base().app == nil { // gone, or taken off the screen
		return
	}
	f.told = true
	at := f.target.Base().abs
	f.target.(PointerHandler).Pointer(PointerEvent{kind, p.X - f.shift.X - at.X0, p.Y - f.shift.Y - at.Y0})
}
