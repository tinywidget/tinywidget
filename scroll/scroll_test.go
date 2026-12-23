package scroll

import "testing"

const dt = 1.0 / 60

func steps(s *Scroller, n int) {
	for range n {
		s.Step(dt)
	}
}

// drag moves a finger from y by dy per frame for n frames.
func drag(s *Scroller, y, dy float32, n int) {
	s.Press(y)
	for range n {
		s.Step(dt)
		y += dy
		s.Move(y)
	}
}

func near(t *testing.T, what string, got, want, tol float32) {
	t.Helper()
	if abs(got-want) > tol {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestFollowsFinger(t *testing.T) {
	s := &Scroller{Content: 5000, View: 720}
	drag(s, 600, -10, 30)
	steps(s, 10) // finger resting
	near(t, "position", s.pos, 300, 1)
}

func TestFlickGlidesAndStops(t *testing.T) {
	s := &Scroller{Content: 50000, View: 720}
	drag(s, 600, -20, 10)
	s.Release()
	near(t, "speed", s.vel, 20/dt, 5)
	at := s.pos
	steps(s, 600)
	if s.Moving() || s.pos < at+300 {
		t.Errorf("moving %v, glided %v px", s.Moving(), s.pos-at)
	}
}

func TestRestingFingerDoesNotFlick(t *testing.T) {
	s := &Scroller{Content: 50000, View: 720}
	drag(s, 600, -20, 10)
	for range 20 {
		s.Step(dt)
		s.Move(400)
	}
	s.Release()
	near(t, "speed", s.vel, 0, 0)
}

func TestSpringsBackAtBothEnds(t *testing.T) {
	s := &Scroller{Content: 5000, View: 720}
	drag(s, 100, 20, 20)
	if s.pos >= 0 || s.pos < -400 {
		t.Errorf("pulled 400 px past the top: at %v, want some resistance", s.pos)
	}
	s.Release()
	steps(s, 300)
	near(t, "top", s.pos, 0, 0)

	s.pos = s.max() - 50
	s.vel = maxSpeed
	steps(s, 300)
	near(t, "bottom", s.pos, 5000-720, 0)
	if s.Moving() {
		t.Error("still moving")
	}
}

func TestCatchDoesNotJump(t *testing.T) {
	s := &Scroller{Content: 5000, View: 720}
	s.pos = -100 // springing back when the finger lands
	s.Press(300)
	s.Step(dt)
	near(t, "position", s.pos, -100, 0.1)
}

func TestShortList(t *testing.T) {
	s := &Scroller{Content: 100, View: 720}
	drag(s, 600, -20, 10)
	s.Release()
	steps(s, 300)
	near(t, "position", s.pos, 0, 0)
}

func TestScrollTo(t *testing.T) {
	s := &Scroller{Content: 1000, View: 200}
	for _, c := range []struct{ to, want float32 }{{300, 300}, {-50, 0}, {5000, 800}} {
		s.ScrollTo(c.to)
		n := 0
		for ; s.Moving() && n < 200; n++ {
			s.Step(1.0 / 60)
		}
		if s.pos != c.want || n > 60 {
			t.Errorf("ScrollTo(%v) got to %v in %d steps", c.to, s.pos, n)
		}
	}
	s.ScrollTo(0)
	s.Step(1.0 / 60)
	s.Press(100)
	if s.seeking {
		t.Error("a finger doesn't stop ScrollTo")
	}
}
