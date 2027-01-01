package tinywidget

import (
	"time"

	"github.com/tinywidget/tinywidget/paint"
)

// page is a tree of widgets that fills the screen, or a dialog above another
// page.
type page struct {
	layer
	root  Widget
	level int   // how many are below it
	shown bool  // some of it can be seen
	at    place // the widget for the keyboard and buttons
	up    bool  // it came from the bottom
	modal bool  // a dialog: what is below shows through, darker

	below paint.Image // for a dialog: the picture of what is below it
	stale bool        // that has to be painted afresh
}

func (l *layer) shown() bool { return l.page == nil || l.page.shown }

// slideDuration is how long a page takes to come or go, in seconds.
const slideDuration = 0.25

// slide moves a page in from the right, or out again. The page is painted
// once, in a layer, and then only copied.
type slide struct {
	page    *page // nil if nothing moves
	img     paint.Image
	out     bool
	t       float32 // seconds since it began
	at      int     // where the page's left side is, or its top
	up      bool    // it comes from the bottom
	arrived int     // frames since it is where it is going
}

// Push shows w on top of the present page. Pop goes back.
func (a *App) Push(w Widget) { a.push(w, false) }

// PushUp is Push for a page that comes up from the bottom, and goes back there
// with Pop: Flutter's fullscreenDialog.
func (a *App) PushUp(w Widget) { a.push(w, true) }

func (a *App) push(w Widget, up bool) {
	a.leavePage()
	p := a.addPage(w, false)
	p.up = up
	if a.bands != nil { // no layer to slide
		a.screen.mark(a.screen.bounds)
		return
	}
	a.slide = slide{page: p, up: up}
	a.slide.at = a.slide.way(a)
	a.updateShown()
}

// Pop goes back to the page before, or closes the dialog. On the first page it
// does nothing.
func (a *App) Pop() {
	n := len(a.pages) - 1
	if n == 0 {
		return
	}
	a.leavePage()
	p := a.pages[n]
	a.pages[n] = nil
	a.pages = a.pages[:n]
	if p.modal || a.bands != nil {
		a.dropPage(p)
		a.screen.mark(a.screen.bounds)
	} else {
		a.slide = slide{page: p, out: true, up: p.up}
	}
	a.updateShown()
}

// PopTo goes back until the page with the root w is on top. It does nothing
// if there is no such page below.
func (a *App) PopTo(w Widget) {
	at := -1
	for i, p := range a.pages[:len(a.pages)-1] {
		if p.root == w {
			at = i
		}
	}
	if at < 0 {
		return
	}
	for a.pages[len(a.pages)-1].modal {
		a.Pop()
	}
	n := len(a.pages) - 1
	if n <= at {
		return
	}
	// The top page slides away. Those between go unseen.
	a.leavePage()
	top := a.pages[n]
	for _, p := range a.pages[at+1 : n] {
		a.dropPage(p)
	}
	clear(a.pages[at+2:])
	a.pages = append(a.pages[:at+1], top)
	a.Pop()
}

// CanPop reports whether there is a page or dialog that Pop would close.
func (a *App) CanPop() bool { return len(a.pages) > 1 }

// ShowDialog shows w, usually an *AlertDialog, above the present page until
// Pop. A tap next to it closes it too, unless it is Persistent.
func (a *App) ShowDialog(w Widget) {
	a.leavePage()
	a.addPage(&dialogHost{Child: w}, true)
	a.updateShown()
	a.screen.mark(a.screen.bounds)
}

// leavePage gets the top page ready for losing its place.
func (a *App) leavePage() {
	a.finger.cancel()
	a.Unfocus()
	a.endSlide()
}

func (a *App) addPage(root Widget, modal bool) *page {
	p := &page{root: root, level: len(a.pages), modal: modal, stale: true}
	p.layer = layer{page: p, theme: &a.theme, bounds: a.screen.bounds, needsLayout: true}
	a.pages = append(a.pages, p)
	mount(a, &p.layer, nil, root)
	a.updateShown()
	return p
}

func (a *App) dropPage(p *page) {
	unmount(p.root)
	clear(a.order[:cap(a.order)]) // or its widgets would stay in memory
	clear(a.some[:cap(a.some)])
	a.freeLayer(p.below.Pix)
	p.below = paint.Image{}
}

