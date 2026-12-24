package tinywidget

import (
	"time"

	"github.com/tinywidget/tinywidget/paint"
)

// ValueListenableBuilder makes its child again when a value has changed, for
// all that a widget can't follow by itself:
//
//	width := tw.NewValue(120)
//	...
//	&tw.ValueListenableBuilder[int]{
//		Value: width,
//		Builder: func(t *tw.Theme, w int, child tw.Widget) tw.Widget {
//			return &tw.SizedBox{Width: w, Child: child}
//		},
//		Child: &tw.FilledButton{Label: "Wider", OnPressed: func() { width.Set(width.Get() + 10) }},
//	}
//
// Builder runs before the next frame, once for any number of changes. It isn't
// called again after SetTheme alone.
//
// New widgets need memory. Where a value changes often, Builder can keep its
// widget, change the fields, and return the same one each time. It may not
// give it other children then.
type ValueListenableBuilder[T comparable] struct {
	Node
	Value   *Value[T]
	Builder func(t *Theme, value T, child Widget) Widget
	// Child is given to Builder, to put it in what that makes. It isn't made
	// again: a button stays pressed, and a field keeps the keyboard.
	Child Widget

	follower[T]
	built[T]
}

func (b *ValueListenableBuilder[T]) Mount() {
	b.follow(b.Value, &b.Node, (*Node).markChildren)
	b.start(&b.Node, b.Value.Get(), b.Builder, b.Child)
}

func (b *ValueListenableBuilder[T]) Unmount() { b.follow(nil, &b.Node, nil) }

func (b *ValueListenableBuilder[T]) ChildCount() int    { return one(b.child) }
func (b *ValueListenableBuilder[T]) ChildAt(int) Widget { return b.child }

func (b *ValueListenableBuilder[T]) Layout(c Constraints) Size {
	b.follow(b.Value, &b.Node, (*Node).markChildren) // may be another one
	b.update(&b.Node, b.Value.Get(), b.Builder, b.Child)
	return layoutOnly(b.child, c)
}

// built is what a Builder made of a value.
type built[T comparable] struct {
	child Widget
	of    T
}

type buildFunc[T comparable] = func(t *Theme, value T, child Widget) Widget

// start is for Mount, after which the app mounts the child.
func (b *built[T]) start(n *Node, v T, build buildFunc[T], keep Widget) {
	if b.child == nil || b.of != v {
		b.child, b.of = build(n.Theme(), v, keep), v
	}
}

// update is for Layout.
func (b *built[T]) update(n *Node, v T, build buildFunc[T], keep Widget) {
	if b.of == v {
		return
	}
	b.of = v
	w := build(n.Theme(), v, keep)
	if w == b.child {
		if w != nil {
			w.Base().needsLayout, w.Base().needsPaint = true, true
		}
		return
	}
	n.MarkPaint() // what the old one covered
	stays := keep != nil && keep.Base().app != nil
	if stays {
		keep.Base().kept = true
	}
	if b.child != nil {
		unmount(b.child)
	}
	b.child = w
	if w != nil {
		mount(n.app, n.layer, n, w)
	}
	if stays && keep.Base().kept { // Builder didn't use it this time
		keep.Base().kept = false
		unmount(keep)
	}
}

// AnimatedValueListenableBuilder is a ValueListenableBuilder that doesn't jump
// to a new value but goes there in small steps, and calls Builder for each. If
// the value changes on the way, it goes on from where it is.
//
// It knows the steps between two int, float32, paint.Color or EdgeInsets. For
// other types, set Lerp.
//
// Every step needs memory for what Builder makes, so give it a Child, or
// return the same widget each time; see ValueListenableBuilder.
type AnimatedValueListenableBuilder[T comparable] struct {
	Node
	Value    *Value[T]
	Duration time.Duration // 200 ms if 0
	Curve    Curve         // EaseInOut if nil
	// Lerp returns what is between a, for a t of 0, and b, for a t of 1.
	Lerp    func(a, b T, t float32) T
	Builder func(t *Theme, value T, child Widget) Widget
	// Child is given to Builder, to put it in what that makes. It isn't made
	// again: a button stays pressed, and a field keeps the keyboard.
	Child Widget

	follower[T]
	built[T]
	lerp         func(a, b T, t float32) T
	from, to, at T
	elapsed      time.Duration
	last         time.Time // of the last tick
	moving       bool
}

