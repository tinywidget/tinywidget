package paint

import (
	"unsafe"

	"github.com/tinywidget/tinywidget/meter"
)

// Picture is a picture in many colours. Its pixels are strings so that they
// can stay in flash.
type Picture struct {
	W, H int
	// Pix has two bytes for each pixel, RGB565 with the low byte first, row
	// after row. With a Palette it has one byte, the number of the colour.
	Pix string
	// Palette, if set, has up to 256 colours of two bytes each. A picture with
	// one takes half the memory.
	Palette string
	// Alpha says how much of each pixel covers what is behind it, from 0 for
	// nothing to 15 for all. It has 4 bits for each pixel, the left one of two
	// in the high half, and every row starts on a whole byte. A picture without
	// Alpha is opaque.
	Alpha string
}

// Tinted is p with a colour over it, as strong as the colour's opacity. For an
// opaque picture with a Palette, that takes no more time than p alone.
type Tinted struct {
	*Picture
	Tint Color
}

func (t Tinted) strength() (over, a uint32) {
	if !t.Tint.Set() {
		return 0, 0
	}
	k := t.Tint.ink()
	return k.over, k.opacity
}

// cheap reports whether the tint can go into the palette.
func (t Tinted) cheap() bool { return t.Palette != "" && t.Opaque() }

// TintedIn is PictureIn with a tint on the picture.
func (c *Canvas) TintedIn(r Rect, p Tinted, radius int) {
	k := meter.Enter(meter.Picture)
	if p.cheap() {
		over, a := p.strength()
		c.pictureIn(r, p.Picture, radius, over, a)
	} else {
		c.pictureIn(r, p.Picture, radius, 0, 0)
		c.RRect(r.Intersect(XYWH(r.X0+(r.W()-p.W)/2, r.Y0+(r.H()-p.H)/2, p.W, p.H)), radius, p.Tint)
	}
	meter.Leave(k)
}

// TintedScaled is PictureScaled with a tint on the picture.
func (c *Canvas) TintedScaled(r Rect, p Tinted) {
	k := meter.Enter(meter.Scaled)
	if p.cheap() {
		over, a := p.strength()
		c.pictureScaled(r, p.Picture, over, a)
	} else {
		c.pictureScaled(r, p.Picture, 0, 0)
		c.Fill(r, p.Tint)
	}
	meter.Leave(k)
}

// Opaque reports whether nothing shines through p.
func (p *Picture) Opaque() bool { return p.Alpha == "" }

// Picture draws p with its top left at x, y.
func (c *Canvas) Picture(p *Picture, x, y int) { c.PictureIn(XYWH(x, y, p.W, p.H), p, 0) }

// PictureIn draws p in the middle of r, which cuts off what is bigger. With a
// radius, what can be seen of p gets rounded corners.
func (c *Canvas) PictureIn(r Rect, p *Picture, radius int) {
	k := meter.Enter(meter.Picture)
	c.pictureIn(r, p, radius, 0, 0)
	meter.Leave(k)
}

func (c *Canvas) pictureIn(r Rect, p *Picture, radius int, over, tint uint32) {
	p.check()
	r = r.Add(c.Origin)
	x, y := r.X0+(r.W()-p.W)/2, r.Y0+(r.H()-p.H)/2
	box := r.Intersect(XYWH(x, y, p.W, p.H))
	see := box.Intersect(c.Clip)
	if see.Empty() {
		return
	}
	radius = min(radius, box.W()/2, box.H()/2)
	var mask []uint8
	if radius > 0 {
		mask = corner(radius)
	}
	for yy := see.Y0; yy < see.Y1; yy++ {
		row := c.Pix[yy*c.W:][:c.W]
		x0, x1 := see.X0, see.X1
		if my := min(yy-box.Y0, box.Y1-1-yy); my < radius {
			// The ends of this row are in the corners.
			m := mask[my*radius:][:radius]
			for ; x0 < x1 && x0 < box.X0+radius; x0++ {
				row[x0] = p.on(row[x0], x0-x, yy-y, m[x0-box.X0], over, tint)
			}
			for ; x1 > x0 && x1 > box.X1-radius; x1-- {
				row[x1-1] = p.on(row[x1-1], x1-1-x, yy-y, m[box.X1-x1], over, tint)
			}
		}
		if x0 < x1 {
			p.row(row[x0:x1], x0-x, yy-y, over, tint)
		}
	}
}

