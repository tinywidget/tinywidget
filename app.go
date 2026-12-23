package tinywidget

import (
	"sync"
	"time"

	"tinywidget/paint"
)

// Display is a screen with a hidden framebuffer to draw in.
type Display interface {
	Size() (w, h int)
	// Back returns the hidden framebuffer, RGB565, row after row.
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
	pointer Pointer
	root    Widget
	theme   *Theme

	screen layer
	stale  region // changed in the last frame, so old in the hidden framebuffer
	views  []*viewport
	spare  [][]uint16 // memory of layers no longer used
	err    error

	canvas paint.Canvas // what is being painted in
	shift  paint.Point  // from the layer being painted to its pixels in canvas

	// Clock tells the time. Tests can replace it before the first Step.
	Clock func() time.Time
	last  time.Time // of the last Step

	finger   finger
	keyboard keyboard
	inset    int        // pixels at the bottom that the keyboard takes
	focus    *TextField // gets what is typed
	// revealFocus asks to scroll to the field after the next layout.
	revealFocus bool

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
	a := &App{display: d, pointer: p, root: root, theme: &Light, Clock: time.Now}
	a.blit, _ = d.(Blitter)
	if a.blit == nil {
		a.blit = softBlitter{}
	}
	w, h := d.Size()
	a.screen.bounds = paint.Rect{X1: w, Y1: h}
	a.screen.mark(a.screen.bounds)
	a.screen.needsLayout = true
	mount(a, &a.screen, nil, root)
	return a
}

// Theme returns the app's theme.
func (a *App) Theme() *Theme { return a.theme }

// SetTheme changes the look of the whole app.
func (a *App) SetTheme(t *Theme) {
	a.theme = t
	a.screen.needsLayout = true
	relayout(a.root)
	for _, v := range a.views {
		v.fillBlank()
		v.repaint() // lists build and lay out their rows again for this
		if s, ok := v.src.(*SingleChildScrollView); ok {
			relayout(s.Child)
		}
	}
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

// newLayer returns memory for a layer, reusing old memory if some fits.
func (a *App) newLayer(w, h int) []uint16 {
	for i, pix := range a.spare {
		if len(pix) >= w*h {
			a.spare = append(a.spare[:i], a.spare[i+1:]...)
			return pix
		}
	}
	pix := a.blit.NewLayer(w, h)
	if pix == nil {
		a.fail(ErrLayerMemory)
	}
	return pix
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

// Step does one round: posted functions, touch, movement, layout, painting.
// It returns false if nothing on the screen had to change. Run calls it; use
// it directly where something else owns the main loop.
func (a *App) Step() (drawn bool, err error) {
	now := a.Clock()
	// After a pause, continue where things were instead of jumping ahead.
	dt := min(float32(now.Sub(a.last).Seconds()), 0.05)
	a.last = now

	a.runPosted()
	a.readPointer(now)
	if a.focus != nil {
		a.focus.blink(now)
	}
	for _, v := range a.views {
		v.tick(dt)
	}
	a.keyboard.tick(now, time.Duration(dt*float32(time.Second)))
	if a.screen.needsLayout {
		a.screen.needsLayout = false
		LayoutChild(a.root, Tight(a.screen.bounds.X1, a.screen.bounds.Y1))
		locate(a.root, paint.Point{})
	}
	for _, v := range a.views {
		v.prepare()
	}
	if a.revealFocus { // now that everything has its new place
		a.revealFocus = false
		a.showFocus()
	}
	if a.err != nil || a.screen.damage.n == 0 {
		return false, a.err
	}

	// The hidden framebuffer missed the last frame's changes, so it needs
	// those as well as the new ones.
	a.stale.addAll(&a.screen.damage)
	a.canvas = paint.NewCanvas(a.display.Back(), a.screen.bounds.X1, a.screen.bounds.Y1)
	a.shift = paint.Point{}
	for _, r := range a.stale.rects() {
		a.paint(a.root, a.keyboard.above(r))
		a.keyboard.draw(&a.canvas, r)
		a.Stats.Pixels += r.Area()
	}
	a.Stats.Frames++
	if a.err == nil {
		a.err = a.display.Show(a.stale.rects())
	}
	a.stale, a.screen.damage = a.screen.damage, region{}
	return true, a.err
}

// paint paints the part of w that is in clip, a rectangle in w's layer.
func (a *App) paint(w Widget, clip paint.Rect) {
	n := w.Base()
	clip = clip.Intersect(n.abs)
	if clip.Empty() {
		return
	}
	if n.painter != nil && !hidden(w, clip) {
		a.canvas.Clip = clip.Add(a.shift)
		a.canvas.Origin = paint.Point{X: n.abs.X0 + a.shift.X, Y: n.abs.Y0 + a.shift.Y}
		n.painter.Paint(&a.canvas)
	}
	for i := range w.ChildCount() {
		a.paint(w.ChildAt(i), clip)
	}
}

// hidden reports whether an opaque widget inside w covers all of clip.
func hidden(w Widget, clip paint.Rect) bool {
	for i := range w.ChildCount() {
		c := w.ChildAt(i)
		n := c.Base()
		if n.abs.Covers(clip) && (n.opaquer != nil && n.opaquer.Opaque() || hidden(c, clip)) {
			return true
		}
	}
	return false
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
