package tinywidget

import (
	"unsafe"

	"github.com/tinywidget/tinywidget/paint"
)

// Image shows a picture at its own size. Where the widget has more room than
// that, the picture is in the middle, and where it has less, it is cut.
type Image struct {
	Node
	Picture *paint.Picture
	// Value, if set, is shown instead of Picture. While it is nil, there is
	// nothing to see.
	Value        *Value[*paint.Picture]
	BorderRadius int

	follower[*paint.Picture]

	// Flash is slow to read. So a big picture is copied to the display's
	// memory for layers when it is first painted.
	fast   paint.Picture
	of     string   // the pixels it is a copy of
	memory []uint16 // or nil if there is none left
}

// bigPicture is how many bytes make a picture worth a copy.
const bigPicture = 32 << 10

func (m *Image) Mount() { m.follow(m.Value, &m.Node, (*Node).MarkLayout) }

func (m *Image) Unmount() {
	m.follow(nil, &m.Node, nil)
	m.app.freeLayer(m.memory)
	m.memory, m.of = nil, ""
}

// quick returns p, or a copy of it that is quicker to read.
func (m *Image) quick(p *paint.Picture) *paint.Picture {
	if _, soft := m.app.blit.(softBlitter); soft || m.app.bands != nil || len(p.Pix) < bigPicture {
		return p
	}
	if unsafe.StringData(m.of) != unsafe.StringData(p.Pix) || len(m.of) != len(p.Pix) {
		m.app.freeLayer(m.memory)
		m.of, m.memory = p.Pix, m.app.tryLayer(len(p.Pix)/2, 1)
		if m.memory != nil {
			copy(unsafe.Slice((*byte)(unsafe.Pointer(&m.memory[0])), len(p.Pix)), p.Pix)
		}
	}
	if m.memory == nil {
		return p
	}
	m.fast = *p
	m.fast.Pix = unsafe.String((*byte)(unsafe.Pointer(&m.memory[0])), len(p.Pix))
	return &m.fast
}

func (m *Image) picture() *paint.Picture {
	if m.Value != nil {
		return m.Value.Get()
	}
	return m.Picture
}

func (m *Image) Layout(Constraints) Size {
	m.Mount() // the value may be another one
	if p := m.picture(); p != nil {
		return Size{p.W, p.H}
	}
	return Size{}
}

// Opaque is true if the picture hides all that is behind the widget.
func (m *Image) Opaque() bool {
	p := m.picture()
	return p != nil && p.Opaque() && m.BorderRadius == 0 && p.W >= m.size.W && p.H >= m.size.H
}

func (m *Image) Paint(c *paint.Canvas) {
	if p := m.picture(); p != nil {
		c.PictureIn(paint.XYWH(0, 0, m.size.W, m.size.H), m.quick(p), m.BorderRadius)
	}
}

// Card is a box with rounded corners around something that belongs together.
type Card struct {
	Node
	Color   paint.Color // the theme's SurfaceContainer if not set
	Padding EdgeInsets
	Child   Widget
}

func (b *Card) ChildCount() int           { return one(b.Child) }
func (b *Card) ChildAt(int) Widget        { return b.Child }
func (b *Card) Layout(c Constraints) Size { return pad(b.Child, b.Padding, c) }

func (b *Card) Paint(c *paint.Canvas) {
	c.RRect(paint.XYWH(0, 0, b.size.W, b.size.H), b.Theme().CardRadius, b.Color.Or(b.Theme().Colors.SurfaceContainer))
}
