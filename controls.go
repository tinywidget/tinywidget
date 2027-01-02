package tinywidget

import (
	"time"

	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/icons"
)

// Checkbox shows whether something is chosen, and changes it with a tap.
type Checkbox struct {
	Node
	Value     *Value[bool] // made by the checkbox if nil
	OnChanged func(bool)   // after a tap
	press
	follower[bool]
}

func (b *Checkbox) Mount() {
	if b.Value == nil {
		b.Value = NewValue(false)
	}
	b.follow(b.Value, &b.Node, (*Node).MarkPaint)
}

func (b *Checkbox) Unmount() { b.follow(nil, &b.Node, nil) }

func (b *Checkbox) Layout(Constraints) Size {
	b.Mount() // the value may be another one
	n := b.Theme().ControlSize
	return Size{n, n}
}

func (b *Checkbox) Pointer(e PointerEvent) { b.handle(&b.Node, e, b.toggle) }

func (b *Checkbox) CanFocus() bool                { return true }
func (b *Checkbox) Key(k Key) bool                { return tapKey(k, b.toggle) }
func (b *Checkbox) FocusShape() (paint.Rect, int) { return b.whole(), b.size.H / 2 }

func (b *Checkbox) toggle() { flip(b.Value, b.OnChanged) }

func flip(v *Value[bool], changed func(bool)) {
	v.Set(!v.Get())
	if changed != nil {
		changed(v.Get())
	}
}

func (b *Checkbox) Paint(c *paint.Canvas) {
	th := b.Theme()
	col := &th.Colors
	if b.pressed {
		c.RRect(paint.XYWH(0, 0, b.size.W, b.size.H), b.size.H/2, col.SurfacePressed)
	}
	box := 7 * th.Grid
	r := paint.XYWH((b.size.W-box)/2, (b.size.H-box)/2, box, box)
	if b.Value.Get() {
		c.RRect(r, th.Grid, col.Primary)
		check := th.Icon(icons.Check)
		c.Icon(check, r.X0-(check.Size-box)/2, r.Y0-(check.Size-box)/2, col.OnPrimary)
		return
	}
	line := th.Outline
	c.Fill(paint.Rect{X0: r.X0, Y0: r.Y0, X1: r.X1, Y1: r.Y0 + line}, col.Outline)
	c.Fill(paint.Rect{X0: r.X0, Y0: r.Y1 - line, X1: r.X1, Y1: r.Y1}, col.Outline)
	c.Fill(paint.Rect{X0: r.X0, Y0: r.Y0 + line, X1: r.X0 + line, Y1: r.Y1 - line}, col.Outline)
	c.Fill(paint.Rect{X0: r.X1 - line, Y0: r.Y0 + line, X1: r.X1, Y1: r.Y1 - line}, col.Outline)
}

// Switch turns something on or off.
type Switch struct {
	Node
	Value     *Value[bool] // made by the switch if nil
	OnChanged func(bool)   // after a tap
	press
	follower[bool]
}

func (s *Switch) Mount() {
	if s.Value == nil {
		s.Value = NewValue(false)
	}
	s.follow(s.Value, &s.Node, (*Node).MarkPaint)
}

func (s *Switch) Unmount() { s.follow(nil, &s.Node, nil) }

func (s *Switch) Layout(Constraints) Size {
	s.Mount() // the value may be another one
	th := s.Theme()
	return Size{19 * th.Grid, th.ControlSize}
}

func (s *Switch) Pointer(e PointerEvent) { s.handle(&s.Node, e, s.toggle) }

func (s *Switch) CanFocus() bool { return true }
func (s *Switch) Key(k Key) bool { return tapKey(k, s.toggle) }
func (s *Switch) FocusShape() (paint.Rect, int) {
	h := min(s.Theme().SwitchHeight+4*s.Theme().Outline, s.size.H)
	return paint.XYWH(0, (s.size.H-h)/2, s.size.W, h), h / 2
}

func (s *Switch) toggle() { flip(s.Value, s.OnChanged) }

