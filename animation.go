package tinywidget

import (
	"slices"
	"time"
)

// Ticker is a widget that moves by itself. The app calls Tick before every
// frame while the widget's page can be seen and doesn't slide. dt is the time
// since the last one. Tick changes what moves, and calls MarkPaint or
// MarkLayout if something did.
type Ticker interface {
	Widget
	Tick(dt time.Duration)
}

// mountTicker is for mount.
func (a *App) mountTicker(w Widget) {
	if t, ok := w.(Ticker); ok {
		a.moving = append(a.moving, t)
	}
}

func (a *App) unmountTicker(w Widget) {
	t, ok := w.(Ticker)
	if !ok {
		return
	}
	if i := slices.Index(a.moving, t); i >= 0 {
		a.moving = slices.Delete(a.moving, i, i+1)
	}
}

// Animation is a number that goes from one value to another in some time. It
// is a plain field of a widget that is a Ticker, and needs no memory:
//
//	func (w *door) Tick(dt time.Duration) {
//		if w.open.Tick(dt) {
//			w.MarkPaint()
//		}
//	}
type Animation struct {
	Duration time.Duration // 200 ms if 0
	Curve    Curve         // EaseInOut if nil

	from, to, at float32
	passed       time.Duration // negative while it waits
	moving       bool
}

// Value is where it is now.
func (a *Animation) Value() float32 { return a.at }

// Goal is where it is going, or stays.
func (a *Animation) Goal() float32 { return a.to }

// Moving reports whether it is on its way.
func (a *Animation) Moving() bool { return a.moving }

// Set goes to v at once.
func (a *Animation) Set(v float32) { a.at, a.to, a.moving = v, v, false }

// To starts going to v from where it is.
func (a *Animation) To(v float32) { a.After(0, v) }

// After is To, after a pause.
func (a *Animation) After(pause time.Duration, v float32) {
	a.from, a.to, a.passed, a.moving = a.at, v, -pause, true
}

// Tick moves it on by dt. It returns whether the value has changed.
func (a *Animation) Tick(dt time.Duration) bool {
	if !a.moving {
		return false
	}
	a.passed += dt
	if a.passed <= 0 {
		return false
	}
	d := a.Duration
	if d <= 0 {
		d = animationTime
	}
	was := a.at
	if a.passed >= d {
		a.at, a.moving = a.to, false
	} else {
		curve := a.Curve
		if curve == nil {
			curve = EaseInOut
		}
		a.at = a.from + (a.to-a.from)*curve(float32(a.passed)/float32(d))
	}
	return a.at != was
}
