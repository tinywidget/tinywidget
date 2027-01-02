package tinywidget

import (
	"math"

	"github.com/tinywidget/tinywidget/paint"
)

// mouse is an arrow on the screen, which does what a finger would do there.
type mouse struct {
	on     bool // the arrow is on the screen
	placed bool // it has been there before
	at     paint.Point
	down   bool
	// queued has what happened since the last round. The app looks once in a
	// round, so a quick click would be lost without it.
	queued []mouseState
	seen   mouseState // what the app knows

	w, h int
	edge int     // pixels of the picture left of the point and above it
	mask []uint8 // two values for a pixel: how much of it is edge, and arrow
}

type mouseState struct {
	at   paint.Point
	down bool
}

// MoveMouse is for a driver of a mouse. It moves the arrow by so many pixels.
// The arrow comes up with the first movement and goes away when the
// touchscreen is touched.
func (a *App) MoveMouse(dx, dy int) {
	m, b := &a.mouse, a.screen.bounds
	if !m.placed {
		m.at = paint.Point{X: b.X1 / 2, Y: b.Y1 / 2}
	}
	a.showMouse()
	m.at.X = min(max(m.at.X+dx, 0), b.X1-1)
	m.at.Y = min(max(m.at.Y+dy, 0), b.Y1-1)
	m.changed()
}

// MouseButton says that the mouse's main button is down, or up again.
func (a *App) MouseButton(down bool) {
	if a.mouse.down == down {
		return
	}
	if !a.mouse.on { // the first click only shows where it is
		if down {
			a.MoveMouse(0, 0)
		}
		return
	}
	a.mouse.down = down
	a.mouse.changed()
}

// HideMouse takes the arrow off the screen, such as when the mouse is
// unplugged. It comes back where it was with the next movement.
func (a *App) HideMouse() {
	m := &a.mouse
	if !m.on {
		return
	}
	a.screen.mark(m.rect(m.seen.at))
	if m.down {
		m.down = false
		m.changed() // or its button stays down for ever
	}
	m.on = false
}

// ScrollMouse is for the wheel. It scrolls what is under the arrow, or without
// an arrow the first thing that can, by dy pixels, down if dy is positive.
func (a *App) ScrollMouse(dy int) {
	if a.mouse.on {
		a.ScrollAt(a.mouse.at.X, a.mouse.at.Y, dy)
		return
	}
	for _, v := range a.views.all {
		if v != nil && v.node.layer.page == a.top() && v.wheel(dy) {
			return
		}
	}
}

// ScrollAt is ScrollMouse for a backend where the system draws the arrow, at
// x, y.
func (a *App) ScrollAt(x, y, dy int) {
	p := paint.Point{X: x, Y: y}
	if a.slide.page != nil || a.finger.down || a.keyboard.app != nil && y >= a.keyboard.top {
		return
	}
	var f found
	hit(a.top().root, p, &f)
	if f.strip != nil && (f.view == nil || !f.view.canScroll()) {
		if f.strip.view.canScroll() {
			f.strip.view.wheel(dy)
		}
	} else if f.view != nil {
		f.view.wheel(dy)
	}
}

// wheel returns false if v can't go any further that way.
func (v *viewport) wheel(dy int) bool {
	if !v.canScroll() {
		return false
	}
	at := v.pos.Goal() // so that quick turns of the wheel add up
	to := min(max(at+float32(dy), 0), max(v.pos.Content-v.pos.View, 0))
	if to == at {
		return false
	}
	v.pos.ScrollTo(to)
	return true
}

func (a *App) showMouse() {
	m := &a.mouse
	if m.on {
		return
	}
	if m.mask == nil {
		m.draw(a.theme.Grid)
	}
	m.on, m.placed = true, true
	m.seen.at = m.at
	a.screen.mark(m.rect(m.at))
}

// changed queues the state of the mouse. Of several movements only the last
// one counts, but a press or a release stays where it was.
func (m *mouse) changed() {
	s := mouseState{m.at, m.down}
	n := len(m.queued)
	if n > 0 && m.queued[n-1].down == s.down && m.before(n-1).down == s.down {
		m.queued[n-1] = s
		return
	}
	m.queued = append(m.queued, s)
}

func (m *mouse) before(i int) mouseState {
	if i == 0 {
		return m.seen
	}
	return m.queued[i-1]
}

