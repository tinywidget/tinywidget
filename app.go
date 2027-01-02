package tinywidget

import (
	"sync"
	"time"

	"github.com/tinywidget/tinywidget/paint"
)

// Display is a screen with a hidden framebuffer to draw in.
type Display interface {
	Size() (w, h int)
	// Sizes returns the set that suits the screen, such as &Regular.
	Sizes() *Sizes
	// Back returns the hidden framebuffer, RGB565, row after row. A display
	// with memory of its own can have just one, and always return that.
	Back() []uint16
	// Show puts the hidden framebuffer on the screen and makes the other one
	// the hidden one. Only the pixels in changed were written since it was
	// hidden. If Show has to wait, it lets other goroutines run.
	Show(changed []paint.Rect) error
}

// Pointer is a touchscreen or a mouse. Read returns where the finger is, and
// may repeat the last answer if it knows nothing new.
type Pointer interface {
	Read() (x, y int, down bool, err error)
}

// App shows a tree of widgets on a display.
type App struct {
	display Display
	blit    Blitter
	bands   BandDisplay  // or nil; then there are no layers
	strips  StripDisplay // or nil
	strip   bool         // painting into one
	pointer Pointer
	theme   Theme // with the sizes filled in

	screen  screen
	pages   []*page // the last one is on top
	shown   []*page // the ones that can be seen, lowest first
	slide   slide
	snack   snackBar
	tickers roster[ticker]
	moving  roster[Ticker]

	buffers [3]buffer // the display's framebuffers, as far as they are known
	views   roster[*viewport]
	spare   [][]uint16 // memory of layers no longer used
	err     error

	canvas paint.Canvas // what is being painted in
	shift  paint.Point  // from the layer being painted to its pixels in canvas
	until  *Node        // if set, paint stops before it
	done   bool         // it did

	// Clock tells the time. Tests can replace it before the first Step.
	Clock func() time.Time
	last  time.Time // of the last Step

	finger   finger
	keyboard keyboard
	inset    int        // pixels at the bottom that the keyboard takes
	focus    *TextField // gets what is typed
	// revealFocus asks to scroll to the field after the next layout.
	revealFocus bool
	input       input    // what the user touched last
	order, some []Widget // to look for widgets in, kept to save memory
	buttons     []hardButton
	inputs      []Input
	mouse       mouse
	touch       touch
	// realKeyboard keeps the one on the screen away.
	realKeyboard bool

	mu     sync.Mutex
	posted []func()
	ran    []func() // the slice to use for posted next

	// Stats count since the start.
	Stats struct {
		Frames        int // frames drawn
		Pixels        int // pixels repainted or copied on the screen
		LayerPixels   int // pixels painted for scroll views
		PointerErrors int
	}
}

// NewApp makes an app that shows root on the whole display, in the Light
// theme. The pointer may be nil.
func NewApp(d Display, p Pointer, root Widget) *App {
	a := &App{display: d, pointer: p, theme: Light, Clock: time.Now}
	a.blit, _ = d.(Blitter)
	a.bands, _ = d.(BandDisplay)
	a.strips, _ = d.(StripDisplay)
	if a.blit == nil {
		a.blit = softBlitter{}
	}
	a.theme.fill(&Light.Colors, d.Sizes())
	w, h := d.Size()
	a.screen.bounds = paint.Rect{X1: w, Y1: h}
	a.screen.mark(a.screen.bounds)
	a.addPage(root, false)
	return a
}

// OnScreen is where w is on the screen, also if it is in a scroll view, which
// may have scrolled it out of sight.
func (a *App) OnScreen(w Widget) paint.Rect { return a.onScreen(w.Base()) }

func (a *App) onScreen(n *Node) paint.Rect {
	for _, v := range a.views.all {
		if v != nil && n.layer == &v.layer {
			return n.abs.Add(paint.Point{X: v.node.abs.X0, Y: v.node.abs.Y0 - v.offset})
		}
	}
	return n.abs
}

// Theme returns the app's theme, with all sizes.
func (a *App) Theme() *Theme { return &a.theme }

// SetTheme changes the look of the whole app. The app copies the theme; call
// this again after a change to it. Colours that it doesn't set are those of
// Light. For a part of the app, use Themed.
func (a *App) SetTheme(t *Theme) {
	a.theme = *t
	a.theme.fill(&Light.Colors, a.display.Sizes())
	for _, p := range a.pages {
		p.needsLayout, p.stale = true, true
		retheme(p.root, &a.theme)
	}
	a.endSlide()
	a.keyboard.resize()
	a.keyboard.stale = true
	a.screen.mark(a.screen.bounds)
}

