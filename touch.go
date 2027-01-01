package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// touch is a touchscreen that isn't the display's own Pointer, such as one on
// USB.
type touch struct {
	// queued has what happened since the last round, like that of the mouse.
	queued []mouseState
	last   mouseState // the newest
	seen   mouseState // what the app knows
}

// Touch is for a driver of a touchscreen that isn't the display's own. It says
// where the finger is, or that it is up. Call it when something changed. x and y
// go from 0 at the left and top to 65535, whatever size the screen has.
func (a *App) Touch(x, y int, down bool) {
	t, b := &a.touch, a.screen.bounds
	s := mouseState{paint.Point{X: min(max(x, 0), 65535) * b.X1 >> 16, Y: min(max(y, 0), 65535) * b.Y1 >> 16}, down}
	if s == t.last || !down && !t.last.down {
		return
	}
	// Of several movements only the last one counts, but not in place of where
	// the finger came down.
	n := len(t.queued)
	before := t.seen
	if n > 1 {
		before = t.queued[n-2]
	}
	if n > 0 && down && t.last.down && before.down {
		t.queued[n-1] = s
	} else {
		t.queued = append(t.queued, s)
	}
	t.last = s
}

// nextTouch returns where that finger is. ok is false if there is none, and it
// didn't just go up. While the mouse is down, it has to wait.
func (a *App) nextTouch() (s mouseState, ok bool) {
	t := &a.touch
	if a.finger.down && a.finger.mouse {
		return s, false
	}
	if len(t.queued) > 0 {
		t.seen = t.queued[0]
		t.queued = append(t.queued[:0], t.queued[1:]...)
		return t.seen, true
	}
	return t.seen, t.seen.down
}