func (s *Switch) Paint(c *paint.Canvas) {
	th := s.Theme()
	col, line := &th.Colors, th.Outline
	w, h := 17*th.Grid, th.SwitchHeight
	r := paint.XYWH((s.size.W-w)/2, (s.size.H-h)/2, w, h)
	mid := (r.Y0 + r.Y1) / 2
	knob := func(x, radius int, k paint.Color) {
		c.RRect(paint.Rect{X0: x - radius, Y0: mid - radius, X1: x + radius, Y1: mid + radius}, radius, k)
	}
	if s.Value.Get() {
		c.RRect(r, h/2, col.Primary)
		knob(r.X1-h/2, th.KnobOn, col.OnPrimary)
		return
	}
	c.RRect(r, h/2, col.Outline)
	c.RRect(paint.Rect{X0: r.X0 + line, Y0: r.Y0 + line, X1: r.X1 - line, Y1: r.Y1 - line}, h/2, col.SurfaceContainerHighest)
	knob(r.X0+h/2, th.KnobOff, col.Outline)
}

// ticker is a widget that moves by itself. The app calls tick in every round
// while the widget's page can be seen.
type ticker interface {
	Widget
	tick(now time.Time)
}

func (a *App) addTicker(t ticker) { a.tickers.add(t) }

func (a *App) dropTicker(t ticker) { a.tickers.drop(t) }

// CircularProgressIndicator is a ring of dots that turns while something is
// going on.
type CircularProgressIndicator struct {
	Node
	Diameter int // the theme's ControlSize if 0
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
		n = p.Theme().ControlSize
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
	Value *Value[int] // percent; 0 if nil
	follower[int]
}

func (p *LinearProgressIndicator) Mount()   { p.follow(p.Value, &p.Node, (*Node).MarkPaint) }
func (p *LinearProgressIndicator) Unmount() { p.follow(nil, &p.Node, nil) }

func (p *LinearProgressIndicator) Layout(c Constraints) Size {
	p.Mount() // the value may be another one
	return Size{fill(c).W, 2 * p.Theme().Grid}
}

func (p *LinearProgressIndicator) Paint(c *paint.Canvas) {
	col, round := &p.Theme().Colors, p.Theme().Grid
	r := paint.XYWH(0, 0, p.size.W, p.size.H)
	c.RRect(r, round, col.SurfaceContainerHighest)
	if n := min(max(p.Value.Get(), 0), 100); n > 0 {
		r.X1 = max(p.size.W*n/100, 2*round)
		c.RRect(r, round, col.Primary)
	}
}

// Stack puts its children on top of each other, the last one in front. Each is
// in the top left corner, unless it is in an Align or a Center.
type Stack struct {
	Node
	Children []Widget
}

// SetChildren puts other children in the place of the present ones, as for a
// Column.
func (s *Stack) SetChildren(children []Widget) {
	swapChildren(&s.Node, s.Children, children)
	s.Children = children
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
	Visible *Value[bool] // it is visible if nil
	Child   Widget
	shown   bool         // the child is mounted
	follows *Value[bool] // what it listens to
}

func (v *Visibility) Mount() {
	v.shown = v.wanted()
	v.listen(v.Visible)
}

func (v *Visibility) wanted() bool { return v.Child != nil && (v.Visible == nil || v.Visible.Get()) }

func (v *Visibility) Unmount() { v.listen(nil) }

func (v *Visibility) listen(to *Value[bool]) {
	if v.follows != to {
		v.move(to)
	}
}

// move is apart from listen for the same reason as follower.move.
func (v *Visibility) move(to *Value[bool]) {
	if v.follows != nil {
		v.follows.unwatch(&v.Node)
	}
	v.follows = to
	if to != nil {
		to.watch(&v.Node, func() {
			if v.update() {
				v.markChildren()
			}
		})
	}
}

// update mounts or unmounts the child. It returns whether it had to.
func (v *Visibility) update() bool {
	if v.shown == v.wanted() {
		return false
	}
	v.shown = !v.shown
	if v.shown {
		mount(v.app, v.layer, &v.Node, v.Child)
	} else {
		v.MarkPaint() // what it covered
		unmount(v.Child)
	}
	return true
}

func (v *Visibility) ChildCount() int {
	if v.shown {
		return 1
	}
	return 0
}

func (v *Visibility) ChildAt(int) Widget { return v.Child }

func (v *Visibility) Layout(c Constraints) Size {
	v.listen(v.Visible) // may be another one
	v.update()
	if !v.shown {
		return Size{}
	}
	return layoutOnly(v.Child, c)
}