// relayout makes the next layout look at w and everything below it again.
func relayout(w Widget) {
	n := w.Base()
	n.needsLayout, n.needsPaint = true, true
	for i := range w.ChildCount() {
		relayout(w.ChildAt(i))
	}
}

// newLayer returns memory for a layer. Without any left, the app fails.
func (a *App) newLayer(w, h int) []uint16 {
	pix := a.tryLayer(w, h)
	if pix == nil {
		a.fail(ErrLayerMemory)
	}
	return pix
}

// tryLayer returns memory for w x h pixels, or nil. It reuses old memory if
// some fits.
func (a *App) tryLayer(w, h int) []uint16 {
	if a.bands != nil {
		return nil
	}
	for i, pix := range a.spare {
		if len(pix) >= w*h {
			a.spare = append(a.spare[:i], a.spare[i+1:]...)
			return pix
		}
	}
	return a.blit.NewLayer(w, h)
}

func (a *App) freeLayer(pix []uint16) {
	if pix != nil {
		a.spare = append(a.spare, pix)
	}
}

// fail makes Step return err.
func (a *App) fail(err error) {
	if a.err == nil {
		a.err = err
	}
}

// Post runs f before the next frame, on the goroutine that runs the app. It
// is the one method other goroutines may call.
func (a *App) Post(f func()) {
	a.mu.Lock()
	a.posted = append(a.posted, f)
	a.mu.Unlock()
}

// Run shows the app until the display fails.
func (a *App) Run() error {
	for {
		drawn, err := a.Step()
		if err != nil {
			return err
		}
		if !drawn {
			time.Sleep(5 * time.Millisecond) // nothing to do: just watch for touch
		}
	}
}

// screen is what has to be redrawn of the display itself.
type screen struct {
	bounds paint.Rect
	damage region
}

func (s *screen) mark(r paint.Rect) { s.damage.add(r.Intersect(s.bounds)) }

// Step does one round: posted functions, touch, movement, layout, painting.
// It returns false if nothing on the screen had to change. Run calls it; use
// it directly where something else owns the main loop.
func (a *App) Step() (drawn bool, err error) {
	now := a.Clock()
	// After a pause, continue where things were instead of jumping ahead.
	dt := min(float32(now.Sub(a.last).Seconds()), 0.05)
	a.last = now

	a.runPosted()
	for _, in := range a.inputs {
		in.Poll(a, now)
	}
	a.readPointer(now)
	a.readButtons(now)
	if a.focus != nil {
		a.focus.blink(now)
	}
	if a.slide.page == nil { // a page that slides is only copied
		for i := range a.tickers.begin() {
			if t := a.tickers.all[i]; t != nil && t.Base().layer.shown() {
				t.tick(now)
			}
		}
		a.tickers.end()
		for i := range a.moving.begin() {
			if t := a.moving.all[i]; t != nil && t.Base().layer.shown() {
				t.Tick(time.Duration(dt * float32(time.Second)))
			}
		}
		a.moving.end()
		for i := range a.views.begin() {
			if v := a.views.all[i]; v != nil && v.onScreen() {
				v.tick(dt)
			}
		}
		a.views.end()
	}
	a.snack.tick(a, now)
	a.keyboard.tick(now, time.Duration(dt*float32(time.Second)))
	for _, p := range a.shown {
		if p.needsLayout {
			p.needsLayout = false
			LayoutChild(p.root, Tight(a.screen.bounds.X1, a.screen.bounds.Y1))
			locate(p.root, paint.Point{})
		}
		p.captureStrips(nil)
	}
	a.restoreFocus()
	for i := range a.views.begin() {
		if v := a.views.all[i]; v != nil && v.onScreen() {
			v.prepare()
		}
	}
	a.views.end()
	if a.revealFocus { // now that everything has its new place
		a.revealFocus = false
		a.showFocus()
	}
	a.slide.tick(a, dt)
	a.collect()
	if a.err != nil || a.screen.damage.n == 0 {
		return false, a.err
	}

	if a.bands != nil {
		for _, r := range a.screen.damage.rects() {
			a.paintBands(r)
			a.Stats.Pixels += r.Area()
		}
		a.Stats.Frames++
		a.screen.damage = region{}
		return true, a.err
	}

	// The hidden framebuffer missed the changes of a frame or two, so it needs
	// those as well as the new ones.
	pix := a.display.Back()
	stale := a.missed(pix)
	a.canvas = paint.NewCanvas(pix, a.screen.bounds.X1, a.screen.bounds.Y1)
	a.shift = paint.Point{}
	for _, r := range stale.rects() {
		a.paintScreen(r)
		a.Stats.Pixels += r.Area()
	}
	a.Stats.Frames++
	if a.err == nil {
		a.err = a.display.Show(stale.rects())
	}
	*stale = region{}
	a.screen.damage = region{}
	return true, a.err
}

