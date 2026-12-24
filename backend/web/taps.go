// Package web shows a tinywidget app in a browser, on a canvas. Build a program
// that calls Run with GOOS=js GOARCH=wasm, or let cmd/pad do that.
package web

// taps is what the mouse or the finger did since the last frame. An app looks
// once in a frame, so a quick tap would be lost without a queue.
type taps struct {
	last   touch
	queued []touch
}

type touch struct {
	x, y int
	down bool
}

func (t *taps) add(n touch) {
	if len(t.queued) == 0 && n == t.last {
		return
	}
	// Of several movements only the last counts, but a press or a release
	// stays where it was.
	if i := len(t.queued) - 1; i >= 0 && t.queued[i].down == n.down && t.before(i).down == n.down {
		t.queued[i] = n
		return
	}
	t.queued = append(t.queued, n)
}

func (t *taps) before(i int) touch {
	if i == 0 {
		return t.last
	}
	return t.queued[i-1]
}

// next is for one frame.
func (t *taps) next() touch {
	if len(t.queued) > 0 {
		t.last = t.queued[0]
		t.queued = append(t.queued[:0], t.queued[1:]...)
	}
	return t.last
}
