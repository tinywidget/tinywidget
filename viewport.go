package tinywidget

import (
	"errors"
	"slices"

	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/scroll"
)

// ErrLayerMemory means that the display had no memory for a scroll view.
var ErrLayerMemory = errors.New("tinywidget: no memory left for a layer")

// scrollable is a widget with a viewport.
type scrollable interface{ viewport() *viewport }

// contents is what a viewport shows a part of.
type contents interface {
	arrange()                        // lay out what asked for it
	bind(tile, slot int)             // get a tile's widgets ready for painting
	paint(tile int, clip paint.Rect) // paint part of a tile
	hit(p paint.Point, f *found)     // look for a widget at p in the contents
}

// viewport shows part of contents that are taller than itself.
//
// Painting widgets is slow and copying pixels is fast. So the contents are
// cut into tiles, bands as wide as the view, which are painted once and then
// only copied while they scroll. The ring has room for the visible tiles and
// a few more. Tile t is kept in slot t % slots, where it replaces one that has
// scrolled far away. So the memory needed doesn't depend on how long the
// contents are, and the visible part is always at most two unbroken blocks.
//
// Widgets in the contents belong to the viewport's own layer. Positions in it
// count from the top of the contents.
type viewport struct {
	layer
	app    *App
	node   *Node // the scroll view itself
	src    contents
	pos    scroll.Scroller
	offset int // the contents' position at the top of the view
	dir    int // the last direction of movement

	tile  int
	slots []int       // the tile in each slot, plus one; 0 is none
	ring  paint.Image // the slots, and one more that stays empty
}

func (v *viewport) mount(n *Node, src contents) {
	if n.layer.page == nil {
		panic("tinywidget: a scroll view inside another is not supported yet")
	}
	v.app, v.node, v.src, v.theme = n.app, n, src, n.theme
	v.app.views = append(v.app.views, v)
}

func (v *viewport) unmount() {
	for i, o := range v.app.views {
		if o == v {
			v.app.views = slices.Delete(v.app.views, i, i+1) // this also clears the last one
			break
		}
	}
	v.app.freeLayer(v.ring.Pix)
	v.ring, v.slots = paint.Image{}, nil
}

// resize prepares for a view of size s. It returns whether the slots are new.
func (v *viewport) resize(s Size, tile int) bool {
	v.pos.View = float32(s.H)
	need := (s.H+tile-1)/tile + 3 // one is cut at both ends, two are spare
	if s.W == v.ring.W && tile == v.tile && need <= len(v.slots) {
		return false
	}
	v.app.freeLayer(v.ring.Pix)
	h := (need + 1) * tile
	v.ring = paint.Image{W: s.W, H: h}
	if v.app.bands == nil {
		v.ring.Pix = v.app.newLayer(s.W, h)
	}
	v.tile = tile
	v.slots = make([]int, need)
	v.fillBlank()
	return true
}

func (v *viewport) fillBlank() {
	if v.ring.Pix == nil {
		return
	}
	c := paint.NewCanvas(v.ring.Pix, v.ring.W, v.ring.H)
	r := paint.Rect{Y0: len(v.slots) * v.tile, X1: v.ring.W, Y1: v.ring.H}
	c.Fill(r, v.background())
	v.app.blit.Flush(v.ring, r)
}

func (v *viewport) background() paint.Color { return v.theme.Colors.Surface.WithOpacity(100) }

// setHeight says how tall the contents are.
func (v *viewport) setHeight(h int) {
	v.pos.Content = float32(h)
	v.bounds = paint.Rect{X1: v.node.size.W, Y1: h}
}

// repaint forgets all painted tiles.
func (v *viewport) repaint() {
	clear(v.slots)
	v.node.MarkPaint()
}

// reveal scrolls until y0 to y1 of the contents can be seen.
func (v *viewport) reveal(y0, y1 int) {
	most := Inf
	if _, ok := v.src.(*ListView); ok {
		// Rows only exist close to the visible ones, and this one has to.
		most = v.tile * 3 / 2
	}
	if d := v.hidden(y0, y1); d != 0 {
		v.pos.ScrollNear(v.pos.Goal()+float32(d), float32(most))
	}
}

// hidden is how far to scroll until y0 to y1 of the contents can be seen.
func (v *viewport) hidden(y0, y1 int) int {
	margin := 4 * v.theme.Grid
	top, h := int(v.pos.Goal()), int(v.pos.View)
	switch {
	case y1+margin > top+h:
		return y1 + margin - h - top
	case y0-margin < top:
		return y0 - margin - top
	}
	return 0
}

// onPull is what wants to know how far a finger pulled, or nil.
func (v *viewport) onPull() func(by int) {
	if s, ok := v.src.(*SingleChildScrollView); ok {
		return s.OnPull
	}
	return nil
}

func (v *viewport) canScroll() bool { return v.pos.Content > v.pos.View }

// onScreen reports whether the view's page can be seen.
func (v *viewport) onScreen() bool { return v.node.layer.page.shown }

