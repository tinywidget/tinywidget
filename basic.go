package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// layoutOnly gives a child all of its parent.
func layoutOnly(child Widget, c Constraints) Size {
	if child == nil {
		return Size{c.MinW, c.MinH}
	}
	s := LayoutChild(child, c)
	PlaceChild(child, 0, 0)
	return s
}

// Padding keeps space around its child.
type Padding struct {
	Node
	Padding EdgeInsets
	Child   Widget
}

func (p *Padding) ChildCount() int           { return one(p.Child) }
func (p *Padding) ChildAt(int) Widget        { return p.Child }
func (p *Padding) Layout(c Constraints) Size { return pad(p.Child, p.Padding, c) }

func pad(child Widget, e EdgeInsets, c Constraints) Size {
	var s Size
	if child != nil {
		s = LayoutChild(child, c.Deflate(e))
		PlaceChild(child, e.Left, e.Top)
	}
	return Size{s.W + e.Left + e.Right, s.H + e.Top + e.Bottom}
}

// Builder makes its child when it gets on a page, because only then the theme
// is known. Use it for sizes that go with the theme:
//
//	&tw.Builder{Builder: func(t *tw.Theme) tw.Widget {
//		return &tw.Padding{Padding: tw.All(t.Px(24)), Child: list}
//	}}
//
// It makes the child once, not again after SetTheme.
type Builder struct {
	Node
	Builder func(t *Theme) Widget

	child Widget
}

func (b *Builder) Mount() {
	if b.child == nil {
		b.child = b.Builder(b.Theme())
	}
}

func (b *Builder) ChildCount() int           { return one(b.child) }
func (b *Builder) ChildAt(int) Widget        { return b.child }
func (b *Builder) Layout(c Constraints) Size { return layoutOnly(b.child, c) }

// Align takes all the room it can get and puts its child somewhere in it.
type Align struct {
	Node
	Alignment Alignment
	Child     Widget
}

func (a *Align) ChildCount() int           { return one(a.Child) }
func (a *Align) ChildAt(int) Widget        { return a.Child }
func (a *Align) Layout(c Constraints) Size { return align(a.Child, a.Alignment, c) }

func align(child Widget, to Alignment, c Constraints) Size {
	var s Size
	if child != nil {
		s = LayoutChild(child, c.Loose())
	}
	size := s
	if c.MaxW < Inf {
		size.W = c.MaxW
	}
	if c.MaxH < Inf {
		size.H = c.MaxH
	}
	size = c.Constrain(size)
	if child != nil {
		PlaceChild(child, (size.W-s.W)*(to.X+1)/2, (size.H-s.H)*(to.Y+1)/2)
	}
	return size
}

// Center puts its child in the middle of the room it can get.
type Center struct {
	Node
	Child Widget
}

func (a *Center) ChildCount() int           { return one(a.Child) }
func (a *Center) ChildAt(int) Widget        { return a.Child }
func (a *Center) Layout(c Constraints) Size { return align(a.Child, CenterCenter, c) }

// SizedBox gives its child a fixed size. A side that is 0 is up to the child.
type SizedBox struct {
	Node
	Width, Height int
	Child         Widget
}

func (b *SizedBox) ChildCount() int    { return one(b.Child) }
func (b *SizedBox) ChildAt(int) Widget { return b.Child }
func (b *SizedBox) Layout(c Constraints) Size {
	return layoutOnly(b.Child, c.tighten(b.Width, b.Height))
}

// Container is a coloured box around its child. With a colour from
// paint.Color.WithOpacity, what is behind it shines through. A side of 0 is up to the
// child, or as big as possible if there is none.
type Container struct {
	Node
	Width, Height int
	Padding       EdgeInsets
	Color         paint.Color
	BorderRadius  int
	Child         Widget
}

func (b *Container) ChildCount() int    { return one(b.Child) }
func (b *Container) ChildAt(int) Widget { return b.Child }

func (b *Container) Layout(c Constraints) Size {
	c = c.tighten(b.Width, b.Height)
	if b.Child == nil {
		return align(nil, CenterCenter, c)
	}
	return pad(b.Child, b.Padding, c)
}

// Opaque is true for a box in a solid colour without rounded corners.
func (b *Container) Opaque() bool { return b.Color.Solid() && b.BorderRadius == 0 }

func (b *Container) Paint(c *paint.Canvas) {
	c.RRect(paint.XYWH(0, 0, b.size.W, b.size.H), b.BorderRadius, b.Color)
}