// buffer is a framebuffer, and what has changed since it was drawn in.
type buffer struct {
	pix   *uint16
	stale region
}

// missed adds what changes now to what each framebuffer misses, and returns
// that for the one at pix. A display may have one, two or three.
func (a *App) missed(pix []uint16) *region {
	var this *buffer
	for i := range len(a.buffers) {
		b := &a.buffers[i]
		if b.pix == nil && this == nil { // one not seen before
			b.pix = &pix[0]
			b.stale.add(a.screen.bounds)
		}
		b.stale.addAll(&a.screen.damage)
		if b.pix == &pix[0] {
			this = b
		}
	}
	if this == nil { // too many to keep track of
		this = &a.buffers[0]
		this.pix, this.stale = &pix[0], region{}
		this.stale.add(a.screen.bounds)
	}
	return &this.stale
}

// paintScreen paints r of the screen, with everything that can be there.
func (a *App) paintScreen(r paint.Rect) {
	a.paintPages(a.keyboard.above(r))
	a.snack.draw(a, r)
	a.keyboard.draw(&a.canvas, r)
	a.drawMouse(r)
}

// paint paints the part of w that is in clip, a rectangle in w's layer.
func (a *App) paint(w Widget, clip paint.Rect) {
	n := w.Base()
	if a.until != nil {
		a.done = a.done || n == a.until
		if a.done {
			return
		}
	}
	clip = clip.Intersect(n.abs)
	if clip.Empty() {
		return
	}
	if a.wantsStrips(clip) && n.opaquer != nil && n.opaquer.Opaque() && !hasView(w) {
		a.inStrips(clip, stripPainter{w: w})
		return
	}
	if n.painter != nil {
		if r := uncovered(w, clip, clip); !r.Empty() {
			a.canvas.Clip = r.Add(a.shift)
			a.canvas.Origin = paint.Point{X: n.abs.X0 + a.shift.X, Y: n.abs.Y0 + a.shift.Y}
			n.painter.Paint(&a.canvas)
		}
	}
	stack, _ := w.(*Stack)
	under, _ := w.(*CollapsingScrollView)
	for i := range w.ChildCount() {
		r := clip
		if under != nil && i == 0 {
			r = under.headerCut(r, clip)
		}
		if stack != nil { // besides that, the only one whose children cover each other
			for _, above := range stack.Children[i+1:] {
				r = cutOff(above, r, clip)
			}
		}
		a.paint(w.ChildAt(i), r)
	}
	if a.input != inputTouch && !a.done && n.HasFocus() {
		a.canvas.Clip = clip.Add(a.shift)
		a.canvas.Origin = paint.Point{X: n.abs.X0 + a.shift.X, Y: n.abs.Y0 + a.shift.Y}
		a.paintFocus(w)
	}
}

// uncovered returns the part of clip that opaque widgets inside w leave for w
// to paint. Those are looked for within bound only, as nothing is painted
// outside its parent. It may return too much.
func uncovered(w Widget, clip, bound paint.Rect) paint.Rect {
	for i := range w.ChildCount() {
		if clip.Empty() {
			break
		}
		clip = cutOff(w.ChildAt(i), clip, bound)
	}
	return clip
}

// cutOff is uncovered for w itself and what is inside it.
func cutOff(w Widget, clip, bound paint.Rect) paint.Rect {
	n := w.Base()
	r := n.abs.Intersect(bound)
	if n.opaquer == nil || !n.opaquer.Opaque() {
		return uncovered(w, clip, r)
	}
	// Cut it off, if a rectangle is left then.
	if r.X0 <= clip.X0 && r.X1 >= clip.X1 {
		if r.Y0 <= clip.Y0 {
			clip.Y0 = max(clip.Y0, r.Y1)
		}
		if r.Y1 >= clip.Y1 {
			clip.Y1 = min(clip.Y1, r.Y0)
		}
	}
	return clip
}

func (a *App) runPosted() {
	a.mu.Lock()
	run := a.posted
	a.posted, a.ran = a.ran[:0], nil
	a.mu.Unlock()
	for i, f := range run {
		run[i] = nil
		f()
	}
	a.ran = run
}
