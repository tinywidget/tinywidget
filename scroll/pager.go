package scroll

import "math"

const (
	pageSpring = 14.0 // how fast a page settles, per second
	flick      = 0.6  // pages/s; a finger faster than this turns the page
	endBand    = 0.35 // how much of the finger's way a page goes past an end
)

// Pager is a position among pages of the same size, such as pictures to swipe
// through. It follows the finger and then settles on a whole page. Positions
// are in pages: 1.5 is half way from page 1 to page 2.
type Pager struct {
	Count int
	Loop  bool // after the last page comes the first again

	pos, vel, goal float32
	held           bool
	from           float32 // where it was when the finger landed
	first, last    float32 // the finger's position then and now, in pages
	now            float32
	samples        [6]sample
	n              int
}

// Pos is the position. With Loop it goes on past Count and below 0.
func (p *Pager) Pos() float32 { return p.pos }

// Page is the number of the nearest page, from 0 to Count-1.
func (p *Pager) Page() int { return p.Wrap(round(p.pos)) }

// Goal is the page it is going to.
func (p *Pager) Goal() int { return p.Wrap(round(p.goal)) }

// Wrap turns the number of a page in a loop into one from 0 to Count-1.
func (p *Pager) Wrap(page int) int {
	if p.Count <= 0 {
		return 0
	}
	return ((page % p.Count) + p.Count) % p.Count
}

func (p *Pager) Moving() bool { return p.held || p.pos != p.goal }

// Jump goes to a page at once.
func (p *Pager) Jump(page int) {
	p.pos = float32(page)
	p.goal, p.vel, p.held = p.pos, 0, false
}

// Turn goes to the page that is by further on, smoothly.
func (p *Pager) Turn(by int) {
	p.held = false
	p.goal = p.limit(float32(round(p.goal) + by))
}

// Show goes to a page smoothly, the short way round in a loop.
func (p *Pager) Show(page int) {
	by := page - p.Goal()
	if p.Loop {
		by = p.Wrap(by)
		if by > p.Count/2 {
			by -= p.Count
		}
	}
	p.Turn(by)
}

func (p *Pager) limit(pos float32) float32 {
	if p.Loop {
		return pos
	}
	return min(max(pos, 0), float32(max(p.Count-1, 0)))
}

// Press puts a finger down. at is its position divided by the size of a page.
func (p *Pager) Press(at float32) {
	p.held, p.vel = true, 0
	p.from, p.first, p.last = p.pos, at, at
	p.n = 0
	p.record(at)
}

func (p *Pager) Move(at float32) {
	if p.held {
		p.last = at
		p.record(at)
	}
}

// Release lifts the finger. A flick turns one page, however fast it is.
func (p *Pager) Release() {
	if !p.held {
		return
	}
	p.held = false
	a, b := p.samples[0], p.samples[p.n-1]
	if b.t > a.t {
		p.vel = min(max((a.y-b.y)/(b.t-a.t), -8), 8)
	}
	to := round(p.pos)
	switch start := round(p.from); {
	case p.vel > flick:
		to = min(int(math.Floor(float64(p.pos)))+1, start+1)
	case p.vel < -flick:
		to = max(int(math.Ceil(float64(p.pos)))-1, start-1)
	}
	p.goal = p.limit(float32(to))
}

func (p *Pager) record(at float32) {
	drop := 0
	for drop < p.n && (p.now-p.samples[drop].t > sampleWindow || p.n-drop == len(p.samples)) {
		drop++
	}
	copy(p.samples[:], p.samples[drop:p.n])
	p.n -= drop
	p.samples[p.n] = sample{p.now, at}
	p.n++
}

// Step advances time by dt seconds. It returns whether the position changed.
func (p *Pager) Step(dt float32) bool {
	was := p.pos
	p.now += dt
	if p.held {
		to := p.from + p.first - p.last
		edge := p.limit(to)
		p.pos = edge + (to-edge)*endBand
		return p.pos != was
	}
	if p.pos == p.goal {
		return false
	}
	// A spring that doesn't swing, exact for any dt.
	d := p.pos - p.goal
	k := p.vel + pageSpring*d
	e := float32(math.Exp(float64(-pageSpring * dt)))
	p.pos = p.goal + (d+k*dt)*e
	p.vel = (k - pageSpring*(d+k*dt)) * e
	if abs(p.pos-p.goal) < 0.0008 && abs(p.vel) < 0.02 {
		p.pos, p.vel = p.goal, 0
	}
	if p.Loop && p.pos == p.goal { // stay near 0, where numbers are exact
		p.Jump(p.Page())
		return true
	}
	return p.pos != was
}

func round(x float32) int { return int(math.Floor(float64(x) + 0.5)) }
