package paint

import "unsafe"

// Picture is a picture in many colours. Its pixels are strings so that they
// can stay in flash.
type Picture struct {
	W, H int
	// Pix has two bytes for each pixel, RGB565 with the low byte first, row
	// after row.
	Pix string
	// Alpha says how much of each pixel covers what is behind it, from 0 for
	// nothing to 15 for all. It has 4 bits for each pixel, the left one of two
	// in the high half, and every row starts on a whole byte. A picture without
	// Alpha is opaque.
	Alpha string
}

// Opaque reports whether nothing shines through p.
func (p *Picture) Opaque() bool { return p.Alpha == "" }

// Picture draws p with its top left at x, y.
func (c *Canvas) Picture(p *Picture, x, y int) { c.PictureIn(XYWH(x, y, p.W, p.H), p, 0) }

// PictureIn draws p in the middle of r, which cuts off what is bigger. With a
// radius, what can be seen of p gets rounded corners.
func (c *Canvas) PictureIn(r Rect, p *Picture, radius int) {
	if len(p.Pix) < 2*p.W*p.H || !p.Opaque() && len(p.Alpha) < (p.W+1)/2*p.H {
		panic("paint: a Picture has fewer pixels than its size says")
	}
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
				row[x0] = p.on(row[x0], x0-x, yy-y, m[x0-box.X0])
			}
			for ; x1 > x0 && x1 > box.X1-radius; x1-- {
				row[x1-1] = p.on(row[x1-1], x1-1-x, yy-y, m[box.X1-x1])
			}
		}
		if x0 < x1 {
			p.row(row[x0:x1], x0-x, yy-y)
		}
	}
}

// row draws part of row y of p, from x on.
func (p *Picture) row(dst []uint16, x, y int) {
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

// on is pixel x, y of p on top of another, with part of its strength: 0 to 32.
func (p *Picture) on(under uint16, x, y int, a uint8) uint16 {
	n := uint32(a)
	if !p.Opaque() {
		n = n * uint32(coverage[p.Alpha[y*((p.W+1)/2)+x>>1]>>(4*(1-x&1))&15]) >> 5
	}
	i := 2 * (y*p.W + x)
	return blend(under, spread(uint16(p.Pix[i])|uint16(p.Pix[i+1])<<8), n)
}