// nextMouse moves the arrow to where the mouse is, and returns that.
func (a *App) nextMouse() mouseState {
	m := &a.mouse
	if len(m.queued) > 0 {
		was := m.seen
		m.seen = m.queued[0]
		m.queued = append(m.queued[:0], m.queued[1:]...)
		if m.on && m.seen.at != was.at {
			a.screen.mark(m.rect(was.at))
			a.screen.mark(m.rect(m.seen.at))
		}
	}
	return m.seen
}

// readPoint returns where the finger or the mouse is. Whichever is down first
// goes on until it is up. ok is false if nothing is known.
func (a *App) readPoint() (x, y int, down, mouse, ok bool) {
	f, m := &a.finger, &a.mouse
	if a.pointer != nil && !(f.down && (f.mouse || a.touch.seen.down)) {
		var err error
		if x, y, down, err = a.pointer.Read(); err != nil {
			a.Stats.PointerErrors++
			if f.down {
				return 0, 0, false, false, false
			}
			down = false
		} else if ok = true; down {
			a.HideMouse()
		}
		if f.down || down {
			return x, y, down, false, ok
		}
	}
	if s, ok := a.nextTouch(); ok {
		if s.down {
			a.HideMouse()
		}
		return s.at.X, s.at.Y, s.down, false, true
	}
	if m.on || len(m.queued) > 0 || f.mouse {
		s := a.nextMouse()
		return s.at.X, s.at.Y, s.down, true, true
	}
	return x, y, down, false, ok
}

// arrow is its outline, in a grid where it is 12 wide and 19 high. The point
// is at 0, 0.
var arrow = [...][2]float32{{0, 0}, {0, 16.5}, {3.8, 12.9}, {6.4, 19}, {9, 17.9}, {6.5, 12}, {11.7, 11.7}}

// draw makes the picture of the arrow, for a theme with that Grid.
func (m *mouse) draw(grid int) {
	size := float32(grid) * 0.36 // 1.5 times the usual arrow of a PC for 4
	edge := 1 + size*0.3
	m.w, m.h = int(12*size+2*edge)+1, int(19*size+2*edge)+1
	m.mask = make([]uint8, 2*m.w*m.h)
	const n = 4 // points across a pixel
	for y := range m.h {
		for x := range m.w {
			in, near := 0, 0
			for s := range n * n {
				px := (float32(x)+(float32(s%n)+0.5)/n)/size - edge/size
				py := (float32(y)+(float32(s/n)+0.5)/n)/size - edge/size
				inside, d := toArrow(px, py)
				if inside {
					in++
				}
				if inside || d*size <= edge {
					near++
				}
			}
			m.mask[2*(y*m.w+x)] = uint8(near * 32 / (n * n))
			m.mask[2*(y*m.w+x)+1] = uint8(in * 32 / (n * n))
		}
	}
	m.edge = int(edge)
}

// toArrow returns whether a point is in the arrow, and how far its outline is.
func toArrow(x, y float32) (inside bool, distance float32) {
	least := float32(math.MaxFloat32)
	for i, p := range arrow {
		q := arrow[(i+1)%len(arrow)]
		dx, dy := q[0]-p[0], q[1]-p[1]
		if (p[1] > y) != (q[1] > y) && x < p[0]+(y-p[1])/dy*dx {
			inside = !inside
		}
		t := min(max(((x-p[0])*dx+(y-p[1])*dy)/(dx*dx+dy*dy), 0), 1)
		ex, ey := p[0]+t*dx-x, p[1]+t*dy-y
		least = min(least, ex*ex+ey*ey)
	}
	return inside, float32(math.Sqrt(float64(least)))
}

func (m *mouse) rect(at paint.Point) paint.Rect {
	return paint.XYWH(at.X-m.edge, at.Y-m.edge, m.w, m.h)
}

// drawMouse draws the arrow on top of everything, in the part r of the screen.
func (a *App) drawMouse(r paint.Rect) {
	m := &a.mouse
	if !m.on {
		return
	}
	at := m.rect(m.seen.at)
	r = r.Intersect(at)
	if r.Empty() {
		return
	}
	c := &a.canvas
	c.Origin = a.shift
	c.Clip = r.Add(a.shift)
	c.Mask(at, m.mask, 2, 0, paint.Hex(0xFFFFFF))
	c.Mask(at, m.mask, 2, 1, paint.Hex(0x1D1B20))
}
