package tinywidget

import "github.com/tinywidget/tinywidget/paint"

// FilledButton is for a screen's main action. It is greyed out while
// OnPressed is nil. Call MarkPaint after changing OnPressed, and MarkLayout
// after changing Label.
type FilledButton struct {
	Node
	Label     string
	OnPressed func()
	press
}

func (b *FilledButton) Layout(c Constraints) Size { return buttonSize(&b.Node, b.Label) }
func (b *FilledButton) Pointer(e PointerEvent)    { b.handle(&b.Node, e, b.OnPressed) }

func (b *FilledButton) CanFocus() bool { return b.OnPressed != nil }
func (b *FilledButton) Key(k Key) bool { return tapKey(k, b.OnPressed) }
func (b *FilledButton) FocusShape() (paint.Rect, int) {
	return b.whole(), b.Theme().ButtonRadius
}

func (b *FilledButton) Paint(c *paint.Canvas) {
	col := &b.Theme().Colors
	back, text := col.Primary, col.OnPrimary
	if b.OnPressed == nil {
		back, text = col.DisabledSurface, col.OnDisabled
	} else if b.pressed {
		back = col.PrimaryPressed
	}
	paintButton(c, &b.Node, b.Label, back, text)
}

// TextButton is for less important actions.
type TextButton struct {
	Node
	Label     string
	OnPressed func()
	press
}

func (b *TextButton) Layout(c Constraints) Size { return buttonSize(&b.Node, b.Label) }
func (b *TextButton) Pointer(e PointerEvent)    { b.handle(&b.Node, e, b.OnPressed) }

func (b *TextButton) CanFocus() bool                { return b.OnPressed != nil }
func (b *TextButton) Key(k Key) bool                { return tapKey(k, b.OnPressed) }
func (b *TextButton) FocusShape() (paint.Rect, int) { return b.whole(), b.Theme().ButtonRadius }

func (b *TextButton) Paint(c *paint.Canvas) {
	col := &b.Theme().Colors
	var back paint.Color
	text := col.Primary
	if b.OnPressed == nil {
		text = col.OnDisabled
	} else if b.pressed {
		back = col.SurfacePressed
	}
	paintButton(c, &b.Node, b.Label, back, text)
}

func buttonSize(n *Node, label string) Size {
	t := n.Theme()
	return Size{t.Fonts[LabelLarge].Width(label) + 2*t.ButtonPad, t.ButtonHeight}
}

func paintButton(c *paint.Canvas, n *Node, label string, back, text paint.Color) {
	t := n.Theme()
	f := t.Fonts[LabelLarge]
	c.RRect(paint.XYWH(0, 0, n.size.W, n.size.H), t.ButtonRadius, back)
	c.Text(f, (n.size.W-f.Width(label))/2, (n.size.H-f.Height())/2, label, text)
}

// press follows a finger on a button. The button is pressed while the finger
// is on it or close by, and lifting it there counts as a tap.
type press struct{ pressed bool }

func (p *press) handle(n *Node, e PointerEvent, tap func()) {
	if tap == nil {
		p.pressed = false
		return
	}
	slop := n.Theme().TouchSlop
	on := paint.Rect{X0: -slop, Y0: -slop, X1: n.size.W + slop, Y1: n.size.H + slop}.Contains(paint.Point{X: e.X, Y: e.Y})
	pressed := on && (e.Kind == PointerDown || e.Kind == PointerMove && p.pressed)
	tapped := p.pressed && on && e.Kind == PointerUp
	if pressed != p.pressed {
		p.pressed = pressed
		n.MarkPaint()
	}
	if tapped {
		tap()
	}
}
