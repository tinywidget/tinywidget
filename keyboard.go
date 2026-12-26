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
	pageNumbers // instead of all others
)

// Together the pages before the last one have all of ASCII, since passwords do too.
var keyPages = [...][4]string{
	pageLetters:  {"qwertyuiop", "asdfghjkl", "\x01zxcvbnm\x02", "\x03,\x05 .\x06"},
	pageCapitals: {"QWERTYUIOP", "ASDFGHJKL", "\x01ZXCVBNM\x02", "\x03,\x05 .\x06"},
	pageSymbols:  {"1234567890", "@#$%&-+()/", "\x04*\"':;!?\x02", "\x03,\x05 .\x06"},
	pageMore:     {"~`|^=<>{}_", "[]\\€£¥§°•…", "\x04¡¿«»“”©\x02", "\x03,\x05 .\x06"},
	pageNumbers:  {"123\x02", "456-", "789\x05", ",0.\x06"},
}

// lastRows replace the last row of the letters.
var lastRows = [...]string{
	KeyboardEmail: "\x03@\x05_- .\x06",
	KeyboardURL:   "\x03/\x05:- .\x06",
}

const (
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
	kind    KeyboardType
	keys    []keySpot // of the page
	sizes   [2]int    // the row height and margin that keys goes by
	locked  bool      // capitals stay on
	shifted time.Time // the last tap on Shift
	stale   bool      // the layer shows another page or theme

	up    bool
	slide time.Duration // how far it has come up, in time
	top   int           // of the keyboard on the screen

	key     keySpot // under the finger
	pressed bool
	x, y    int       // of the finger
	repeat  time.Time // when a held Backspace works again
	bubble  paint.Rect

	// The key that buttons have picked is the one at this place, which stays
	// when another page comes up.
	pick paint.Point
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
	k.top = a.screen.bounds.Y1
	k.keys = make([]keySpot, 0, 40)
	k.makeLayer()
	k.paint(paint.Rect{X1: k.img.W, Y1: k.img.H})
}

func (k *keyboard) makeLayer() {
	w, h := k.app.screen.bounds.X1, keysHeight(&k.app.theme.Sizes)
	k.img = paint.Image{W: w, H: h}
	if k.app.bands == nil {
		k.img.Pix = k.app.newLayer(w, h)
	}
	k.stale = true
	k.arrange()
	k.pick = paint.Point{X: w / 2, Y: k.sizes[1] + k.sizes[0]*3/2}
}

// keysHeight is how high the keyboard is: its rows and a margin.
func keysHeight(s *Sizes) int { return 4*s.KeyRowHeight + 2*s.Grid }

// resize makes the keyboard fit a theme with other sizes.
func (k *keyboard) resize() {
	if k.app == nil || k.sizes == [2]int{k.app.theme.KeyRowHeight, k.app.theme.Grid} {
		return
	}
	k.release()
	k.app.screen.mark(k.rect())
	k.app.freeLayer(k.img.Pix)
	k.makeLayer()
	k.top = k.app.screen.bounds.Y1 // where tick moves it from
	if k.up {
		k.app.setInset(k.img.H)
	}
}

func (k *keyboard) show(up bool) {
	k.up = up
	if up {
		if kind := k.app.focus.KeyboardType; kind != k.kind {
			k.release() // that key may be elsewhere now
			k.kind, k.stale = kind, true
			k.arrange()
		}
		k.setPage(k.letters())
		k.app.setInset(k.img.H)
	} else {
		k.release()
		k.app.setInset(0)
	}
}

// letters returns the page to start with: the letters that suit the place of
// the cursor, or the numbers.
func (k *keyboard) letters() keyPageID {
	if k.kind == KeyboardNumber {
		return pageNumbers
	}
	if t := k.app.focus; t != nil && t.TextCapitalization.after(t.Controller.text[:t.Controller.cursor]) {
		return pageCapitals
	}
	return pageLetters
}