// tick moves the contents along by dt seconds.
func (v *viewport) tick(dt float32) {
	if !v.pos.Moving() {
		return
	}
	v.pos.Step(dt)
	if at := v.pos.Offset(); at != v.offset {
		v.dir = 1
		if at < v.offset {
			v.dir = -1
		}
		v.offset = at
		v.node.MarkPaint()
		if s, ok := v.src.(*SingleChildScrollView); ok && s.OnScroll != nil {
			s.OnScroll(at)
		}
	}
}

// prepare gets the tiles ready that this frame shows.
func (v *viewport) prepare() {
	if v.ring.Pix == nil && v.app.bands == nil || v.node.size.H == 0 {
		return
	}
	v.src.arrange()
	v.captureStrips(v)

	// Repaint what changed in tiles that are there already.
	todo := v.damage
	v.damage = region{}
	for _, r := range todo.rects() {
		for t := r.Y0 / v.tile; t*v.tile < r.Y1; t++ {
			if v.slots[t%len(v.slots)] == t+1 {
				v.paint(t, r)
			}
		}
		v.node.layer.mark(r.Add(paint.Point{X: v.node.abs.X0, Y: v.node.abs.Y0 - v.offset}).Intersect(v.node.abs))
	}

	tiles := (v.bounds.Y1 + v.tile - 1) / v.tile
	first := max(v.offset, 0) / v.tile
	last := min((v.offset+v.node.size.H-1)/v.tile, tiles-1)
	for t := first; t <= last; t++ {
		v.ensure(t)
	}
	// Paint one tile ahead, to spread the work over frames.
	if v.pos.Moving() {
		for k := 1; k <= len(v.slots)-(last-first+1); k++ {
			t := last + k
			if v.dir < 0 {
				t = first - k
			}
			if t < 0 || t >= tiles || v.ensure(t) {
				break
			}
		}
	}
}

// ensure paints tile t unless it is there already.
func (v *viewport) ensure(t int) (painted bool) {
	slot := t % len(v.slots)
	if v.slots[slot] == t+1 {
		return false
	}
	v.src.bind(t, slot)
	v.damage = region{} // only what bind changed, all in this tile
	v.paint(t, v.bounds)
	v.slots[slot] = t + 1
	return true
}

// paint paints the part of tile t that is in r.
func (v *viewport) paint(t int, r paint.Rect) {
	if v.app.bands != nil {
		return // show does it
	}
	r = r.Intersect(paint.Rect{Y0: t * v.tile, X1: v.ring.W, Y1: (t + 1) * v.tile})
	if r.Empty() {
		return
	}
	a := v.app
	a.canvas = paint.NewCanvas(v.ring.Pix, v.ring.W, v.ring.H)
	a.shift = paint.Point{Y: (t%len(v.slots) - t) * v.tile}
	at := r.Add(a.shift)
	if a.wantsStrips(r) {
		a.inStrips(r, stripPainter{v: v, t: t})
	} else {
		a.canvas.Clip = at
		a.canvas.Fill(at, v.background())
		v.src.paint(t, r)
	}
	a.blit.Flush(v.ring, at)
	a.Stats.LayerPixels += r.Area()
}

// show copies the visible part of the contents to the screen.
func (v *viewport) show(c *paint.Canvas) {
	if v.app.bands != nil {
		v.showDirect(c)
		v.scrollBar(c)
		return
	}
	if v.ring.Pix == nil {
		return
	}
	dst := paint.Image{Pix: c.Pix, W: c.W, H: c.H}
	ring := len(v.slots) * v.tile
	x0, x1 := c.Clip.X0-c.Origin.X, c.Clip.X1-c.Origin.X
	end := c.Clip.Y1 - c.Origin.Y + v.offset
	for y := c.Clip.Y0 - c.Origin.Y + v.offset; y < end; {
		from := ring // the empty tile, for past the ends
		n := min(end-y, v.tile)
		switch {
		case y < 0:
			n = min(n, -y)
		case y < v.bounds.Y1:
			from = y % ring
			n = min(end-y, v.bounds.Y1-y, ring-from)
		}
		err := v.app.blit.Copy(dst, c.Clip.X0, y-v.offset+c.Origin.Y, v.ring, paint.Rect{X0: x0, Y0: from, X1: x1, Y1: from + n})
		if err != nil {
			v.app.fail(err)
			return
		}
		y += n
	}
	v.scrollBar(c)
}

func (v *viewport) scrollBar(c *paint.Canvas) {
	// The scroll bar gets shorter when pulled past an end.
	h, total := v.node.size.H, v.bounds.Y1
	if s, ok := v.src.(*SingleChildScrollView); total <= h || ok && s.HideScrollBar {
		return
	}
	g := v.theme.Grid // also the bar's width, and the gap beside it
	size := max(h*h/total, 10*g)
	y := (h - size) * v.offset / (total - h)
	y0, y1 := min(max(y, 0), h-2*g), max(min(y+size, h), 2*g)
	x := v.node.size.W - 2*g
	c.Fill(paint.Rect{X0: x, Y0: y0, X1: x + g, Y1: y1}, v.theme.Colors.ScrollBar)
}
