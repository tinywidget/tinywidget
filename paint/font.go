package paint

import "github.com/tinywidget/tinywidget/meter"

// Font is a set of smooth letters at one size: ASCII, Latin-1 and some
// punctuation. Other characters are drawn as a box. Fonts are made by
// tools/genfont and stay in flash.
//
// The data starts with the ascent and the line height. Then comes an 8-byte
// record for each glyph, in the order of glyphIndex: where its pixels start
// (3 bytes, low first), width, height, x and y from the pen position to its
// top left (signed), and how far the pen moves. The pixels follow, 4 bits
// each, every glyph starting on a whole byte.
type Font struct{ data string }

// NewFont wraps data made by tools/genfont.
func NewFont(data string) *Font { return &Font{data} }

const (
	fontHeader = 2
	glyphSize  = 8

	// Extra are the characters after Latin-1, and Glyphs the number of
	// records: 95 ASCII, 96 Latin-1, the extras and the box.
	Extra  = "–—‘’“”…•€"
	Glyphs = 95 + 96 + 9 + 1
)

func glyphIndex(r rune) int {
	switch {
	case r >= ' ' && r <= '~':
		return int(r - ' ')
	case r >= 0xA0 && r <= 0xFF:
		return 95 + int(r-0xA0)
	}
	i := 95 + 96
	for _, e := range Extra {
		if e == r {
			return i
		}
		i++
	}
	return Glyphs - 1
}

// glyph returns a character's record.
func (f *Font) glyph(r rune) string {
	return f.data[fontHeader+glyphIndex(r)*glyphSize:][:glyphSize]
}

// Ascent is the distance from the top of a line to the baseline.
func (f *Font) Ascent() int { return int(f.data[0]) }

// Height is the height of a line.
func (f *Font) Height() int { return int(f.data[1]) }

// Width is how wide s is on one line.
func (f *Font) Width(s string) int {
	w := 0
	for _, r := range s {
		w += int(f.glyph(r)[7])
	}
	return w
}

// Line splits off as much of s as fits in width, breaking between words if
// possible, and always at a newline. rest is what comes after; the space or
// newline at the break is in neither.
func (f *Font) Line(s string, width int) (line, rest string) {
	w, space := 0, -1
	for i, r := range s {
		if r == '\n' {
			return s[:i], s[i+1:]
		}
		if r == ' ' {
			space = i
		}
		w += int(f.glyph(r)[7])
		if w > width && i > 0 {
			if space >= 0 {
				return s[:space], s[space+1:]
			}
			return s[:i], s[i:]
		}
	}
	return s, ""
}

// Fit returns the longest start of s that is at most width wide.
func (f *Font) Fit(s string, width int) string {
	w := 0
	for i, r := range s {
		if w += int(f.glyph(r)[7]); w > width {
			return s[:i]
		}
	}
	return s
}

// coverage turns a glyph's 0 to 15 into the 0 to 32 that blend takes.
var coverage = [16]uint8{0, 2, 4, 6, 9, 11, 13, 15, 17, 19, 21, 23, 26, 28, 30, 32}

// Text draws s on one line whose top left is at x, y. It returns the x where
// the next character would go.
func (c *Canvas) Text(f *Font, x, y int, s string, col Color) int {
	k := meter.Enter(meter.Text)
	n := c.doText(f, x, y, s, col)
	meter.Leave(k)
	return n
}

func (c *Canvas) doText(f *Font, x, y int, s string, col Color) int {
	if !col.Set() {
		return x + f.Width(s)
	}
	for _, r := range s {
		x = c.Rune(f, x, y, r, col)
	}
	return x
}

// RuneWidth is how wide one character is.
func (f *Font) RuneWidth(r rune) int { return int(f.glyph(r)[7]) }

// Rune is Text for a single character.
func (c *Canvas) Rune(f *Font, x, y int, r rune, col Color) int {
	k := meter.Enter(meter.Text)
	n := c.doRune(f, x, y, r, col)
	meter.Leave(k)
	return n
}

func (c *Canvas) doRune(f *Font, x, y int, r rune, col Color) int {
	k := col.ink()
	bits := f.data[fontHeader+Glyphs*glyphSize:]
	top := y + c.Origin.Y + f.Ascent()
	pen := x + c.Origin.X
	g := f.glyph(r)
	at := int(g[0]) | int(g[1])<<8 | int(g[2])<<16
	w, h := int(g[3]), int(g[4])
	gx, gy := pen+int(int8(g[5])), top+int(int8(g[6]))
	pen += int(g[7])
	// The part of the glyph inside the clip.
	x0, x1 := max(0, c.Clip.X0-gx), min(w, c.Clip.X1-gx)
	y0, y1 := max(0, c.Clip.Y0-gy), min(h, c.Clip.Y1-gy)
	if x0 >= x1 {
		return pen - c.Origin.X
	}
	for yy := y0; yy < y1; yy++ {
		row := c.Pix[(gy+yy)*c.W+gx+x0:][:x1-x0]
		n := at*2 + yy*w + x0
		for i := range row {
			t := bits[n>>1] >> (4 * (1 - n&1)) & 15
			n++
			if t != 0 {
				row[i] = k.on(row[i], coverage[t])
			}
		}
	}
	return pen - c.Origin.X
}

// Icon is a square picture in one colour. See package icons.
type Icon struct {
	Size int    // an even number of pixels
	Bits string // 4 bits of coverage per pixel

	Small *Icon // the same for screens with fewer pixels per inch, or nil
}

// Icon draws an icon with its top left at x, y.
func (c *Canvas) Icon(icon *Icon, x, y int, col Color) {
	k := meter.Enter(meter.Text)
	c.doIcon(icon, x, y, col)
	meter.Leave(k)
}

func (c *Canvas) doIcon(icon *Icon, x, y int, col Color) {
	if !col.Set() {
		return
	}
	k := col.ink()
	r := XYWH(x+c.Origin.X, y+c.Origin.Y, icon.Size, icon.Size)
	see := r.Intersect(c.Clip)
	if see.Empty() {
		return
	}
	for yy := see.Y0; yy < see.Y1; yy++ {
		n := (yy-r.Y0)*icon.Size + see.X0 - r.X0
		row := c.Pix[yy*c.W+see.X0 : yy*c.W+see.X1]
		for i := range row {
			if t := icon.Bits[n>>1] >> (4 * (1 - n&1)) & 15; t != 0 {
				row[i] = k.on(row[i], coverage[t])
			}
			n++
		}
	}
}
