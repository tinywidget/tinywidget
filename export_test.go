package tinywidget

// RepaintAll makes the next frame paint everything afresh.
func (a *App) RepaintAll() {
	for _, v := range a.views {
		v.mark(v.bounds)
		v.node.MarkPaint()
	}
	a.screen.mark(a.screen.bounds)
}

// Listeners is how many are told when v changes.
func (v *Value[T]) Listeners() int { return len(v.listeners) }
