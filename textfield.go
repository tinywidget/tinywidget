package tinywidget

import (
	"time"
	"unicode/utf8"

	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/icons"
)

// TextEditingController holds the text of a TextField and the cursor's place.
type TextEditingController struct {
	text   string
	cursor int // in bytes, always between two characters
	field  *TextField
}

// Text returns the text.
func (c *TextEditingController) Text() string { return c.text }

// SetText replaces the text and puts the cursor at its end.
func (c *TextEditingController) SetText(s string) { c.set(s, len(s)) }

func (c *TextEditingController) set(s string, cursor int) {
	changed := s != c.text
	c.text, c.cursor = s, cursor
	if c.field != nil {
		c.field.edited(changed)
	}
}

func (c *TextEditingController) insert(s string) {
	c.set(c.text[:c.cursor]+s+c.text[c.cursor:], c.cursor+len(s))
}

func (c *TextEditingController) backspace() {
	_, n := utf8.DecodeLastRuneInString(c.text[:c.cursor])
	c.set(c.text[:c.cursor-n]+c.text[c.cursor:], c.cursor-n)
}

// TextField is one line of text to edit. Tapping it brings up the keyboard.
type TextField struct {
	Node
	Controller  *TextEditingController // made by the field if nil
	Label       string
	ObscureText bool // for passwords; adds a button to show the text
	// KeyboardType and TextCapitalization are for the keyboard on the screen.
	KeyboardType       KeyboardType
	TextCapitalization TextCapitalization
	MaxLength          int            // in characters; 0 is no limit
	Error              *Value[string] // shown below the field unless it is ""
	OnChanged          func(string)
	// OnSubmitted is called after the keyboard's Enter key, which puts the
	// keyboard away. Call Focus in it to keep the keyboard.
	OnSubmitted func(string)

	follower[string]
	edits   *TextEditingController // the one that knows this field
	eye     IconButton
	visible bool // an obscured text is shown
	focused bool
	blinkOn bool
	since   time.Time // the last edit, from which the cursor blinks
	scroll  int       // pixels of the text hidden on the left
}

const blinkTime = 530 * time.Millisecond

func (t *TextField) ChildCount() int {
	if t.ObscureText {
		return 1
	}
	return 0
}

func (t *TextField) ChildAt(int) Widget { return &t.eye }

// connect listens to the controller and the error, which may be other ones
// than before.
func (t *TextField) connect() {
	if t.Controller == nil {
		t.Controller = &TextEditingController{}
	}
	if t.edits != t.Controller {
		t.disconnect()
		t.edits, t.Controller.field = t.Controller, t
	}
	t.follow(t.Error, &t.Node, (*Node).MarkLayout)
}

func (t *TextField) disconnect() {
	if t.edits != nil && t.edits.field == t { // else another field has it now
		t.edits.field = nil
	}
	t.edits = nil
}

func (t *TextField) Mount() {
	t.connect()
	t.eye.Icon = icons.Visibility
	t.eye.OnPressed = func() {
		t.visible = !t.visible
		t.colorEye()
		t.showCursor()
		t.MarkPaint()
	}
	t.app.keyboard.prepare(t.app)
}

func (t *TextField) colorEye() {
	t.eye.Color = paint.Color(0)
	if t.visible {
		t.eye.Color = t.Theme().Colors.Primary
	}
}

func (t *TextField) Unmount() {
	if t.app.focus == t {
		t.app.Unfocus()
	}
	t.disconnect()
	t.follow(nil, &t.Node, nil)
}

// Focus lets the user type in this field, and brings up the keyboard on the
// screen unless they use a real one. The field has to be on a page
// already: after Push, not before.
func (t *TextField) Focus() {
	if t.app == nil {
		panic("tinywidget: Focus on a TextField that isn't on a page yet")
	}
	t.app.setFocus(t)
}

func (t *TextField) hasError() bool { return t.Error != nil && t.Error.Get() != "" }

func (t *TextField) Layout(c Constraints) Size {
	t.connect()
	th := t.Theme()
	size := Size{c.MaxW, th.FieldHeight}
	if c.MaxW == Inf {
		size.W = 75 * th.Grid
	}
	if t.ObscureText {
		t.colorEye() // the theme may be another one
		s := LayoutChild(&t.eye, Constraints{0, size.W, 0, th.FieldHeight})
		PlaceChild(&t.eye, size.W-s.W-th.Grid, (th.FieldHeight-s.H)/2)
	}
	if t.hasError() {
		size.H += th.Fonts[BodySmall].Height() + 3*th.Grid/2
	}
	t.size = c.Constrain(size)
	t.showCursor()
	return size
}

// textArea is where the text goes.
func (t *TextField) textArea() paint.Rect {
	th := t.Theme()
	r := paint.Rect{X0: th.FieldPad, X1: t.size.W - th.FieldPad, Y1: th.FieldHeight - 3*th.Grid}
	r.Y0 = r.Y1 - th.Fonts[BodyMedium].Height()
	if t.ObscureText {
		r.X1 -= t.eye.size.W - 2*th.Grid
	}
	return r
}

