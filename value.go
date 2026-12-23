package tinywidget

import "slices"

// Value holds something that changes while the app runs. Widgets showing it
// redraw when it does. Like widgets, it belongs to the app's goroutine; from
// another one, set it in a function given to App.Post.
type Value[T comparable] struct {
	v         T
	listeners []listener
}

// NewValue makes a value that starts as v.
func NewValue[T comparable](v T) *Value[T] { return &Value[T]{v: v} }

// Get returns the present value.
func (v *Value[T]) Get() T { return v.v }

// Set changes the value and tells the listeners, unless it is the same.
func (v *Value[T]) Set(to T) {
	if v.v == to {
		return
	}
	v.v = to
	for _, f := range v.listeners {
		f.changed()
	}
}

type listener struct {
	owner   *Node // nil for Listen
	changed func()
}

// Listen calls f after every change.
func (v *Value[T]) Listen(f func()) { v.listeners = append(v.listeners, listener{nil, f}) }

// watch is Listen for a widget, until unwatch.
func (v *Value[T]) watch(n *Node, f func()) { v.listeners = append(v.listeners, listener{n, f}) }

func (v *Value[T]) unwatch(n *Node) {
	v.listeners = slices.DeleteFunc(v.listeners, func(l listener) bool { return l.owner == n })
}

// Map returns a value that is always f of v, such as a number as text.
func Map[T, U comparable](v *Value[T], f func(T) U) *Value[U] {
	m := NewValue(f(v.v))
	v.Listen(func() { m.Set(f(v.v)) })
	return m
}
