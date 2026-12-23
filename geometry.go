package tinywidget

// Size is a widget's size in pixels.
type Size struct{ W, H int }

// Inf is the maximum of a Constraints side without a limit.
const Inf = 1 << 30

// Constraints say how big a widget may be. A parent hands them down, the
// widget answers with its size, and the parent decides where it goes.
type Constraints struct{ MinW, MaxW, MinH, MaxH int }

// Tight allows exactly one size.
func Tight(w, h int) Constraints { return Constraints{w, w, h, h} }

// Loose drops the minimums.
func (c Constraints) Loose() Constraints { return Constraints{0, c.MaxW, 0, c.MaxH} }

// Constrain returns the allowed size closest to s.
func (c Constraints) Constrain(s Size) Size {
	return Size{min(max(s.W, c.MinW), c.MaxW), min(max(s.H, c.MinH), c.MaxH)}
}

// Deflate leaves room for e around the widget.
func (c Constraints) Deflate(e EdgeInsets) Constraints {
	w, h := e.Left+e.Right, e.Top+e.Bottom
	return Constraints{less(c.MinW, w), less(c.MaxW, w), less(c.MinH, h), less(c.MaxH, h)}
}

func less(limit, n int) int {
	if limit == Inf {
		return Inf
	}
	return max(limit-n, 0)
}

// tighten fixes the sides for which w or h isn't 0, within the limits of c.
func (c Constraints) tighten(w, h int) Constraints {
	s := c.Constrain(Size{w, h})
	if w > 0 {
		c.MinW, c.MaxW = s.W, s.W
	}
	if h > 0 {
		c.MinH, c.MaxH = s.H, s.H
	}
	return c
}

// EdgeInsets is space along the four sides.
type EdgeInsets struct{ Left, Top, Right, Bottom int }

// All is the same space on every side.
func All(n int) EdgeInsets { return EdgeInsets{n, n, n, n} }

// Symmetric is the same space left and right, and above and below.
func Symmetric(horizontal, vertical int) EdgeInsets {
	return EdgeInsets{horizontal, vertical, horizontal, vertical}
}

// Alignment is a place in a rectangle: -1 is left or top, 0 the middle and 1
// right or bottom.
type Alignment struct{ X, Y int }

var (
	TopLeft      = Alignment{-1, -1}
	TopCenter    = Alignment{0, -1}
	TopRight     = Alignment{1, -1}
	CenterLeft   = Alignment{-1, 0}
	CenterCenter = Alignment{0, 0}
	CenterRight  = Alignment{1, 0}
	BottomLeft   = Alignment{-1, 1}
	BottomCenter = Alignment{0, 1}
	BottomRight  = Alignment{1, 1}
)
