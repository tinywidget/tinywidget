package tinywidget

// MainAxisAlignment places children along a Row or Column with room to spare.
type MainAxisAlignment uint8

const (
	MainAxisStart MainAxisAlignment = iota
	MainAxisEnd
	MainAxisCenter
	MainAxisSpaceBetween
	MainAxisSpaceAround
	MainAxisSpaceEvenly
)

// CrossAxisAlignment places children across a Row or Column.
type CrossAxisAlignment uint8

const (
	CrossAxisCenter CrossAxisAlignment = iota
	CrossAxisStart
	CrossAxisEnd
	CrossAxisStretch
)

// MainAxisSize is how much room a Row or Column takes along its direction.
type MainAxisSize uint8

const (
	MainAxisMax MainAxisSize = iota // all there is
	MainAxisMin                     // what the children need
)

// Row puts its children side by side.
type Row struct {
	Node
	MainAxisAlignment  MainAxisAlignment
	CrossAxisAlignment CrossAxisAlignment
	MainAxisSize       MainAxisSize
	Spacing            int
	Children           []Widget
}

// SetChildren puts other children in the place of the present ones, as for a
// Column.
func (r *Row) SetChildren(children []Widget) {
	swapChildren(&r.Node, r.Children, children)
	r.Children = children
}

func (r *Row) ChildCount() int      { return len(r.Children) }
func (r *Row) ChildAt(i int) Widget { return r.Children[i] }
func (r *Row) Layout(c Constraints) Size {
	return flex{false, r.MainAxisAlignment, r.CrossAxisAlignment, r.MainAxisSize, r.Spacing}.layout(c, r.Children)
}

// Column puts its children below each other.
type Column struct {
	Node
	MainAxisAlignment  MainAxisAlignment
	CrossAxisAlignment CrossAxisAlignment
	MainAxisSize       MainAxisSize
	Spacing            int
	Children           []Widget
}

// SetChildren puts other children in the place of the present ones. Those that
// are in both stay as they are: a field keeps the keyboard, a list its place.
// Once the widget is in an app, this is the only way to change Children:
//
//	col.SetChildren(append(col.Children, another))
//
// To leave some out, make a new slice. slices.Delete and the like change the
// present one, and then nobody knows what was in it.
func (r *Column) SetChildren(children []Widget) {
	swapChildren(&r.Node, r.Children, children)
	r.Children = children
}

func (r *Column) ChildCount() int      { return len(r.Children) }
func (r *Column) ChildAt(i int) Widget { return r.Children[i] }
func (r *Column) Layout(c Constraints) Size {
	return flex{true, r.MainAxisAlignment, r.CrossAxisAlignment, r.MainAxisSize, r.Spacing}.layout(c, r.Children)
}

// Expanded makes its child fill the room left over in a Row or Column. With
// several, Flex says how many shares each gets; 0 counts as 1.
type Expanded struct {
	Node
	Flex  int
	Child Widget
}

func (e *Expanded) ChildCount() int           { return one(e.Child) }
func (e *Expanded) ChildAt(int) Widget        { return e.Child }
func (e *Expanded) Layout(c Constraints) Size { return layoutOnly(e.Child, c) }

// Spacer is room between the children of a Row or Column.
type Spacer struct {
	Node
	Flex int
}

func (s *Spacer) Layout(c Constraints) Size { return Size{c.MinW, c.MinH} }

func shares(w Widget) int {
	switch w := w.(type) {
	case *Expanded:
		return max(w.Flex, 1)
	case *Spacer:
		return max(w.Flex, 1)
	}
	return 0
}

type flex struct {
	vertical bool
	main     MainAxisAlignment
	cross    CrossAxisAlignment
	size     MainAxisSize
	spacing  int
}

// constraints makes Constraints from limits along and across the direction.
func (f flex) constraints(minM, maxM, minC, maxC int) Constraints {
	if f.vertical {
		return Constraints{minC, maxC, minM, maxM}
	}
	return Constraints{minM, maxM, minC, maxC}
}

func (f flex) along(s Size) (main, cross int) {
	if f.vertical {
		return s.H, s.W
	}
	return s.W, s.H
}

func (f flex) layout(c Constraints, children []Widget) Size {
	maxM, maxC := f.along(Size{c.MaxW, c.MaxH})
	minM, minC := f.along(Size{c.MinW, c.MinH})
	crossMin := 0
	if f.cross == CrossAxisStretch && maxC < Inf {
		crossMin = maxC
	}

	// First the children that decide for themselves, then the rest share
	// what is left.
	used, widest, total := f.spacing*max(len(children)-1, 0), 0, 0
	for _, w := range children {
		if n := shares(w); n > 0 && maxM < Inf {
			total += n
			continue
		}
		m, x := f.along(LayoutChild(w, f.constraints(0, Inf, crossMin, maxC)))
		used += m
		widest = max(widest, x)
	}
	if total > 0 {
		left, given, seen := max(maxM-used, 0), 0, 0
		for _, w := range children {
			n := shares(w)
			if n == 0 {
				continue
			}
			seen += n
			m := left*seen/total - given // so that rounding loses no pixel
			given += m
			_, x := f.along(LayoutChild(w, f.constraints(m, m, crossMin, maxC)))
			widest = max(widest, x)
		}
		used += left
	}

	size := used
	if f.size == MainAxisMax && maxM < Inf {
		size = maxM
	}
	size = min(max(size, minM), maxM)
	across := min(max(widest, minC), maxC)

	free, n := max(size-used, 0), len(children)
	at, gap := 0, 0
	switch f.main {
	case MainAxisEnd:
		at = free
	case MainAxisCenter:
		at = free / 2
	case MainAxisSpaceBetween:
		gap = free / max(n-1, 1)
	case MainAxisSpaceAround:
		gap = free / max(n, 1)
		at = gap / 2
	case MainAxisSpaceEvenly:
		gap = free / (n + 1)
		at = gap
	}
	for _, w := range children {
		m, x := f.along(w.Base().size)
		side := 0
		switch f.cross {
		case CrossAxisCenter:
			side = (across - x) / 2
		case CrossAxisEnd:
			side = across - x
		}
		if f.vertical {
			PlaceChild(w, side, at)
		} else {
			PlaceChild(w, at, side)
		}
		at += m + gap + f.spacing
	}
	if f.vertical {
		return Size{across, size}
	}
	return Size{size, across}
}
