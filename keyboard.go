package tinywidget

import (
	"time"

	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/icons"
)

// Each row of a keyboard page is a string with one character for each key.
// These stand for the special keys:
const (
	keyShift  = '\x01'
	keyDelete = '\x02'
	keyPage   = '\x03' // letters or symbols
	keyMore   = '\x04' // the other page of symbols
	keyHide   = '\x05'
	keyEnter  = '\x06'
)

type keyPageID uint8

const (
	pageLetters keyPageID = iota
	pageCapitals
	pageSymbols
	pageMore
)

// Together the pages have all of ASCII, since passwords do too.
var keyPages = [...][4]string{
	pageLetters:  {"qwertyuiop", "asdfghjkl", "\x01zxcvbnm\x02", "\x03,\x05 .\x06"},
	pageCapitals: {"QWERTYUIOP", "ASDFGHJKL", "\x01ZXCVBNM\x02", "\x03,\x05 .\x06"},
	pageSymbols:  {"1234567890", "@#$%&-+()/", "\x04*\"':;!?\x02", "\x03,\x05 .\x06"},
	pageMore:     {"~`|^=<>{}_", "[]\\€£¥§°•…", "\x04¡¿«»“”©\x02", "\x03,\x05 .\x06"},
}

const (
	keyRowH     = 72
	keyMargin   = 4 // around the rows
	keyGap      = 3 // on each side of a key
	keysHeight  = 4*keyRowH + 2*keyMargin
	bubbleW     = 64
	bubbleH     = 76
	slideTime   = 200 * time.Millisecond
	repeatAfter = 400 * time.Millisecond
	repeatEvery = 60 * time.Millisecond
)

// keyboard is the on-screen keyboard. It is painted once for each page, in a
// layer of its own, and copied from there while it slides. Pressing a key
// repaints only that key.
type keyboard struct {
	app *App
	img paint.Image

	page    keyPageID
	keys    []keySpot // of the page
	locked  bool      // capitals stay on
	shifted time.Time
	stale   bool // the layer shows another page or theme

	up    bool
	slide time.Duration // how far it has come up, in time
	top   int           // of the keyboard on the screen

	key     keySpot // under the finger
	pressed bool
	x, y    int       // of the finger
	repeat  time.Time // when a held Backspace works again
	bubble  paint.Rect
}

// keySpot is a key's place: its row, its position there, and what it types.
type keySpot struct {
	row, col int
	r        rune
	at       paint.Rect // on the keyboard
}

// prepare makes the layer, when the first text field appears.
func (k *keyboard) prepare(a *App) {
	if k.app != nil {
		return
	}
	k.app = a
	w := a.screen.bounds.X1
	k.img = paint.Image{Pix: a.newLayer(w, keysHeight), W: w, H: keysHeight}
	k.top = a.screen.bounds.Y1
	k.stale = true
	k.keys = make([]keySpot, 0, 40)
	k.arrange()
	k.paint(paint.Rect{X1: w, Y1: keysHeight})
}

func (k *keyboard) show(up bool) {
	k.up = up
	if up {
		k.setPage(pageLetters)
		k.app.setInset(keysHeight)
	} else {
		k.release()
		k.app.setInset(0)
	}
}

func (k *keyboard) setPage(p keyPageID) {
	if p != k.page {
		k.page, k.stale = p, true
		k.arrange()
	}
	if p != pageCapitals {
		k.locked = false
	}
}

// rect is the keyboard's place on the screen.
func (k *keyboard) rect() paint.Rect {
	return paint.Rect{Y0: k.top, X1: k.img.W, Y1: k.top + keysHeight}.Intersect(k.app.screen.bounds)
}

// keyWidth is a key's part of the keyboard's width, in percent.
func keyWidth(r rune) int {
	switch {
	case r == ' ':
		return 40
	case r == keyShift, r == keyDelete, r == keyPage, r == keyEnter, r == keyMore:
		return 15
	}
	return 10
}

// arrange works out where the keys of the present page are.
func (k *keyboard) arrange() {
	k.keys = k.keys[:0]
	for row, keys := range keyPages[k.page] {
		total := 0
		for _, r := range keys {
			total += keyWidth(r)
		}
		x, col := (100-total)/2, 0
		for _, r := range keys {
			w := keyWidth(r)
			k.keys = append(k.keys, keySpot{row, col, r, paint.Rect{
				X0: x * k.img.W / 100, X1: (x + w) * k.img.W / 100,
				Y0: keyMargin + row*keyRowH, Y1: keyMargin + (row+1)*keyRowH,
			}})
			x += w
			col++
		}
	}
}

