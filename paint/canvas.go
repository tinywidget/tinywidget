// Package paint draws rectangles, rounded rectangles and text into RGB565
// pixels. It has no hardware code and allocates nothing while drawing, except
// for a corner radius that it hasn't seen for a while.
package paint

import (
	"slices"
	"sync"
	"unsafe"

	"github.com/tinywidget/tinywidget/meter"
)

// Color is an RGB565 pixel, and how much shines through it. The zero Color means "not set", so a widget can
// tell black from a colour nobody chose. Drawing with it draws nothing.
type Color uint32

const (
	isSet = 1 << 31
	// Bits 16 to 21 say how much shines through, from 0 for a solid colour
	// to 32 for one that can't be seen.
	clearShift = 16
	clearMask  = 63 << clearShift
)

// RGB makes a colour from 8-bit channels.
func RGB(r, g, b uint8) Color {
	return isSet | Color(r>>3)<<11 | Color(g>>2)<<5 | Color(b>>3)
}

// Hex makes a colour from a number such as 0x6750A4.
func Hex(rgb uint32) Color { return RGB(uint8(rgb>>16), uint8(rgb>>8), uint8(rgb)) }

// Set reports whether c is a colour at all.
func (c Color) Set() bool { return c&isSet != 0 }

// WithOpacity lets what is behind the colour shine through: 100 percent is
// solid, 0 can't be seen.
func (c Color) WithOpacity(percent int) Color {
	if !c.Set() {
		return c
	}
	percent = min(max(percent, 0), 100)
	return c&^clearMask | Color((100-percent)*32+50)/100<<clearShift
}

// Solid reports whether c is a colour that hides what is behind it.
func (c Color) Solid() bool { return c.Set() && c&clearMask == 0 }

// Pixel is the colour as the display wants it.
func (c Color) Pixel() uint16 { return uint16(c) }

// Or returns c, or other if c is not set.
func (c Color) Or(other Color) Color {
	if c.Set() {
		return c
	}
	return other
}

// Mix blends from c (t = 0) to other (t = 32), both taken as solid.
func (c Color) Mix(other Color, t int) Color {
	return isSet | Color(blend(c.Pixel(), spread(other.Pixel()), uint32(t)))
}

// Lerp is the colour between c (t = 0) and other (t = 1), also in how much
// shines through. Next to a colour that isn't set, there is nothing between.
func (c Color) Lerp(other Color, t float32) Color {
	if t <= 0 {
		return c
	}
	if t >= 1 || !c.Set() || !other.Set() {
		return other
	}
	n := Color(t*32 + 0.5)
	clear := (c&clearMask>>clearShift*(32-n) + other&clearMask>>clearShift*n + 16) / 32
	return c.Mix(other, int(n)) | clear<<clearShift
}

// spread moves green to the upper half of 32 bits, which leaves room above
// each channel to multiply all three at once.
func spread(p uint16) uint32 { return (uint32(p) | uint32(p)<<16) & 0x07E0F81F }

// blend mixes a colour that has been spread over a pixel; a is 0 to 32.
func blend(under uint16, over, a uint32) uint16 {
	u := spread(under)
	m := (u + ((over-u)*a)>>5) & 0x07E0F81F
	return uint16(m | m>>16)
}

// ink is a colour made ready for drawing.
type ink struct {
	p       uint16
	over    uint32
	opacity uint32 // 0 to 32
}

func (c Color) ink() ink {
	return ink{c.Pixel(), spread(c.Pixel()), 32 - uint32(c&clearMask>>clearShift)}
}

// on is the ink on top of a pixel that it covers in part; a is 0 to 32.
func (k *ink) on(under uint16, a uint8) uint16 {
	n := uint32(a)
	if k.opacity != 32 {
		n = n * k.opacity >> 5
	}
	switch n {
	case 0:
		return under
	case 32:
		return k.p
	}
	return blend(under, k.over, n)
}

// Point is a position in pixels, x to the right and y down.
type Point struct{ X, Y int }