// updateShown finds the pages that can be seen now.
func (a *App) updateShown() {
	for _, p := range a.shown {
		p.shown = false
	}
	clear(a.shown) // don't keep the ones that are gone
	a.shown = a.shown[:0]
	from := len(a.pages) - 1
	if a.slide.page != nil && !a.slide.out {
		from-- // the page that it covers
	}
	for from > 0 && a.pages[from].modal {
		from--
	}
	a.shown = append(a.shown, a.pages[max(from, 0):]...)
	if a.slide.page != nil && a.slide.out {
		a.shown = append(a.shown, a.slide.page)
	}
	for _, p := range a.shown {
		p.shown = true
	}
}

// endSlide puts the moving page where it is going.
func (a *App) endSlide() {
	s := a.slide
	if s.page == nil {
		return
	}
	a.freeLayer(s.img.Pix)
	a.slide = slide{}
	if s.out {
		a.dropPage(s.page)
	}
	if s.arrived == 0 {
		a.screen.mark(a.screen.bounds)
	}
	a.updateShown()
}

// way is how far the page has to go.
func (s *slide) way(a *App) int {
	if s.up {
		return a.screen.bounds.Y1
	}
	return a.screen.bounds.X1
}

// shift is where the page's top left corner is.
func (s *slide) shift() paint.Point {
	if s.up {
		return paint.Point{Y: s.at}
	}
	return paint.Point{X: s.at}
}

func (s *slide) tick(a *App, dt float32) {
	if s.page == nil {
		return
	}
	w := s.way(a)
	switch s.arrived {
	case 1:
		// The last frame is in one framebuffer only. While the layer is still
		// there, putting it in the other one is cheap.
		s.arrived = 2
		if a.screen.damage.n == 0 {
			a.screen.mark(paint.Rect{X1: 1, Y1: 1})
		}
		return
	case 2:
		a.endSlide()
		return
	}
	if s.img.Pix == nil {
		s.img = a.newImage()
		if s.img.Pix == nil {
			return
		}
		a.render(s.img, s.page, a.screen.bounds)
		s.page.damage = region{}
		dt = 0 // that took a while; begin at the beginning
	}
	s.t += dt
	left := max(1-s.t/slideDuration, 0) // slow down towards the end
	x := int(float32(w) * left * left)
	if s.out {
		x = w - x
	}
	r := a.screen.bounds
	if s.up {
		r.Y0 = min(x, s.at)
	} else {
		r.X0 = min(x, s.at)
	}
	a.screen.mark(r)
	s.at = x
	if left == 0 {
		s.arrived = 1
	}
}

// newImage is a layer as big as the screen.
func (a *App) newImage() paint.Image {
	w, h := a.screen.bounds.X1, a.screen.bounds.Y1
	return paint.Image{Pix: a.newLayer(w, h), W: w, H: h}
}

// render paints part of a page into an image.
func (a *App) render(img paint.Image, p *page, r paint.Rect) {
	a.canvas = paint.NewCanvas(img.Pix, img.W, img.H)
	a.shift = paint.Point{}
	a.paintPage(p, r)
	a.blit.Flush(img, r)
	a.Stats.LayerPixels += r.Area()
}

// renderBelow paints part of what is below a dialog.
func (a *App) renderBelow(p *page, r paint.Rect) {
	a.canvas = paint.NewCanvas(p.below.Pix, p.below.W, p.below.H)
	a.shift = paint.Point{}
	a.paintPage(a.pages[p.level-1], r)
	a.canvas.Clip, a.canvas.Origin = r, paint.Point{}
	a.canvas.Shade(r)
	a.blit.Flush(p.below, r)
	a.Stats.LayerPixels += r.Area()
}