// find returns the key closest to x, y on the keyboard.
func (k *keyboard) find(x, y int) (best keySpot) {
	row := min(max((y-keyMargin)/keyRowH, 0), 3)
	far := Inf
	for _, s := range k.keys {
		if d := max(s.at.X0-x, x-s.at.X1+1, 0); s.row == row && d < far {
			best, far = s, d
		}
	}
	return best
}

// paint paints the part of the layer that is in clip, and marks it on the
// screen.
func (k *keyboard) paint(clip paint.Rect) {
	if k.img.Pix == nil {
		return
	}
	if k.stale { // everything is due, so one key is not enough
		k.stale = false
		clip = paint.Rect{X1: k.img.W, Y1: k.img.H}
	}
	a := k.app
	col := &a.theme.Colors
	a.canvas = paint.NewCanvas(k.img.Pix, k.img.W, k.img.H)
	c := &a.canvas
	clip = clip.Intersect(c.Clip)
	c.Clip = clip
	c.Fill(clip, col.SurfaceContainer)
	for _, s := range k.keys {
		// Each key keeps to its own place, or one repainted by itself would
		// look different.
		if c.Clip = s.at.Intersect(clip); !c.Clip.Empty() {
			k.paintKey(c, s)
		}
	}
	a.blit.Flush(k.img, clip)
	a.Stats.LayerPixels += clip.Area()
	a.screen.mark(clip.Add(paint.Point{Y: k.top}))
}

func (k *keyboard) paintKey(c *paint.Canvas, s keySpot) {
	t := k.app.theme
	col := &t.Colors
	back, front := col.Key, col.OnSurface
	special := s.r < ' '
	if special {
		back = col.KeySpecial
	}
	if s.r == keyEnter {
		back, front = col.Primary, col.OnPrimary
	}
	pressed := k.pressed && s.row == k.key.row && s.col == k.key.col
	if pressed {
		back, front = col.PrimaryPressed, col.OnPrimary
	}
	r := paint.Rect{X0: s.at.X0 + keyGap, Y0: s.at.Y0 + keyGap + 1, X1: s.at.X1 - keyGap, Y1: s.at.Y1 - keyGap - 1}
	c.RRect(r, 8, back)

	var icon *paint.Icon
	label := ""
	switch s.r {
	case keyShift:
		icon = icons.Shift
		if k.locked {
			icon = icons.ShiftLock
		}
		if k.page == pageCapitals && !pressed {
			front = col.Primary
		}
	case keyDelete:
		icon = icons.Backspace
	case keyHide:
		icon = icons.ExpandMore
	case keyEnter:
		icon = icons.KeyboardReturn
	case keyPage:
		label = "?123"
		if k.page >= pageSymbols {
			label = "ABC"
		}
	case keyMore:
		label = "=\\<"
		if k.page == pageMore {
			label = "?123"
		}
	case ' ':
		return
	}
	switch {
	case icon != nil:
		c.Icon(icon, (r.X0+r.X1-icon.Size)/2, (r.Y0+r.Y1-icon.Size)/2, front)
	case label != "":
		f := t.Fonts[BodySmall]
		c.Text(f, (r.X0+r.X1-f.Width(label))/2, (r.Y0+r.Y1-f.Height())/2, label, front)
	default:
		f := t.Fonts[BodyMedium]
		c.Rune(f, (r.X0+r.X1-f.RuneWidth(s.r))/2, (r.Y0+r.Y1-f.Height())/2, s.r, front)
	}
}

// tick moves the keyboard and repeats a held key.
func (k *keyboard) tick(now time.Time, dt time.Duration) {
	if k.app == nil {
		return
	}
	if k.pressed && k.key.r == keyDelete && now.After(k.repeat) {
		k.repeat = now.Add(repeatEvery)
		k.app.Press(KeyBackspace)
	}
	if k.stale {
		k.paint(paint.Rect{X1: k.img.W, Y1: k.img.H})
	}

	if k.up {
		k.slide = min(k.slide+dt, slideTime)
	} else {
		k.slide = max(k.slide-dt, 0)
	}
	// Slow down towards the end: 1 - (1-t)^2.
	left := float32(slideTime-k.slide) / float32(slideTime)
	top := k.app.screen.bounds.Y1 - int(float32(keysHeight)*(1-left*left)+0.5)
	if top == k.top {
		return
	}
	k.app.screen.mark(paint.Rect{Y0: k.top, X1: k.img.W, Y1: top}) // uncovered, when going down
	k.top = top
	k.app.screen.mark(k.rect())
}