// Rect covers X0 <= x < X1 and Y0 <= y < Y1.
type Rect struct{ X0, Y0, X1, Y1 int }

// XYWH makes a rectangle from its top left corner and its size.
func XYWH(x, y, w, h int) Rect { return Rect{x, y, x + w, y + h} }

func (r Rect) W() int      { return r.X1 - r.X0 }
func (r Rect) H() int      { return r.Y1 - r.Y0 }
func (r Rect) Empty() bool { return r.X0 >= r.X1 || r.Y0 >= r.Y1 }
func (r Rect) Area() int   { return r.W() * r.H() }

func (r Rect) Contains(p Point) bool {
	return p.X >= r.X0 && p.X < r.X1 && p.Y >= r.Y0 && p.Y < r.Y1
}

// Covers reports whether all of s is inside r.
func (r Rect) Covers(s Rect) bool {
	return s.X0 >= r.X0 && s.X1 <= r.X1 && s.Y0 >= r.Y0 && s.Y1 <= r.Y1
}

// Intersect is the part both have in common. It may be empty.
func (r Rect) Intersect(s Rect) Rect {
	return Rect{max(r.X0, s.X0), max(r.Y0, s.Y0), min(r.X1, s.X1), min(r.Y1, s.Y1)}
}

// Union is the smallest rectangle around both.
func (r Rect) Union(s Rect) Rect {
	return Rect{min(r.X0, s.X0), min(r.Y0, s.Y0), max(r.X1, s.X1), max(r.Y1, s.Y1)}
}

// Minus is the part of r outside s, in up to four pieces. The rest are empty.
func (r Rect) Minus(s Rect) [4]Rect {
	in := r.Intersect(s)
	if in.Empty() {
		return [4]Rect{r}
	}
	return [4]Rect{
		{r.X0, r.Y0, r.X1, in.Y0}, // above, below, left, right
		{r.X0, in.Y1, r.X1, r.Y1},
		{r.X0, in.Y0, in.X0, in.Y1},
		{in.X1, in.Y0, r.X1, in.Y1},
	}
}

// Add moves r by p.
func (r Rect) Add(p Point) Rect { return Rect{r.X0 + p.X, r.Y0 + p.Y, r.X1 + p.X, r.Y1 + p.Y} }

// Image is a block of pixels, row after row.
type Image struct {
	Pix  []uint16
	W, H int
}

// Canvas draws into a block of pixels. Positions given to its methods count
// from Origin, and nothing outside Clip is touched.
type Canvas struct {
	Pix    []uint16
	W, H   int
	Clip   Rect // in pixels of Pix; must lie within it
	Origin Point
}

// NewCanvas returns a canvas for all of pix, which is w pixels wide.
func NewCanvas(pix []uint16, w, h int) Canvas {
	return Canvas{Pix: pix, W: w, H: h, Clip: Rect{0, 0, w, h}}
}

// Sees reports whether something between y0 and y1 would show at all. A big
// widget is often painted a strip at a time, so it pays to skip what isn't in
// it, such as text that would have to be measured first.
func (c *Canvas) Sees(y0, y1 int) bool {
	return y1+c.Origin.Y > c.Clip.Y0 && y0+c.Origin.Y < c.Clip.Y1
}

// Fill paints a rectangle in one colour.
func (c *Canvas) Fill(r Rect, col Color) {
	k := meter.Enter(meter.Fill)
	c.doFill(r, col)
	meter.Leave(k)
}

func (c *Canvas) doFill(r Rect, col Color) {
	r = r.Add(c.Origin).Intersect(c.Clip)
	k := col.ink()
	if r.Empty() || !col.Set() || k.opacity == 0 {
		return
	}
	for y := r.Y0; y < r.Y1; y++ {
		row := c.Pix[y*c.W+r.X0 : y*c.W+r.X1]
		if k.opacity == 32 {
			fillRow(row, k.p, k.p)
		} else {
			blendRow(row, k.over, k.opacity)
		}
	}
}