// width is how wide s is as the field shows it.
func (t *TextField) width(s string) int {
	f := t.Theme().Fonts[BodyMedium]
	if t.ObscureText && !t.visible {
		return utf8.RuneCountInString(s) * f.Width("•")
	}
	return f.Width(s)
}

// cursorRect is where the cursor is drawn.
func (t *TextField) cursorRect() paint.Rect {
	r := t.textArea()
	x := r.X0 + t.width(t.Controller.text[:t.Controller.cursor]) - t.scroll
	return paint.Rect{X0: x, Y0: r.Y0, X1: x + 2, Y1: r.Y1}
}

// showCursor scrolls the text sideways until the cursor can be seen.
func (t *TextField) showCursor() {
	room := t.textArea().W() - 2
	at := t.width(t.Controller.text[:t.Controller.cursor])
	t.scroll = min(t.scroll, at, max(t.width(t.Controller.text)-room, 0))
	t.scroll = max(t.scroll, at-room)
}

// edited is called after the text or the cursor changed.
func (t *TextField) edited(changed bool) {
	t.blinkOn, t.since = true, t.app.last
	if t.focused {
		t.app.keyboard.edited()
	}
	t.showCursor()
	t.MarkPaint()
	if changed && t.OnChanged != nil {
		t.OnChanged(t.Controller.text)
	}
}

// blink turns the cursor on and off.
func (t *TextField) blink(now time.Time) {
	if on := now.Sub(t.since)/blinkTime%2 == 0; on != t.blinkOn {
		t.blinkOn = on
		t.layer.mark(t.cursorRect().Add(paint.Point{X: t.abs.X0, Y: t.abs.Y0}))
	}
}

func (t *TextField) Pointer(e PointerEvent) {
	if e.Kind != PointerUp || e.X < 0 || e.X >= t.size.W || e.Y < 0 || e.Y >= t.size.H {
		return
	}
	// Put the cursor between the two characters closest to the finger.
	x := e.X - t.textArea().X0 + t.scroll
	text, at, w := t.Controller.text, 0, 0
	for at < len(text) {
		_, n := utf8.DecodeRuneInString(text[at:])
		next := t.width(text[at : at+n])
		if w+next/2 >= x {
			break
		}
		w += next
		at += n
	}
	t.app.setFocus(t)
	t.Controller.set(text, at)
}

func (t *TextField) CanFocus() bool { return true }

// Key starts typing in the field. From then on, the app passes keys on.
func (t *TextField) Key(k Key) bool { return tapKey(k, t.Focus) }

// FocusShape is nothing while one types: the field then looks different anyway.
func (t *TextField) FocusShape() (paint.Rect, int) {
	if t.focused {
		return paint.Rect{}, 0
	}
	return paint.XYWH(0, 0, t.size.W, t.Theme().FieldHeight), t.Theme().FieldRadius
}

func (t *TextField) insert(s string) {
	if t.MaxLength > 0 && utf8.RuneCountInString(t.Controller.text)+utf8.RuneCountInString(s) > t.MaxLength {
		return
	}
	t.Controller.insert(s)
}

func (t *TextField) Paint(c *paint.Canvas) {
	th := t.Theme()
	col := &th.Colors
	grid, mark, line := th.Grid, col.OnSurfaceVariant, 1
	if t.focused {
		mark, line = col.Primary, th.Outline
	}
	if t.hasError() {
		mark = col.Error
		c.Text(th.Fonts[BodySmall], th.FieldPad, th.FieldHeight+grid, t.Error.Get(), col.Error)
	}
	// The box has round corners at the top only.
	h := th.FieldHeight
	c.RRect(paint.XYWH(0, 0, t.size.W, h), th.FieldRadius, col.SurfaceContainerHighest)
	c.Fill(paint.Rect{Y0: h - max(min(th.FieldRadius, h/2), 0), X1: t.size.W, Y1: h}, col.SurfaceContainerHighest)
	c.Fill(paint.Rect{Y0: h - line, X1: t.size.W, Y1: h}, mark)

	text := t.Controller.text
	r := t.textArea()
	if text == "" && !t.focused {
		f := th.Fonts[BodyMedium]
		oneLine(c, f, r.X0, (h-f.Height())/2, r.W(), t.Label, col.OnSurfaceVariant)
		return
	}
	oneLine(c, th.Fonts[BodySmall], th.FieldPad, 2*grid, r.W(), t.Label, mark)

	clip := c.Clip
	c.Clip = clip.Intersect(paint.Rect{X0: r.X0 - 1, Y0: r.Y0, X1: r.X1, Y1: r.Y1}.Add(c.Origin))
	if !c.Clip.Empty() {
		f := th.Fonts[BodyMedium]
		if t.ObscureText && !t.visible {
			x := r.X0 - t.scroll
			for range text {
				x = c.Text(f, x, r.Y0, "•", col.OnSurface)
			}
		} else {
			c.Text(f, r.X0-t.scroll, r.Y0, text, col.OnSurface)
		}
		if t.focused && t.blinkOn {
			c.Fill(t.cursorRect(), col.Primary)
		}
	}
	c.Clip = clip
}