// check panics if p is broken.
func (p *Picture) check() {
	each := 2
	if p.Palette != "" {
		each = 1
	}
	if len(p.Pix) < each*p.W*p.H || !p.Opaque() && len(p.Alpha) < (p.W+1)/2*p.H {
		panic("paint: a Picture has fewer pixels than its size says")
	}
}

// pixel is the colour at x, y.
func (p *Picture) pixel(x, y int) uint16 {
	from, i := p.Pix, y*p.W+x
	if p.Palette != "" {
		from, i = p.Palette, int(p.Pix[i])
	}
	return uint16(from[2*i]) | uint16(from[2*i+1])<<8
}

// alpha is how much of pixel x, y covers what is behind it, from 0 to 32.
func (p *Picture) alpha(x, y int) uint32 {
	if p.Opaque() {
		return 32
	}
	return uint32(coverage[p.Alpha[y*((p.W+1)/2)+x>>1]>>(4*(1-x&1))&15])
}

// PictureScaled draws p as big as r, with smooth steps between its pixels.
func (c *Canvas) PictureScaled(r Rect, p *Picture) {
	k := meter.Enter(meter.Scaled)
	c.pictureScaled(r, p, 0, 0)
	meter.Leave(k)
}

func (c *Canvas) pictureScaled(r Rect, p *Picture, over, tint uint32) {
	p.check()
	r = r.Add(c.Origin)
	see := r.Intersect(c.Clip)
	if see.Empty() || p.W <= 0 || p.H <= 0 {
		return
	}
	if !p.Opaque() {
		c.scaledAlpha(r, see, p)
		return
	}
	// Positions in p are in 65536ths of a pixel, from the middle of its first.
	dx, dy := p.W<<16/r.W(), p.H<<16/r.H()
	w := see.W()
	if len(between) < 2*w {
		between = make([]uint32, 2*w)
	}
	// Rows of p that are as wide as r already, and which ones they are.
	upper, lower := between[:w], between[w:2*w]
	up, low := -1, -1
	first := (see.X0-r.X0)*dx + dx/2 - 1<<15
	for y := see.Y0; y < see.Y1; y++ {
		sy := min(max((y-r.Y0)*dy+dy/2-1<<15, 0), (p.H-1)<<16)
		y0, fy := sy>>16, uint32(sy>>11&31)
		if y0 != up {
			if y0 == low {
				upper, lower, up, low = lower, upper, low, up
			} else {
				p.stretch(upper, y0, first, dx, over, tint)
				up = y0
			}
		}
		row := c.Pix[y*c.W+see.X0:][:w]
		above := upper[:len(row)]
		y1 := min(y0+1, p.H-1)
		if fy == 0 || y1 == y0 {
			for i, m := range above {
				row[i] = uint16(m | m>>16)
			}
			continue
		}
		if y1 != low {
			p.stretch(lower, y1, first, dx, over, tint)
			low = y1
		}
		mixRows(row, above, lower[:len(row)], fy)
	}
}

