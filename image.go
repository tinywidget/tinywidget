package tinywidget

import (
	"unsafe"

	"github.com/tinywidget/tinywidget/meter"
	"github.com/tinywidget/tinywidget/paint"
)

// BoxFit is how an Image makes its picture fit.
type BoxFit uint8

const (
	BoxFitNone    BoxFit = iota // at its own size
	BoxFitCover                 // fills all the room, and is cut where it is too long
	BoxFitContain               // all of it can be seen, as big as possible
	BoxFitFill                  // stretched to fill the room
)

// Image shows a picture at its own size. Where the widget has more room than
// that, the picture is in the middle, and where it has less, it is cut. With
// another Fit it takes all the room there is, and the picture gets bigger or
// smaller. That is slower to paint, and has no rounded corners.
type Image struct {
	Node
	Picture *paint.Picture
	Fit     BoxFit
	// Value, if set, is shown instead of Picture. While it is nil, there is
	// nothing to see.
	Value        *Value[*paint.Picture]
	BorderRadius int

	follower[*paint.Picture]

	copy PictureCopy
}

func (m *Image) Mount() { m.follow(m.Value, &m.Node, (*Node).MarkLayout) }

func (m *Image) Unmount() {
	m.follow(nil, &m.Node, nil)
	m.copy.Free(m.app)
}

// PictureCopy keeps a copy of a picture where it is quick to read. Flash is
// slow, so a widget of your own that paints a big picture again and again
// passes it through Of, and calls Free in Unmount. An Image does that itself.
type PictureCopy struct {
	fast   paint.Picture
	of     string   // the pixels it is a copy of
	memory []uint16 // or nil if there is none left
	done   int      // how many bytes are in it
}

// bigPicture is how many bytes make a picture worth a copy.
const bigPicture = 32 << 10

// Of returns p, or a copy of it in the display's memory for layers. The first
// call for a picture makes the copy.
func (m *PictureCopy) Of(a *App, p *paint.Picture) *paint.Picture {
	m.Load(a, p, len(p.Pix))
	if m.memory == nil {
		return p
	}
	m.fast = *p
	m.fast.Pix = unsafe.String((*byte)(unsafe.Pointer(&m.memory[0])), len(p.Pix))
	return &m.fast
}

// Load copies up to most bytes of p, and returns true when Of has all of it. So
// a widget that needs many pictures can get them one after the other, with a
// little work in each frame.
func (m *PictureCopy) Load(a *App, p *paint.Picture, most int) bool {
	if _, soft := a.blit.(softBlitter); soft || a.bands != nil || len(p.Pix) < bigPicture {
		return true
	}
	if unsafe.StringData(m.of) != unsafe.StringData(p.Pix) || len(m.of) != len(p.Pix) {
		a.freeLayer(m.memory)
		m.of, m.done = p.Pix, 0
		if m.memory = a.tryLayer((len(p.Pix)+1)/2, 1); m.memory == nil {
			m.done = len(p.Pix)
		}
	}
	if m.done < len(p.Pix) {
		k := meter.Enter(meter.Load)
		all := unsafe.Slice((*byte)(unsafe.Pointer(&m.memory[0])), len(p.Pix))
		m.done += copy(all[m.done:], p.Pix[m.done:min(m.done+most, len(p.Pix))])
		meter.Leave(k)
	}
	return m.done == len(p.Pix)
}

// Free gives the memory back.
func (m *PictureCopy) Free(a *App) {
	a.freeLayer(m.memory)
	m.memory, m.of, m.done = nil, "", 0
}

func (m *Image) picture() *paint.Picture {
	if m.Value != nil {
		return m.Value.Get()
	}
	return m.Picture
}

func (m *Image) Layout(c Constraints) Size {
	m.Mount() // the value may be another one
	if m.Fit != BoxFitNone {
		return fill(c)
	}
	if p := m.picture(); p != nil {
		return Size{p.W, p.H}
	}
	return Size{}
}

// Opaque is true if the picture hides all that is behind the widget.
func (m *Image) Opaque() bool {
	p := m.picture()
	if m.Fit == BoxFitCover || m.Fit == BoxFitFill {
		return p != nil && p.Opaque()
	}
	return p != nil && p.Opaque() && m.Fit == BoxFitNone && m.BorderRadius == 0 && p.W >= m.size.W && p.H >= m.size.H
}

func (m *Image) Paint(c *paint.Canvas) {
	p := m.picture()
	if p == nil {
		return
	}
	if m.Fit == BoxFitNone {
		c.PictureIn(paint.XYWH(0, 0, m.size.W, m.size.H), m.copy.Of(m.app, p), m.BorderRadius)
		return
	}
	c.PictureScaled(m.Fit.rect(p, m.size), m.copy.Of(m.app, p))
}

// rect is where a picture goes in a widget of size s.
func (f BoxFit) rect(p *paint.Picture, s Size) paint.Rect {
	w, h := s.W, s.H
	// Whether the picture is wider than the room, for its height.
	if wide := p.W*s.H > p.H*s.W; f != BoxFitFill && wide == (f == BoxFitCover) {
		w = p.W * s.H / p.H
	} else if f != BoxFitFill {
		h = p.H * s.W / p.W
	}
	return paint.XYWH((s.W-w)/2, (s.H-h)/2, w, h)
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
