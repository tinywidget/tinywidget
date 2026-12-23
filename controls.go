package tinywidget

import (
	"slices"
	"time"

	"tinywidget/paint"
	"tinywidget/paint/icons"
)

// Checkbox shows whether something is chosen, and changes it with a tap.
type Checkbox struct {
	Node
	Value     *Value[bool]
	OnChanged func(bool) // after a tap
	press
}

func (b *Checkbox) Mount()   { b.Value.watch(&b.Node, b.MarkPaint) }
func (b *Checkbox) Unmount() { b.Value.unwatch(&b.Node) }

func (b *Checkbox) Layout(Constraints) Size { return Size{64, 64} }

func (b *Checkbox) Pointer(e PointerEvent) { b.handle(&b.Node, e, b.toggle) }

func (b *Checkbox) toggle() { flip(b.Value, b.OnChanged) }

func flip(v *Value[bool], changed func(bool)) {
	v.Set(!v.Get())
	if changed != nil {
		changed(v.Get())
	}
}

func (b *Checkbox) Paint(c *paint.Canvas) {
	col := &b.Theme().Colors
	if b.pressed {
		c.RRect(paint.XYWH(0, 0, b.size.W, b.size.H), b.size.H/2, col.SurfacePressed)
	}
	const box = 28
	r := paint.XYWH((b.size.W-box)/2, (b.size.H-box)/2, box, box)
	if b.Value.Get() {
		c.RRect(r, 4, col.Primary)
		c.Icon(icons.Check, r.X0-2, r.Y0-2, col.OnPrimary)
		return
	}
	const line = 3
	c.Fill(paint.Rect{X0: r.X0, Y0: r.Y0, X1: r.X1, Y1: r.Y0 + line}, col.Outline)
	c.Fill(paint.Rect{X0: r.X0, Y0: r.Y1 - line, X1: r.X1, Y1: r.Y1}, col.Outline)
	c.Fill(paint.Rect{X0: r.X0, Y0: r.Y0 + line, X1: r.X0 + line, Y1: r.Y1 - line}, col.Outline)
	c.Fill(paint.Rect{X0: r.X1 - line, Y0: r.Y0 + line, X1: r.X1, Y1: r.Y1 - line}, col.Outline)
}

// Switch turns something on or off.
type Switch struct {
	Node
	Value     *Value[bool]
	OnChanged func(bool) // after a tap
	press
}

func (s *Switch) Mount()   { s.Value.watch(&s.Node, s.MarkPaint) }
func (s *Switch) Unmount() { s.Value.unwatch(&s.Node) }

func (s *Switch) Layout(Constraints) Size { return Size{76, 64} }

func (s *Switch) Pointer(e PointerEvent) { s.handle(&s.Node, e, s.toggle) }

func (s *Switch) toggle() { flip(s.Value, s.OnChanged) }

func (s *Switch) Paint(c *paint.Canvas) {
	col := &s.Theme().Colors
	const w, h = 68, 42
	r := paint.XYWH((s.size.W-w)/2, (s.size.H-h)/2, w, h)
	mid := (r.Y0 + r.Y1) / 2
	knob := func(x, radius int, k paint.Color) {
		c.RRect(paint.Rect{X0: x - radius, Y0: mid - radius, X1: x + radius, Y1: mid + radius}, radius, k)
	}
	if s.Value.Get() {
		c.RRect(r, h/2, col.Primary)
		knob(r.X1-h/2, 16, col.OnPrimary)
		return
	}
	c.RRect(r, h/2, col.Outline)
	c.RRect(paint.Rect{X0: r.X0 + 3, Y0: r.Y0 + 3, X1: r.X1 - 3, Y1: r.Y1 - 3}, h/2, col.SurfaceContainerHighest)
	knob(r.X0+h/2, 11, col.Outline)
}

// ticker is a widget that moves by itself. The app calls tick in every round
// while the widget's page can be seen.
type ticker interface {
	Widget
	tick(now time.Time)
}

func (a *App) addTicker(t ticker) { a.tickers = append(a.tickers, t) }

func (a *App) dropTicker(t ticker) {
	if i := slices.Index(a.tickers, t); i >= 0 {
		a.tickers = slices.Delete(a.tickers, i, i+1)
	}
}