// fillRow fills row with two colours in turn.
func fillRow(row []uint16, even, odd uint16) {
	if len(row) > 0 && uintptr(unsafe.Pointer(&row[0]))&2 != 0 {
		row[0] = even // two pixels at a time, where they are in one word
		row = row[1:]
		even, odd = odd, even
	}
	n := len(row)
	if n == 0 {
		return
	}
	p, i := unsafe.Pointer(&row[0]), 0
	// All chips that TinyGo runs on have the low byte first.
	two := uint32(even) | uint32(odd)<<16
	for ; i+16 <= n; i += 16 {
		w := (*[8]uint32)(unsafe.Add(p, 2*i))
		w[0], w[1], w[2], w[3], w[4], w[5], w[6], w[7] = two, two, two, two, two, two, two, two
	}
	for ; i+2 <= n; i += 2 {
		*(*uint32)(unsafe.Add(p, 2*i)) = two
	}
	if i < n {
		row[i] = even
	}
}

// blendRow is blend for a row and a solid colour, with less to do for each
// pixel.
func blendRow(row []uint16, over, a uint32) {
	keep, add := 32-a, over*a
	if len(row) >= 8 {
		if uintptr(unsafe.Pointer(&row[0]))&2 != 0 {
			row[0] = blend(row[0], over, a)
			row = row[1:]
		}
		k := newPair(over, a)
		n := len(row) / 2
		p := unsafe.Pointer(&row[0])
		for i := range n {
			two := (*uint32)(unsafe.Add(p, 4*i))
			*two = k.on(*two)
		}
		row = row[2*n:]
	}
	for i, under := range row {
		m := (spread(under)*keep + add) >> 5 & 0x07E0F81F
		row[i] = uint16(m | m>>16)
	}
}

// pair blends one colour over two pixels at once. Half of their channels have
// room above them to multiply, and the other half have it when moved down.
type pair struct{ keep, add, moved uint32 }

func newPair(over, a uint32) pair {
	both := over&0xFFFF | over>>16 // the colour as a pixel, its green too
	both |= both << 16
	return pair{32 - a, both & 0x07E0F81F * a, both >> 5 & 0x07C0F83F * a}
}

func (k *pair) on(two uint32) uint32 {
	return (two&0x07E0F81F*k.keep+k.add)>>5&0x07E0F81F | (two>>5&0x07C0F83F*k.keep+k.moved)&0xF81F07E0
}

// Shade darkens a rectangle to half its brightness.
func (c *Canvas) Shade(r Rect) {
	k := meter.Enter(meter.Fill)
	c.doShade(r)
	meter.Leave(k)
}

func (c *Canvas) doShade(r Rect) {
	r = r.Add(c.Origin).Intersect(c.Clip)
	for y := r.Y0; y < r.Y1; y++ {
		row := c.Pix[y*c.W+r.X0 : max(y*c.W+r.X1, y*c.W+r.X0)]
		// Two pixels at a time, where they are in one word.
		if len(row) > 0 && uintptr(unsafe.Pointer(&row[0]))%4 != 0 {
			row[0] = row[0] >> 1 & 0x7BEF
			row = row[1:]
		}
		if len(row)%2 != 0 {
			last := &row[len(row)-1]
			*last = *last >> 1 & 0x7BEF
		}
		if n := len(row) / 2; n > 0 {
			words := unsafe.Slice((*uint32)(unsafe.Pointer(&row[0])), n)
			for i, p := range words {
				words[i] = p >> 1 & 0x7BEF7BEF
			}
		}
	}
}

// RRect paints a rectangle with smooth rounded corners. A radius of more than
// half the shorter side is reduced to that.
func (c *Canvas) RRect(r Rect, radius int, col Color) {
	k := meter.Enter(meter.Fill)
	c.doRRect(r, radius, col)
	meter.Leave(k)
}