// above returns the part of r that the keyboard doesn't hide.
func (k *keyboard) above(r paint.Rect) paint.Rect {
	if k.app != nil {
		r.Y1 = min(r.Y1, k.top)
	}
	return r
}

// draw copies the keyboard to the screen, within clip, and the bubble with the
// pressed key on top.
func (k *keyboard) draw(c *paint.Canvas, clip paint.Rect) {
	if k.app == nil {
		return
	}
	a := k.app
	if r := k.rect().Intersect(clip); !r.Empty() && k.img.Pix != nil {
		dst := paint.Image{Pix: c.Pix, W: c.W, H: c.H}
		if err := a.blit.Copy(dst, r.X0, r.Y0, k.img, r.Add(paint.Point{Y: -k.top})); err != nil {
			a.fail(err)
		}
	}
	if b := k.bubble; !b.Intersect(clip).Empty() {
		c.Clip, c.Origin = clip, paint.Point{}
		col := &a.theme.Colors
		c.RRect(b, 12, col.PrimaryPressed)
		f := a.theme.Fonts[TitleLarge]
		c.Rune(f, (b.X0+b.X1-f.RuneWidth(k.key.r))/2, (b.Y0+b.Y1-f.Height())/2, k.key.r, col.OnPrimary)
	}
}

// press changes the key that looks pressed.
func (k *keyboard) press(s keySpot, down bool) {
	if k.pressed {
		k.pressed = false
		k.paint(k.key.at)
	}
	k.app.screen.mark(k.bubble)
	k.bubble = paint.Rect{}
	k.key = s
	if !down {
		return
	}
	k.pressed = true
	k.paint(s.at)
	if s.r > ' ' {
		x := (s.at.X0+s.at.X1)/2 - bubbleW/2
		x = min(max(x, 2), k.img.W-bubbleW-2)
		k.bubble = paint.XYWH(x, k.top+s.at.Y0-bubbleH, bubbleW, bubbleH)
		k.app.screen.mark(k.bubble)
	}
}

func (k *keyboard) release() {
	if k.pressed {
		k.press(k.key, false)
	}
}

// pointer handles a finger that landed on the keyboard. A letter is typed
// when the finger lifts, so sliding to another key corrects a miss.
func (k *keyboard) pointer(kind PointerKind, x, y int, now time.Time) {
	y -= k.top
	switch kind {
	case PointerDown:
		k.down(x, y, now)
	case PointerMove:
		if !k.pressed {
			return
		}
		// When typing fast, the next finger lands before the last one lifts.
		// The touchscreen then seems to jump. No finger slides that fast.
		const jump = 48
		if dx, dy := x-k.x, y-k.y; dx*dx+dy*dy > jump*jump {
			k.lift(now)
			k.down(x, y, now)
			return
		}
		k.x, k.y = x, y
		// Stick to a key until the finger is clearly on another.
		at := k.key.at
		if x >= at.X0-6 && x < at.X1+6 && y >= at.Y0-10 && y < at.Y1+10 {
			return
		}
		if s := k.find(x, y); s.r >= ' ' && k.key.r >= ' ' {
			k.press(s, true)
		}
	case PointerUp:
		k.lift(now)
	}
}

func (k *keyboard) down(x, y int, now time.Time) {
	k.x, k.y = x, y
	k.press(k.find(x, y), true)
	if k.key.r == keyDelete {
		k.repeat = now.Add(repeatAfter)
		k.app.Press(KeyBackspace)
	}
}

func (k *keyboard) lift(now time.Time) {
	if !k.pressed {
		return
	}
	r := k.key.r
	k.press(k.key, false)
	switch r {
	case keyShift:
		// Twice in a row keeps the capitals.
		switch {
		case k.page == pageLetters:
			k.setPage(pageCapitals)
			k.shifted = now
		case !k.locked && now.Sub(k.shifted) < repeatAfter:
			k.locked, k.stale = true, true
		default:
			k.setPage(pageLetters)
		}
	case keyDelete:
	case keyPage:
		if k.page >= pageSymbols {
			k.setPage(pageLetters)
		} else {
			k.setPage(pageSymbols)
		}
	case keyMore:
		k.setPage(pageSymbols + pageMore - k.page)
	case keyHide:
		k.app.Unfocus()
	case keyEnter:
		k.app.Press(KeyEnter)
	default:
		k.app.Type(string(r))
		if k.page == pageCapitals && !k.locked {
			k.setPage(pageLetters)
		}
	}
}
