package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// BandDisplay is a Display with a picture memory of its own, on a chip that
// has no room for a whole picture. The app paints it band by band, straight
// from the widgets, and keeps no layers. So it needs little memory, but
// scrolling paints everything that moves, and pages and dialogs come without
// sliding in.
//
// The app doesn't call Back and Show.
type BandDisplay interface {
	Display
	// Band returns memory to paint in. It has to have room for at least one
	// row of the screen, and its size can't change.
	Band() []uint16
	// ShowBand puts pix, the start of what Band returned, at r on the screen.
	// The rows of r follow each other without a gap.
	ShowBand(pix []uint16, r paint.Rect) error
}

// paintBands paints r of the screen in as few bands as possible, and shows
// each.
func (a *App) paintBands(r paint.Rect) {
	for r.Y0 < r.Y1 && a.err == nil {
		pix := a.bands.Band()
		band := r
		band.Y1 = min(r.Y1, r.Y0+len(pix)/r.W())
		if band.Empty() {
			panic("tinywidget: a band has to have room for a row")
		}
		pix = pix[:band.Area()]
		a.canvas = paint.NewCanvas(pix, band.W(), band.H())
		a.shift = paint.Point{X: -band.X0, Y: -band.Y0}
		a.paintScreen(band)
		if a.err == nil {
			a.err = a.bands.ShowBand(pix, band)
		}
		r.Y0 = band.Y1
	}
}

// showDirect paints the visible part of the contents, for an app without
// layers.
func (v *viewport) showDirect(c *paint.Canvas) {
	a, clip, origin, shift := v.app, c.Clip, c.Origin, v.app.shift
	c.Fill(clip.Add(paint.Point{X: -origin.X, Y: -origin.Y}), v.background())
	a.shift = paint.Point{X: origin.X, Y: origin.Y - v.offset}
	r := clip.Add(paint.Point{X: -a.shift.X, Y: -a.shift.Y}).Intersect(v.bounds)
	for y := r.Y0; y < r.Y1; {
		t := y / v.tile
		end := min((t+1)*v.tile, r.Y1)
		v.src.paint(t, paint.Rect{X0: r.X0, Y0: y, X1: r.X1, Y1: end})
		y = end
	}
	a.shift, c.Clip, c.Origin = shift, clip, origin
}

// drawDirect paints the part of the keyboard in clip, a rectangle on the
// screen, for an app without layers.
func (k *keyboard) drawDirect(c *paint.Canvas, clip paint.Rect) {
	shift := k.app.shift
	c.Origin = paint.Point{X: shift.X, Y: shift.Y + k.top}
	clip = clip.Add(shift)
	c.Clip = clip
	c.Fill(paint.Rect{X1: k.img.W, Y1: k.img.H}, k.app.theme.Colors.SurfaceContainer)
	for _, s := range k.keys {
		if c.Clip = s.at.Add(c.Origin).Intersect(clip); !c.Clip.Empty() {
			k.paintKey(c, s)
		}
	}
}