func (c *Canvas) doRRect(r Rect, radius int, col Color) {
	radius = min(radius, r.W()/2, r.H()/2)
	if radius <= 0 {
		c.Fill(r, col)
		return
	}
	if !col.Set() || col&clearMask>>clearShift == 32 || r.Add(c.Origin).Intersect(c.Clip).Empty() {
		return
	}
	c.Fill(Rect{r.X0 + radius, r.Y0, r.X1 - radius, r.Y0 + radius}, col)
	c.Fill(Rect{r.X0, r.Y0 + radius, r.X1, r.Y1 - radius}, col)
	c.Fill(Rect{r.X0 + radius, r.Y1 - radius, r.X1 - radius, r.Y1}, col)

	mask := corner(radius)
	k := col.ink()
	at := r.Add(c.Origin)
	for my := range radius {
		for _, y := range [2]int{at.Y0 + my, at.Y1 - 1 - my} {
			if y < c.Clip.Y0 || y >= c.Clip.Y1 {
				continue
			}
			row := c.Pix[y*c.W:][:c.W]
			for mx, a := range mask[my*radius:][:radius] {
				if x := at.X0 + mx; x >= c.Clip.X0 && x < c.Clip.X1 {
					row[x] = k.on(row[x], a)
				}
				if x := at.X1 - 1 - mx; x >= c.Clip.X0 && x < c.Clip.X1 {
					row[x] = k.on(row[x], a)
				}
			}
		}
	}
}

// Mask paints a picture that has one colour and says for each pixel of r how
// much of it that covers, from 0 to 32. The values are step apart in cover,
// starting with the one at first, so that a picture can have several colours.
func (c *Canvas) Mask(r Rect, cover []uint8, step, first int, col Color) {
	k := meter.Enter(meter.Fill)
	c.doMask(r, cover, step, first, col)
	meter.Leave(k)
}

func (c *Canvas) doMask(r Rect, cover []uint8, step, first int, col Color) {
	if !col.Set() {
		return
	}
	k := col.ink()
	at := r.Add(c.Origin)
	in := at.Intersect(c.Clip)
	for y := in.Y0; y < in.Y1; y++ {
		row := c.Pix[y*c.W:][:c.W]
		for x := in.X0; x < in.X1; x++ {
			if a := cover[((y-at.Y0)*at.W()+x-at.X0)*step+first]; a > 0 {
				row[x] = k.on(row[x], a)
			}
		}
	}
}

// corners keeps the coverage of the top left corner, from 0 to 32, for the
// radiuses used last. An app uses only a few different ones, except while one
// grows or shrinks.
var corners []cornerMask

// cornersLock is for programs with several apps, such as tests. The coverage
// itself never changes.
var cornersLock sync.Mutex

// cornerMemory is how many bytes the corners may take. The last two always
// stay, however big they are, for the two edges of an outline.
const cornerMemory = 32 << 10

type cornerMask struct {
	radius int
	a      []uint8
}

func corner(radius int) []uint8 {
	cornersLock.Lock()
	defer cornersLock.Unlock()
	for i := range corners {
		if m := corners[i]; m.radius == radius {
			copy(corners[1:i+1], corners[:i]) // it is the last one used now
			corners[0] = m
			return m.a
		}
	}
	// Count which of 8x8 points in each pixel lie in the circle. Positions
	// are in sixteenths of a pixel, so that the points have whole numbers.
	a := make([]uint8, radius*radius)
	limit := (16 * radius) * (16 * radius)
	for y := range radius {
		for x := range radius {
			n := 0
			for sy := 1; sy < 16; sy += 2 {
				for sx := 1; sx < 16; sx += 2 {
					dx, dy := 16*(radius-x)-sx, 16*(radius-y)-sy
					if dx*dx+dy*dy <= limit {
						n++
					}
				}
			}
			a[y*radius+x] = uint8((n + 1) / 2)
		}
	}
	corners = slices.Insert(corners, 0, cornerMask{radius, a})
	size := 0
	for i, m := range corners {
		if size += len(m.a); i > 1 && size > cornerMemory {
			clear(corners[i:])
			corners = corners[:i]
			break
		}
	}
	return a
}
