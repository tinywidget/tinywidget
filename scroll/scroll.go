// Package scroll turns finger movement into a list position: it follows the
// finger, keeps gliding after a flick, and springs back at the ends. It knows
// nothing about screens, so it runs and tests the same on a PC.
package scroll

import "math"

// How it feels. Rates are per second: a value moving with rate r covers 63%
// of the remaining way in 1/r seconds.
const (
	friction     = 2.0    // how fast a glide slows down
	edgeFriction = 14.0   // the same, once past an end
	springRate   = 12.0   // how fast it returns from past an end
	seekRate     = 14.0   // how fast ScrollTo gets there
	followRate   = 90.0   // smooths the finger's steps; about one frame of lag
	stretch      = 0.55   // resistance when pulling past an end
	minSpeed     = 15.0   // px/s; slower than this counts as stopped
	maxSpeed     = 6000.0 // px/s
	pullAhead    = 0.05   // seconds that a flick counts on in Pulled
	sampleWindow = 0.08   // seconds of finger movement that set the flick speed
)

type sample struct{ t, y float32 }

// Scroller holds the position of a list Content pixels tall seen through a
// window View pixels tall.
type Scroller struct {
	Content, View float32
	// Snap, if set, makes it stop at multiples of itself only, one further for
	// each flick.
	Snap float32

	pos  float32 // top of the window; <0 or >max while past an end
	vel  float32 // px/s, positive scrolls down the list
	held bool

	goal    float32 // where ScrollTo is going
	seeking bool

	pulled  float32 // see Pulled
	nudged  bool    // Moving is true until the next Step
	grabPos float32 // unstretched position when the finger landed
	grabY   float32
	lastY   float32

	now     float32
	samples [8]sample // recent finger positions, oldest first
	n       int
}

// Offset is the list row of pixels at the top of the window.
func (s *Scroller) Offset() int { return int(math.Floor(float64(s.pos) + 0.5)) }

// Moving reports whether the picture still changes without a finger.
func (s *Scroller) Moving() bool {
	return s.nudged || s.held || s.seeking || s.vel != 0 || s.pos != s.clamp(s.pos)
}

func (s *Scroller) max() float32            { return max(s.Content-s.View, 0) }
func (s *Scroller) clamp(p float32) float32 { return min(max(p, 0), s.max()) }

// Press puts a finger down at y. It also catches a gliding list.
func (s *Scroller) Press(y float32) {
	s.held, s.vel, s.seeking, s.pulled = true, 0, false, 0
	s.grabY, s.lastY = y, y
	s.grabPos = s.unband(s.pos)
	s.n = 0
	s.record(y)
}

// Move reports the finger's latest position.
func (s *Scroller) Move(y float32) {
	if s.held {
		s.lastY = y
		s.record(y)
	}
}

// Release lifts the finger, letting the list glide on.
func (s *Scroller) Release() {
	if !s.held {
		return
	}
	s.held = false
	// Speed over the last few samples: one step alone is too noisy.
	first := s.samples[0]
	last := s.samples[s.n-1]
	if dt := last.t - first.t; dt > 0 {
		s.vel = min(max((first.y-last.y)/dt, -maxSpeed), maxSpeed)
	}
	if over := s.lastY - s.grabY - s.grabPos; over > 0 {
		if s.grabPos <= 0 { // or a flick back to the start would count as one past it
			over += -s.vel * pullAhead
		}
		s.pulled = max(over, 0)
	}
	if s.Snap > 0 {
		s.snap()
	}
}

// Pulled is how far the last finger was past the start when it let go, in
// pixels that it moved. That is more than the list moved, which resists. A
// quick one that began at the start counts for a bit more.
func (s *Scroller) Pulled() float32 { return s.pulled }