// CircularProgressIndicator is a ring of dots that turns while something is
// going on.
type CircularProgressIndicator struct {
	Node
	Diameter int // 64 if 0
	step     int
}

const (
	spinDots = 8
	spinTime = 90 * time.Millisecond // from dot to dot
)

func (p *CircularProgressIndicator) Mount()   { p.app.addTicker(p) }
func (p *CircularProgressIndicator) Unmount() { p.app.dropTicker(p) }

func (p *CircularProgressIndicator) Layout(Constraints) Size {
	n := p.Diameter
	if n == 0 {
		n = 64
	}
	return Size{n, n}
}

func (p *CircularProgressIndicator) tick(now time.Time) {
	if s := int(now.UnixMilli()/spinTime.Milliseconds()) % spinDots; s != p.step {
		p.step = s
		p.MarkPaint()
	}
}

func (p *CircularProgressIndicator) Paint(c *paint.Canvas) {
	// Eight points of a circle with a radius of 100.
	at := [spinDots][2]int{{0, -100}, {71, -71}, {100, 0}, {71, 71}, {0, 100}, {-71, 71}, {-100, 0}, {-71, -71}}
	col := &p.Theme().Colors
	dot := max(p.size.W/14, 2)
	radius := p.size.W/2 - dot - 1
	for i, d := range at {
		x, y := p.size.W/2+d[0]*radius/100, p.size.H/2+d[1]*radius/100
		age := (p.step - i + spinDots) % spinDots // dots fade behind the first
		k := col.Primary.Mix(col.SurfaceContainerHighest, age*4)
		c.RRect(paint.Rect{X0: x - dot, Y0: y - dot, X1: x + dot, Y1: y + dot}, dot, k)
	}
}

// LinearProgressIndicator is a bar that fills up.
type LinearProgressIndicator struct {
	Node
	Value *Value[int] // percent
}

func (p *LinearProgressIndicator) Mount()   { p.Value.watch(&p.Node, p.MarkPaint) }
func (p *LinearProgressIndicator) Unmount() { p.Value.unwatch(&p.Node) }

func (p *LinearProgressIndicator) Layout(c Constraints) Size { return Size{fill(c).W, 8} }

func (p *LinearProgressIndicator) Paint(c *paint.Canvas) {
	col := &p.Theme().Colors
	r := paint.XYWH(0, 0, p.size.W, p.size.H)
	c.RRect(r, 4, col.SurfaceContainerHighest)
	if n := min(max(p.Value.Get(), 0), 100); n > 0 {
		r.X1 = max(p.size.W*n/100, 8)
		c.RRect(r, 4, col.Primary)
	}
}

// Stack puts its children on top of each other, the last one in front. Each is
// in the top left corner, unless it is in an Align or a Center.
type Stack struct {
	Node
	Children []Widget
}

func (s *Stack) ChildCount() int      { return len(s.Children) }
func (s *Stack) ChildAt(i int) Widget { return s.Children[i] }

func (s *Stack) Layout(c Constraints) Size {
	var size Size
	for _, w := range s.Children {
		n := LayoutChild(w, c.Loose())
		size = Size{max(size.W, n.W), max(size.H, n.H)}
		PlaceChild(w, 0, 0)
	}
	return size
}

// Visibility shows its child, or nothing at all, not even a gap.
type Visibility struct {
	Node
	Visible *Value[bool]
	Child   Widget
	shown   bool // the child is mounted
}

func (v *Visibility) Mount() {
	v.shown = v.Visible.Get()
	v.Visible.watch(&v.Node, v.changed)
}

func (v *Visibility) Unmount() { v.Visible.unwatch(&v.Node) }

func (v *Visibility) changed() {
	if v.shown == v.Visible.Get() {
		return
	}
	v.shown = !v.shown
	if v.shown {
		mount(v.app, v.layer, &v.Node, v.Child)
	} else {
		v.MarkPaint() // what it covered
		unmount(v.Child)
	}
	v.markChildren()
}

func (v *Visibility) ChildCount() int {
	if v.shown {
		return 1
	}
	return 0
}

func (v *Visibility) ChildAt(int) Widget { return v.Child }

func (v *Visibility) Layout(c Constraints) Size {
	if !v.shown {
		return Size{}
	}
	return layoutOnly(v.Child, c)
}
