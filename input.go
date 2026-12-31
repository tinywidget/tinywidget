package tinywidget

import "time"

// Input is something besides the touchscreen that the user works the app
// with, such as the keyboards, mice and game controllers of package input.
type Input interface {
	// Poll is called in every round, on the app's goroutine. It passes what
	// happened since the last one to the app's methods, such as Type, Press,
	// PressButton and MoveMouse.
	Poll(a *App, now time.Time)
}

// AddInput adds a source of input. It can't be removed.
func (a *App) AddInput(in Input) { a.inputs = append(a.inputs, in) }

// HasKeyboard tells the app whether a real keyboard is in use. While one is,
// the keyboard on the screen stays away when a text field is touched or
// clicked. It still comes up for the buttons of a device or a controller.
func (a *App) HasKeyboard(yes bool) {
	if a.realKeyboard == yes {
		return
	}
	a.realKeyboard = yes
	if a.focus != nil && a.input == inputTouch {
		a.keyboard.show(!yes)
		a.revealFocus = true
	}
}

// typesOnScreen reports whether a text field needs the keyboard on the screen.
func (a *App) typesOnScreen() bool {
	return a.input == inputButtons || a.input == inputTouch && !a.realKeyboard
}