// collect turns what changed in the pages into what changes on the screen.
func (a *App) collect() {
	for i, p := range a.shown {
		if p.modal && p.stale && a.bands == nil {
			p.stale = false
			if p.below.Pix == nil {
				p.below = a.newImage()
			}
			if p.below.Pix == nil {
				return
			}
			a.renderBelow(p, a.screen.bounds)
			a.screen.mark(a.screen.bounds)
		}
		damage := p.damage
		p.damage = region{}
		for _, r := range damage.rects() {
			switch {
			case p == a.slide.page:
				if a.slide.img.Pix != nil {
					a.render(a.slide.img, p, r)
				}
				a.screen.mark(r.Add(a.slide.shift()))
			default:
				// Dialogs above it have a picture of it.
				for _, q := range a.shown[i+1:] {
					if q.modal && !q.stale && a.bands == nil {
						a.renderBelow(q, r)
					}
				}
				a.screen.mark(r)
			}
		}
	}
}

// paintPages paints the part of the screen in clip that shows pages.
func (a *App) paintPages(clip paint.Rect) {
	s := &a.slide
	if clip.Empty() {
		return
	}
	top := a.pages[len(a.pages)-1]
	if s.page == nil {
		a.paintPage(top, clip)
		return
	}
	if !s.out {
		top = a.pages[len(a.pages)-2]
	}
	under, over := clip, clip
	if s.up {
		under.Y1, over.Y0 = min(under.Y1, s.at), max(over.Y0, s.at)
	} else {
		under.X1, over.X0 = min(under.X1, s.at), max(over.X0, s.at)
	}
	if !under.Empty() {
		a.paintPage(top, under)
	}
	if !over.Empty() && s.img.Pix != nil {
		a.copyTo(over, s.img, over.Add(paint.Point{X: -s.shift().X, Y: -s.shift().Y}))
	}
}

// paintPage paints part of a page as if nothing were above it.
func (a *App) paintPage(p *page, clip paint.Rect) {
	if p.modal && p.below.Pix != nil {
		a.copyTo(clip, p.below, clip)
	} else if p.modal && a.bands != nil && !clip.Empty() {
		a.paintPage(a.pages[p.level-1], clip)
		a.canvas.Clip, a.canvas.Origin = clip.Add(a.shift), a.shift
		a.canvas.Shade(clip)
	} else if o := p.root.Base().opaquer; o == nil || !o.Opaque() {
		if r := uncovered(p.root, clip, clip); !r.Empty() {
			a.canvas.Clip, a.canvas.Origin = r.Add(a.shift), a.shift
			a.canvas.Fill(r, p.theme.Colors.Surface)
		}
	}
	a.paint(p.root, clip)
}

// copyTo copies from an image to the canvas.
func (a *App) copyTo(to paint.Rect, img paint.Image, from paint.Rect) {
	dst := paint.Image{Pix: a.canvas.Pix, W: a.canvas.W, H: a.canvas.H}
	if err := a.blit.Copy(dst, to.X0, to.Y0, img, from); err != nil {
		a.fail(err)
	}
}

// dialogHost puts a dialog in the middle of the screen, above the keyboard.
type dialogHost struct {
	Node
	Child Widget
}

func (d *dialogHost) ChildCount() int    { return 1 }
func (d *dialogHost) ChildAt(int) Widget { return d.Child }

func (d *dialogHost) Layout(c Constraints) Size {
	margin := 8 * d.Theme().Grid
	h := c.MaxH - d.app.inset
	s := LayoutChild(d.Child, Constraints{0, c.MaxW - 2*margin, 0, h - margin})
	PlaceChild(d.Child, (c.MaxW-s.W)/2, (h-s.H)/2)
	return Size{c.MaxW, c.MaxH}
}

// Pointer closes the dialog after a tap next to it.
func (d *dialogHost) Pointer(e PointerEvent) {
	if a, ok := d.Child.(*AlertDialog); ok && a.Persistent {
		return
	}
	if e.Kind == PointerUp {
		d.app.Pop()
	}
}

// AlertDialog is a box with a question or a message, for App.ShowDialog.
type AlertDialog struct {
	Node
	Title   string
	Text    string
	Content Widget   // below the text, if set
	Actions []Widget // usually TextButtons, on the right at the bottom
	// Persistent dialogs stay when someone taps next to them.
	Persistent bool

	body    Padding
	column  Column
	actions actionBar
	text    Text
}

