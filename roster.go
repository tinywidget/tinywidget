package tinywidget

import "slices"

// roster is a list of widgets that each get a turn in a frame. In its turn a
// widget can run code of the app, which may hide or close any of the others.
// So nothing moves up in the list before the round is over:
//
//	n := r.begin()
//	for i := range n {
//		if w := r.all[i]; w != nil { // else it has left
//			...
//		}
//	}
//	r.end()
type roster[T comparable] struct {
	all   []T
	round bool // somebody goes through the list
	gaps  bool // some left meanwhile
}

func (r *roster[T]) add(w T) { r.all = append(r.all, w) }

func (r *roster[T]) drop(w T) {
	i := slices.Index(r.all, w)
	if i < 0 {
		return
	}
	if r.round {
		var none T
		r.all[i], r.gaps = none, true
		return
	}
	r.all = slices.Delete(r.all, i, i+1) // this also clears the last one
}

// begin returns how many get a turn. Those that come later wait for the next
// round.
func (r *roster[T]) begin() int {
	r.round = true
	return len(r.all)
}

func (r *roster[T]) end() {
	r.round = false
	if r.gaps {
		r.gaps = false
		var none T
		r.all = slices.DeleteFunc(r.all, func(w T) bool { return w == none })
	}
}
