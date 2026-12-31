package scroll

import "testing"

// swipe moves a finger by so many pages in 0.1 s, and waits.
func swipe(p *Pager, by float32) {
	p.Press(0.5)
	for i := 1; i <= 6; i++ {
		p.Step(1.0 / 60)
		p.Move(0.5 + by*float32(i)/6)
	}
	p.Step(1.0 / 60)
	p.Release()
	settle(p)
}

func settle(p *Pager) (frames int) {
	for p.Moving() && frames < 1000 {
		p.Step(1.0 / 60)
		frames++
	}
	return frames
}

func TestPagerSwipe(t *testing.T) {
	p := &Pager{Count: 4}
	for _, c := range []struct {
		by   float32
		want int
	}{{-0.3, 1}, {-0.9, 2}, {-0.02, 2}, {0.3, 1}, {0.3, 0}, {0.5, 0}} {
		if swipe(p, c.by); p.Page() != c.want || p.Pos() != float32(c.want) {
			t.Fatalf("after a swipe by %v it is at %v, want page %d", c.by, p.Pos(), c.want)
		}
	}
	p.Jump(3)
	if swipe(p, -0.5); p.Page() != 3 {
		t.Error("it went past the last page to", p.Pos())
	}
}

func TestPagerLoop(t *testing.T) {
	p := &Pager{Count: 8, Loop: true}
	if swipe(p, 0.4); p.Page() != 7 {
		t.Error("before the first page comes", p.Page())
	}
	if swipe(p, -0.4); p.Page() != 0 {
		t.Error("after the last page comes", p.Page())
	}
	p.Show(6) // two back is nearer than six on
	p.Step(0.05)
	if p.Pos() >= 0 {
		t.Error("it goes the long way round")
	}
	if n := settle(p); p.Page() != 6 || n > 60 {
		t.Errorf("page %d after %d frames", p.Page(), n)
	}
	if p.Pos() != 6 {
		t.Error("the position is", p.Pos())
	}
}

func TestPagerFrameRate(t *testing.T) {
	at := func(dt float32) float32 {
		p := &Pager{Count: 3}
		p.Turn(1)
		for passed := float32(0); passed < 0.0999; passed += dt {
			p.Step(dt)
		}
		return p.Pos()
	}
	if a, b := at(0.01), at(0.05); abs(a-b) > 0.001 {
		t.Errorf("after 0.1 s it is at %v or %v, depending on the frame rate", a, b)
	}
}

func TestSnap(t *testing.T) {
	s := &Scroller{Content: 1440, View: 480, Snap: 480}
	drag := func(by float32) {
		s.Press(200)
		for i := 1; i <= 6; i++ {
			s.Step(1.0 / 60)
			s.Move(200 + by*float32(i)/6)
		}
		s.Step(1.0 / 60)
		s.Release()
		for i := 0; s.Moving() && i < 1000; i++ {
			s.Step(1.0 / 60)
		}
	}
	for _, c := range []struct {
		by   float32
		want int
	}{{-100, 480}, {-450, 960}, {-200, 960}, {150, 480}, {-10, 480}} {
		if drag(c.by); s.Offset() != c.want {
			t.Fatalf("after a swipe by %v it is at %d, want %d", c.by, s.Offset(), c.want)
		}
	}
}