func (d *AlertDialog) Mount() {
	d.column = Column{MainAxisSize: MainAxisMin, CrossAxisAlignment: CrossAxisStretch}
	col := &d.column
	if d.Title != "" {
		col.Children = append(col.Children, &Text{Data: d.Title, Style: TitleLarge})
	}
	if d.Text != "" {
		d.text.Data = d.Text
		col.Children = append(col.Children, &d.text)
	}
	if d.Content != nil {
		col.Children = append(col.Children, d.Content)
	}
	if len(d.Actions) > 0 {
		col.Children = append(col.Children, &d.actions)
		d.actions.Children = d.Actions
	}
	d.body = Padding{Child: col}
}

func (d *AlertDialog) ChildCount() int      { return 1 }
func (d *AlertDialog) ChildAt(int) Widget   { return &d.body }
func (d *AlertDialog) Pointer(PointerEvent) {} // so that taps don't reach the host

func (d *AlertDialog) Layout(c Constraints) Size {
	th := d.Theme()
	d.text.Color = th.Colors.OnSurfaceVariant
	d.column.Spacing, d.body.Padding = 5*th.Grid, All(th.DialogPad)
	return layoutOnly(&d.body, c)
}

func (d *AlertDialog) Paint(c *paint.Canvas) {
	c.RRect(paint.XYWH(0, 0, d.size.W, d.size.H), d.Theme().DialogRadius, d.Theme().Colors.Dialog)
}

// actionBar puts a dialog's buttons next to each other on the right, or on top
// of each other if there is no room for that.
type actionBar struct {
	Node
	Children []Widget
}

func (b *actionBar) ChildCount() int      { return len(b.Children) }
func (b *actionBar) ChildAt(i int) Widget { return b.Children[i] }

func (b *actionBar) Layout(c Constraints) Size {
	var row, column Size
	for _, w := range b.Children {
		s := LayoutChild(w, Constraints{0, c.MaxW, 0, Inf})
		row = Size{row.W + s.W, max(row.H, s.H)}
		column = Size{max(column.W, s.W), column.H + s.H}
	}
	size, stacked := row, row.W > c.MaxW
	if stacked {
		size = column
	}
	size.W = max(size.W, c.MinW)
	x, y := size.W-row.W, 0
	for _, w := range b.Children {
		s := w.Base().size
		if stacked {
			PlaceChild(w, size.W-s.W, y)
			y += s.H
		} else {
			PlaceChild(w, x, (row.H-s.H)/2)
			x += s.W
		}
	}
	return size
}

// snackBar is a short message at the bottom of the screen.
type snackBar struct {
	text  string
	until time.Time
	new   bool
	at    paint.Rect
}

const snackTime = 4 * time.Second

// ShowSnackBar shows a line of text at the bottom of the screen for a few
// seconds.
func (a *App) ShowSnackBar(text string) {
	a.snack.text, a.snack.new = text, true
}

func (s *snackBar) tick(a *App, now time.Time) {
	if s.new {
		s.new = false
		s.until = now.Add(snackTime)
		a.screen.mark(s.at)
		s.at = paint.Rect{}
	} else if s.text != "" && now.After(s.until) {
		a.screen.mark(s.at)
		*s = snackBar{}
	}
	if s.text == "" {
		return
	}
	// Stay above the keyboard.
	g := a.theme.Grid
	bottom := a.screen.bounds.Y1 - a.inset - 4*g
	at := paint.Rect{X0: 4 * g, Y0: bottom - 15*g, X1: a.screen.bounds.X1 - 4*g, Y1: bottom}
	if at != s.at {
		a.screen.mark(s.at)
		a.screen.mark(at)
		s.at = at
	}
}

func (s *snackBar) draw(a *App, clip paint.Rect) {
	if s.at.Intersect(clip).Empty() {
		return
	}
	c := &a.canvas
	c.Clip, c.Origin = clip.Add(a.shift), a.shift
	t := &a.theme
	c.RRect(s.at, 2*t.Grid, t.Colors.InverseSurface)
	f := t.Fonts[BodySmall]
	oneLine(c, f, s.at.X0+5*t.Grid, (s.at.Y0+s.at.Y1-f.Height())/2, s.at.W()-10*t.Grid, s.text, t.Colors.OnInverseSurface)
}