// edited is called after the text or the cursor of the field changed.
func (k *keyboard) edited() {
	if k.up && k.app.focus.TextCapitalization != CapitalizeNone && k.page < pageSymbols && !k.locked {
		k.setPage(k.letters())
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
	return paint.Rect{Y0: k.top, X1: k.img.W, Y1: k.top + k.img.H}.Intersect(k.app.screen.bounds)
}

// keyWidth is a key's part of the keyboard's width, in percent. The space bar
// gets what the others leave.
func (k *keyboard) keyWidth(r rune) int {
	switch {
	case k.page == pageNumbers:
		return 25
	case r == ' ':
		return 0
	case r == keyShift, r == keyDelete, r == keyPage, r == keyEnter, r == keyMore:
		return 15
	}
	return 10
}

// arrange works out where the keys of the present page are.
func (k *keyboard) arrange() {
	rowH, margin := k.app.theme.KeyRowHeight, k.app.theme.Grid
	k.sizes = [2]int{rowH, margin}
	k.keys = k.keys[:0]
	for row, keys := range keyPages[k.page] {
		if row == 3 && k.page < pageSymbols && int(k.kind) < len(lastRows) && lastRows[k.kind] != "" {
			keys = lastRows[k.kind]
		}
		total := 0
		for _, r := range keys {
			total += k.keyWidth(r)
		}
		x, col := (100-total)/2, 0
		if row == 3 {
			x = 0
		}
		for _, r := range keys {
			w := k.keyWidth(r)
			if r == ' ' {
				w = 100 - total
			}
			k.keys = append(k.keys, keySpot{row, col, r, paint.Rect{
				X0: x * k.img.W / 100, X1: (x + w) * k.img.W / 100,
				Y0: margin + row*rowH, Y1: margin + (row+1)*rowH,
			}})
			x += w
			col++
		}
	}
}

// find returns the key closest to x, y on the keyboard.
func (k *keyboard) find(x, y int) (best keySpot) {
	row := min(max((y-k.sizes[1])/k.sizes[0], 0), 3)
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
	if k.img.Pix == nil && k.app.bands == nil {
		return
	}
	if k.stale { // everything is due, so one key is not enough
		k.stale = false
		clip = paint.Rect{X1: k.img.W, Y1: k.img.H}
	}
	a := k.app
	if a.bands != nil { // draw does it
		a.screen.mark(clip.Add(paint.Point{Y: k.top}))
		return
	}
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
	t, gap := &k.app.theme, k.app.theme.KeyGap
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
	r := paint.Rect{X0: s.at.X0 + gap, Y0: s.at.Y0 + gap + 1, X1: s.at.X1 - gap, Y1: s.at.Y1 - gap - 1}
	c.RRect(r, 2*t.Grid, back)
	if k.app.input == inputButtons {
		if p := k.picked(); p.row == s.row && p.col == s.col {
			focusRing(c, r, 2*t.Grid, t)
		}
	}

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
		icon = t.Icon(icon)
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
		k.app.edit(KeyBackspace)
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
	top := k.app.screen.bounds.Y1 - int(float32(k.img.H)*(1-left*left)+0.5)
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
	if r := k.rect().Intersect(clip); !r.Empty() && a.bands != nil {
		k.drawDirect(c, r)
	} else if !r.Empty() && k.img.Pix != nil {
		dst := paint.Image{Pix: c.Pix, W: c.W, H: c.H}
		if err := a.blit.Copy(dst, r.X0, r.Y0, k.img, r.Add(paint.Point{Y: -k.top})); err != nil {
			a.fail(err)
		}
	}
	if b := k.bubble; !b.Intersect(clip).Empty() {
		c.Clip, c.Origin = clip.Add(a.shift), a.shift
		col := &a.theme.Colors
		c.RRect(b, 3*a.theme.Grid, col.PrimaryPressed)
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
		w, h := 16*k.app.theme.Grid, 19*k.app.theme.Grid
		x := (s.at.X0+s.at.X1)/2 - w/2
		x = min(max(x, 2), k.img.W-w-2)
		k.bubble = paint.XYWH(x, k.top+s.at.Y0-h, w, h)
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
		g := k.app.theme.Grid
		jump := 12 * g
		if dx, dy := x-k.x, y-k.y; dx*dx+dy*dy > jump*jump {
			k.lift(now)
			k.down(x, y, now)
			return
		}
		k.x, k.y = x, y
		// Stick to a key until the finger is clearly on another.
		at := k.key.at
		if x >= at.X0-3*g/2 && x < at.X1+3*g/2 && y >= at.Y0-5*g/2 && y < at.Y1+5*g/2 {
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
		k.app.edit(KeyBackspace)
	}
}

func (k *keyboard) lift(now time.Time) {
	if !k.pressed {
		return
	}
	r := k.key.r
	k.press(k.key, false)
	k.act(r, now)
}

// act does what a key is for.
func (k *keyboard) act(r rune, now time.Time) {
	if r != keyShift {
		k.shifted = time.Time{}
	}
	switch r {
	case keyShift:
		// Twice in a row keeps the capitals.
		switch twice := now.Sub(k.shifted) < repeatAfter; {
		case k.locked:
			k.setPage(pageLetters)
			now = time.Time{} // a third tap doesn't count for the next two
		case twice:
			k.setPage(pageCapitals)
			k.locked, k.stale = true, true
		case k.page == pageLetters:
			k.setPage(pageCapitals)
		default:
			k.setPage(pageLetters)
		}
		k.shifted = now
	case keyDelete: // it works when the finger lands
	case keyPage:
		if k.page >= pageSymbols {
			k.setPage(k.letters())
		} else {
			k.setPage(pageSymbols)
		}
	case keyMore:
		k.setPage(pageSymbols + pageMore - k.page)
	case keyHide:
		k.app.Unfocus()
	case keyEnter:
		k.app.edit(KeyEnter)
	default:
		k.app.Type(string(r))
		if k.page == pageCapitals && !k.locked {
			k.setPage(k.letters())
		}
	}
}
