package tinywidget

import "slices"

// Value holds something that changes while the app runs. Widgets showing it
// redraw when it does. Like widgets, it belongs to the app's goroutine; from
// another one, set it in a function given to App.Post.
type Value[T comparable] struct {
	v         T
	listeners []listener
	telling   int  // how many Sets are telling the listeners right now
	gone      bool // some listeners left meanwhile
	source    source[T]
}

// source is where a value made by Map comes from. It listens there only while
// it has listeners itself, so that a page that was closed can be forgotten.
type source[T comparable] struct {
	get    func() T
	listen func() (stop func())
	stop   func() // nil while nobody listens
}

// NewValue makes a value that starts as v.
func NewValue[T comparable](v T) *Value[T] { return &Value[T]{v: v} }

// Get returns the present value. That of a nil *Value, which a widget may have
// been given, is zero.
func (v *Value[T]) Get() T {
	if v == nil {
		var zero T
		return zero
	}
	if v.source.get != nil && v.source.stop == nil {
		v.v = v.source.get()
	}
	return v.v
}

// Set changes the value and tells the listeners, unless it is the same.
func (v *Value[T]) Set(to T) {
	if v.v == to {
		return
	}
	v.v = to
	// Listeners may come and go meanwhile, when a change hides a widget.
	v.telling++
	for i := 0; i < len(v.listeners); i++ {
		if f := v.listeners[i].changed; f != nil {
			f()
		}
	}
	v.telling--
	if v.gone && v.telling == 0 {
		v.sweep()
	}
}

type listener struct {
	id      any    // a *Node, or a pointer of its own
	changed func() // nil once it has left
}

// Listen calls f after every change, until stop is called. A widget of your
// own listens in Mount and stops in Unmount.
func (v *Value[T]) Listen(f func()) (stop func()) {
	id := new(int)
	v.watch(id, f)
	return func() { v.unwatch(id) }
}

func (v *Value[T]) watch(id any, f func()) {
	if v.source.get != nil && v.source.stop == nil {
		v.v = v.source.get()
		v.source.stop = v.source.listen()
	}
	v.listeners = append(v.listeners, listener{id, f})
}

func (v *Value[T]) unwatch(id any) {
	for i := range v.listeners {
		if v.listeners[i].id == id {
			v.listeners[i] = listener{}
			v.gone = true
		}
	}
	if v.gone && v.telling == 0 {
		v.sweep()
	}
}

// sweep takes out the listeners that have left.
func (v *Value[T]) sweep() {
	v.gone = false
	v.listeners = slices.DeleteFunc(v.listeners, func(l listener) bool { return l.changed == nil })
	if len(v.listeners) == 0 && v.source.stop != nil {
		v.source.stop()
		v.source.stop = nil
	}
}

// follower is a widget's subscription to one of its values. The widget calls
// follow in Mount and in every Layout, because an app may give it another
// value, as a ListView's ItemBuilder does with a used row.
type follower[T comparable] struct{ v *Value[T] }

// follow makes changed run on n after every change of v, and no longer after
// changes of the value before. v may be nil.
func (f *follower[T]) follow(v *Value[T], n *Node, changed func(*Node)) {
	if f.v != v {
		f.move(v, n, changed)
	}
}

// move is apart from follow because TinyGo allocates what a closure captures
// at the start of the function, even if it returns before that.
func (f *follower[T]) move(v *Value[T], n *Node, changed func(*Node)) {
	if f.v != nil {
		f.v.unwatch(n)
	}
	f.v = v
	if v != nil {
		v.watch(n, func() { changed(n) })
	}
}

// Map returns a value that is always f of v, such as a number as text. Change
// v, not the result.
func Map[T, U comparable](v *Value[T], f func(T) U) *Value[U] {
	m := &Value[U]{}
	m.source.get = func() U { return f(v.Get()) }
	m.source.listen = func() func() { return v.Listen(func() { m.Set(f(v.v)) }) }
	return m
}