// mixRows writes what is between two rows of spread colours: the first for t = 0,
// and the second for t = 32.
func mixRows(dst []uint16, above, below []uint32, t uint32) {
	i := 0
	if len(dst) > 0 && uintptr(unsafe.Pointer(&dst[0]))&2 == 0 {
		p, a, b := unsafe.Pointer(&dst[0]), unsafe.Pointer(&above[0]), unsafe.Pointer(&below[0])
		n := len(dst) / 2
		i = 2 * n
		for i := range n {
			u, l := (*[2]uint32)(unsafe.Add(a, 8*i)), (*[2]uint32)(unsafe.Add(b, 8*i))
			m, k := u[0], u[1]
			m = (m + ((l[0]-m)*t)>>5) & 0x07E0F81F
			k = (k + ((l[1]-k)*t)>>5) & 0x07E0F81F
			*(*uint32)(unsafe.Add(p, 4*i)) = (m|m>>16)&0xFFFF | k&0xFFFF0000 | k<<16
		}
	}
	for ; i < len(dst); i++ {
		m := above[i]
		m = (m + ((below[i]-m)*t)>>5) & 0x07E0F81F
		dst[i] = uint16(m | m>>16)
	}
}

// between is where PictureScaled keeps two rows. It stays, so that drawing
// needs no memory.
var between []uint32

// stretch makes row y of p as wide as dst, with its colours spread. at is the
// position of the first pixel, and dx how far it is to the next.
func (p *Picture) stretch(dst []uint32, y, at, dx int, over, tint uint32) {
	var colors *[256]uint32
	if p.Palette != "" {
		colors = p.colors(over, tint)
	}
	last := p.W - 1
	// Before the middle of the first pixel and after that of the last, there is
	// only one colour.
	for len(dst) > 0 && at < 0 {
		dst[0] = p.spreadAt(colors, 0, y)
		dst = dst[1:]
		at += dx
	}
	n := 0
	if at < last<<16 {
		n = min((last<<16-at+dx-1)/dx, len(dst))
	}
	for i := n; i < len(dst); i++ {
		dst[i] = p.spreadAt(colors, last, y)
	}
	dst = dst[:n]
	have := -1
	var a, b uint32
	if colors != nil {
		row := unsafe.Pointer(unsafe.StringData(p.Pix[y*p.W:][:p.W]))
		for i := range dst {
			if x := at >> 16; x != have {
				have = x
				two := (*[2]uint8)(unsafe.Add(row, x))
				a = colors[two[0]]
				b = colors[two[1]] - a
			}
			dst[i] = (a + (b*uint32(at>>11&31))>>5) & 0x07E0F81F
			at += dx
		}
		return
	}
	for i := range dst {
		if x := at >> 16; x != have {
			have = x
			a = p.spreadAt(colors, x, y)
			b = p.spreadAt(colors, x+1, y) - a
		}
		dst[i] = (a + (b*uint32(at>>11&31))>>5) & 0x07E0F81F
		at += dx
	}
}

// spreadAt is the colour at x, y, from colors if p has a palette.
func (p *Picture) spreadAt(colors *[256]uint32, x, y int) uint32 {
	if colors != nil {
		return colors[p.Pix[y*p.W+x]]
	}
	return spread(p.pixel(x, y))
}

// palettes are the last ones used, with spread colours and a tint over them.
// Flash and other slow memory would hold up each pixel. There are a few, because
// a widget that is painted in strips comes back to each of its pictures.
var (
	palettes    [4]tintedPalette
	nextPalette int
)

type tintedPalette struct {
	of     string
	over   uint32
	tint   uint32
	colors [256]uint32
}

// colors returns p's palette with the spread colour over on top, tint of 32
// parts strong.
func (p *Picture) colors(over, tint uint32) *[256]uint32 {
	for i := range len(palettes) { // range palettes would copy them all
		q := &palettes[i]
		if q.tint == tint && q.over == over && len(q.of) == len(p.Palette) && unsafe.StringData(q.of) == unsafe.StringData(p.Palette) {
			return &q.colors
		}
	}
	q := &palettes[nextPalette]
	nextPalette = (nextPalette + 1) % len(palettes)
	q.of, q.over, q.tint = p.Palette, over, tint
	for i := range len(p.Palette) / 2 {
		col := spread(uint16(p.Palette[2*i]) | uint16(p.Palette[2*i+1])<<8)
		q.colors[i] = (col + ((over-col)*tint)>>5) & 0x07E0F81F
	}
	return &q.colors
}

