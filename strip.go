package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// StripDisplay is a Blitter that has a little memory which is much faster than
// that of its framebuffers. Big things are painted there, a strip of a few rows
// at a time, and then copied.
type StripDisplay interface {
	Blitter
	// Strip returns memory for a strip, for at least one row of the screen. It
	// may be another one each time.
	Strip() []uint16
	// CopyStrip copies a strip, which Strip returned last, to x, y of dst. It
	// may return before that is done. The CPU doesn't draw in dst before
	// WaitStrip.
	CopyStrip(dst paint.Image, x, y int, strip paint.Image) error
	// WaitStrip returns when all strips are copied.
	WaitStrip() error
}

// manyPixels is how big something has to be to be painted in strips.
const manyPixels = 480 * 40

func (a *App) wantsStrips(r paint.Rect) bool {
	return a.strips != nil && !a.strip && a.until == nil && r.Area() >= manyPixels
}

// hasView reports whether there is a scroll view in w. Those copy from their
// layers, which is best done at once.
func hasView(w Widget) bool {
	if _, ok := w.(scrollable); ok {
		return true
	}
	for i := range w.ChildCount() {
		if hasView(w.ChildAt(i)) {
			return true
		}
	}
	return false
}

// stripPainter paints r of w, or of tile t of v.
type stripPainter struct {
	w Widget
	v *viewport
	t int
}

func (p stripPainter) paint(a *App, r paint.Rect) {
	if p.w != nil {
		a.paint(p.w, r)
		return
	}
	a.canvas.Clip = r.Add(a.shift)
	a.canvas.Origin = paint.Point{}
	a.canvas.Fill(a.canvas.Clip, p.v.background())
	p.v.src.paint(p.t, r)
}

// inStrips paints r of the present layer a strip at a time. What is painted has
// to cover all of r.
func (a *App) inStrips(r paint.Rect, p stripPainter) {
	dst, shift := a.canvas, a.shift
	to := paint.Image{Pix: dst.Pix, W: dst.W, H: dst.H}
	a.strip = true
	for y := r.Y0; y < r.Y1; {
		pix := a.strips.Strip()
		part := r
		part.Y0, part.Y1 = y, min(r.Y1, y+len(pix)/r.W())
		y = part.Y1
		pix = pix[:part.Area()]
		a.canvas = paint.NewCanvas(pix, part.W(), part.H())
		a.shift = paint.Point{X: -part.X0, Y: -part.Y0}
		p.paint(a, part)
		at := part.Add(shift)
		if err := a.strips.CopyStrip(to, at.X0, at.Y0, paint.Image{Pix: pix, W: part.W(), H: part.H()}); err != nil {
			a.fail(err)
			break
		}
	}
	if err := a.strips.WaitStrip(); err != nil {
		a.fail(err)
	}
	a.canvas, a.shift, a.strip = dst, shift, false
}