// snap goes on to the page that the finger meant.
func (s *Scroller) snap() {
	at := float64(s.pos / s.Snap)
	// Whole numbers: TinyGo 0.45 can't compile min and max of float64 for 32-bit ARM.
	start := int(math.Floor(float64(s.grabPos/s.Snap) + 0.5))
	page := int(math.Floor(at + 0.5))
	switch {
	case s.vel > flick*s.Snap:
		page = min(int(math.Floor(at))+1, start+1)
	case s.vel < -flick*s.Snap:
		page = max(int(math.Ceil(at))-1, start-1)
	}
	s.ScrollTo(float32(page) * s.Snap)
}

// Jump goes to pos at once.
func (s *Scroller) Jump(pos float32) { s.pos, s.vel, s.seeking, s.held = pos, 0, false, false }

func (s *Scroller) record(y float32) {
	// Forget samples that are too old, and make room for the new one.
	drop := 0
	for drop < s.n && (s.now-s.samples[drop].t > sampleWindow || s.n-drop == len(s.samples)) {
		drop++
	}
	copy(s.samples[:], s.samples[drop:s.n])
	s.n -= drop
	s.samples[s.n] = sample{s.now, y}
	s.n++
}

// ScrollTo moves smoothly until pos is at the top of the window, or as close
// to that as the ends allow. A finger stops it.
func (s *Scroller) ScrollTo(pos float32) {
	if !s.held {
		s.goal, s.seeking, s.vel = pos, true, 0
	}
}

// Goal is where the list will be once ScrollTo has done its work.
func (s *Scroller) Goal() float32 {
	if s.seeking {
		return s.clamp(s.goal)
	}
	return s.pos
}

// ScrollNear is ScrollTo, but jumps first if there are more than most pixels
// to go.
func (s *Scroller) ScrollNear(pos, most float32) {
	if s.held {
		return
	}
	s.ScrollTo(pos)
	goal := s.Goal()
	s.pos = min(max(s.pos, goal-most), goal+most)
}

// Step advances time by dt seconds.
func (s *Scroller) Step(dt float32) {
	s.now += dt
	s.nudged = false
	if s.held {
		target := s.band(s.grabPos + s.grabY - s.lastY)
		s.pos += (target - s.pos) * approach(followRate, dt)
		return
	}
	if s.seeking {
		goal := s.clamp(s.goal)
		s.pos += (goal - s.pos) * approach(seekRate, dt)
		if abs(goal-s.pos) < 0.5 {
			s.pos, s.seeking = goal, false
		}
		return
	}
	s.pos += s.vel * dt
	edge := s.clamp(s.pos)
	if s.pos == edge {
		s.vel -= s.vel * approach(friction, dt)
	} else {
		s.vel -= s.vel * approach(edgeFriction, dt)
		s.pos += (edge - s.pos) * approach(springRate, dt)
		if abs(edge-s.pos) < 0.5 {
			s.pos, s.vel = edge, 0
		}
	}
	if abs(s.vel) < minSpeed {
		s.vel = 0
	}
}

// band makes the list resist being pulled past an end: the further, the less
// it moves.
func (s *Scroller) band(p float32) float32 {
	edge := s.clamp(p)
	over := abs(p-edge) * stretch
	return edge + sign(p-edge)*s.View*over/(s.View+over)
}

// unband is the inverse of band.
func (s *Scroller) unband(p float32) float32 {
	edge := s.clamp(p)
	over := min(abs(p-edge), s.View*0.9)
	return edge + sign(p-edge)*s.View*over/(s.View-over)/stretch
}

// approach is the fraction of the way covered in dt at the given rate. Using
// an exponential makes the feel independent of the frame rate.
func approach(rate, dt float32) float32 {
	return 1 - float32(math.Exp(float64(-rate*dt)))
}

func abs(x float32) float32 { return max(x, -x) }

func sign(x float32) float32 {
	if x < 0 {
		return -1
	}
	return 1
}

// Nudge makes Moving true until the next Step, so that whoever shows the
// position notices a Jump.
func (s *Scroller) Nudge() { s.nudged = true }