const (
	animationTime = 200 * time.Millisecond
	longestStep   = 50 * time.Millisecond // after a pause, go on instead of jumping
)

func (b *AnimatedValueListenableBuilder[T]) Mount() {
	b.lerp = b.Lerp
	if b.lerp == nil {
		b.lerp = lerpOf[T]()
	}
	if b.lerp == nil {
		panic("tinywidget: AnimatedValueListenableBuilder needs a Lerp for this type")
	}
	b.app.addTicker(b)
	b.jump()
	b.start(&b.Node, b.at, b.Builder, b.Child)
}

func (b *AnimatedValueListenableBuilder[T]) Unmount() {
	b.app.dropTicker(b)
	b.follow(nil, &b.Node, nil)
}

// jump goes to the value at once.
func (b *AnimatedValueListenableBuilder[T]) jump() {
	b.follow(b.Value, &b.Node, func(*Node) {}) // tick looks at it
	b.at = b.Value.Get()
	b.to, b.moving = b.at, false
}

func (b *AnimatedValueListenableBuilder[T]) ChildCount() int    { return one(b.child) }
func (b *AnimatedValueListenableBuilder[T]) ChildAt(int) Widget { return b.child }

func (b *AnimatedValueListenableBuilder[T]) Layout(c Constraints) Size {
	if b.follower.v != b.Value { // a list row that shows something else now
		b.jump()
	}
	b.update(&b.Node, b.at, b.Builder, b.Child)
	return layoutOnly(b.child, c)
}

func (b *AnimatedValueListenableBuilder[T]) tick(now time.Time) {
	step := min(now.Sub(b.last), longestStep)
	b.last = now
	if to := b.follower.v.Get(); to != b.to {
		b.from, b.to = b.at, to
		b.elapsed, b.moving = 0, true
		step = 0
	}
	if !b.moving {
		return
	}
	b.elapsed += step
	d := b.Duration
	if d <= 0 {
		d = animationTime
	}
	at := b.to
	if b.elapsed >= d {
		b.moving = false
	} else {
		t := float32(b.elapsed) / float32(d)
		if b.Curve != nil {
			t = b.Curve(t)
		} else {
			t = EaseInOut(t)
		}
		at = b.lerp(b.from, b.to, t)
	}
	if at != b.at {
		b.at = at
		b.markChildren()
	}
}

// Curve is how an animation speeds up and slows down. It turns the part of
// the time that has passed, from 0 to 1, into the part of the way.
type Curve func(t float32) float32

// Linear goes at the same speed all the way.
func Linear(t float32) float32 { return t }

// EaseIn starts slowly.
func EaseIn(t float32) float32 { return t * t }

// EaseOut slows down at the end.
func EaseOut(t float32) float32 { return t * (2 - t) }

// EaseInOut starts slowly and slows down at the end.
func EaseInOut(t float32) float32 {
	if t < 0.5 {
		return 2 * t * t
	}
	return 1 - 2*(1-t)*(1-t)
}

// lerpOf returns the function for the steps between two T, or nil.
func lerpOf[T comparable]() func(a, b T, t float32) T {
	for _, f := range [...]any{lerpInt, lerpFloat, paint.Color.Lerp, lerpInsets} {
		if f, ok := f.(func(a, b T, t float32) T); ok {
			return f
		}
	}
	return nil
}

func lerpFloat(a, b, t float32) float32 { return a + (b-a)*t }

func lerpInt(a, b int, t float32) int {
	d := float32(b-a) * t
	if d < 0 {
		return a + int(d-0.5)
	}
	return a + int(d+0.5)
}

func lerpInsets(a, b EdgeInsets, t float32) EdgeInsets {
	return EdgeInsets{
		Left: lerpInt(a.Left, b.Left, t), Top: lerpInt(a.Top, b.Top, t),
		Right: lerpInt(a.Right, b.Right, t), Bottom: lerpInt(a.Bottom, b.Bottom, t),
	}
}