// scaledAlpha is PictureScaled for pictures that let something shine through.
func (c *Canvas) scaledAlpha(r, see Rect, p *Picture) {
	dx, dy := p.W<<16/r.W(), p.H<<16/r.H()
	for y := see.Y0; y < see.Y1; y++ {
		sy := min(max((y-r.Y0)*dy+dy/2-1<<15, 0), (p.H-1)<<16)
		y0, fy := sy>>16, uint32(sy>>11&31)
		y1 := min(y0+1, p.H-1)
		row := c.Pix[y*c.W+see.X0 : y*c.W+see.X1]
		at := (see.X0-r.X0)*dx + dx/2 - 1<<15
		for i := range row {
			sx := min(max(at, 0), (p.W-1)<<16)
			at += dx
			x0, fx := sx>>16, uint32(sx>>11&31)
			x1 := min(x0+1, p.W-1)
			col := blend(p.pixel(x0, y0), spread(p.pixel(x1, y0)), fx)
			if fy > 0 {
				below := blend(p.pixel(x0, y1), spread(p.pixel(x1, y1)), fx)
				col = blend(col, spread(below), fy)
			}
			row[i] = blend(row[i], spread(col), p.alpha(x0, y0))
		}
	}
}

// row draws part of row y of p, from x on.
func (p *Picture) row(dst []uint16, x, y int, over, tint uint32) {
	if p.Palette != "" {
		from := p.Pix[y*p.W+x:][:len(dst)]
		if p.Opaque() {
			colorRow(dst, from, p.colors(over, tint))
			return
		}
		for i := range dst {
			n := 2 * int(from[i])
			col := uint16(p.Palette[n]) | uint16(p.Palette[n+1])<<8
			dst[i] = blend(dst[i], spread(col), p.alpha(x+i, y))
		}
		return
	}
	from := p.Pix[2*(y*p.W+x):][:2*len(dst)]
	if p.Opaque() {
		// All chips that TinyGo runs on have the low byte first too.
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&dst[0])), len(from)), from)
		return
	}
	alpha := p.Alpha[y*((p.W+1)/2):]
	for i := range dst {
		switch a := alpha[x>>1] >> (4 * (1 - x&1)) & 15; a {
		case 0:
		case 15:
			dst[i] = uint16(from[2*i]) | uint16(from[2*i+1])<<8
		default:
			dst[i] = blend(dst[i], spread(uint16(from[2*i])|uint16(from[2*i+1])<<8), uint32(coverage[a]))
		}
		x++
	}
}

// colorRow writes the colours with the numbers in from.
func colorRow(dst []uint16, from string, colors *[256]uint32) {
	i := 0
	if len(dst) > 0 && uintptr(unsafe.Pointer(&dst[0]))&2 != 0 {
		m := colors[from[0]]
		dst[0] = uint16(m | m>>16)
		i = 1
	}
	if n := (len(dst) - i) / 4; n > 0 {
		p, q := unsafe.Pointer(&dst[i]), unsafe.Pointer(unsafe.StringData(from[i:]))
		i += 4 * n
		for i := range n {
			k := (*[4]uint8)(unsafe.Add(q, 4*i))
			a, b := colors[k[0]], colors[k[1]]
			w := (*[2]uint32)(unsafe.Add(p, 8*i))
			w[0] = (a|a>>16)&0xFFFF | b&0xFFFF0000 | b<<16
			a, b = colors[k[2]], colors[k[3]]
			w[1] = (a|a>>16)&0xFFFF | b&0xFFFF0000 | b<<16
		}
	}
	for ; i < len(dst); i++ {
		m := colors[from[i]]
		dst[i] = uint16(m | m>>16)
	}
}

// on is pixel x, y of p on top of another, with part of its strength: 0 to 32.
func (p *Picture) on(under uint16, x, y int, a uint8, over, tint uint32) uint16 {
	return blend(under, spread(blend(p.pixel(x, y), over, tint)), uint32(a)*p.alpha(x, y)>>5)
}
