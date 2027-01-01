package tinywidget_test

import (
	"testing"

	tw "github.com/tinywidget/tinywidget"
)

func TestOnPull(t *testing.T) {
	for _, height := range []int{2000, 100} { // also if there is nothing to scroll
		var got []int
		v := &tw.CollapsingScrollView{
			Header: &tw.Container{}, MaxHeight: 100, MinHeight: 50, Child: &tw.SizedBox{Height: height},
			OnPull: func(by int) { got = append(got, by) },
		}
		r := start(t, 200, 400, v)
		drag := func(from, to, frames int) {
			for i := range frames + 1 {
				r.finger(100, from+(to-from)*i/frames, true)
			}
			for range 10 { // it stops before it lets go
				r.finger(100, to, true)
			}
			r.finger(100, to, false)
			for range 100 { // the last pixels take frames that draw nothing
				r.step()
			}
		}
		drag(50, 250, 20)
		if len(got) != 1 || got[0] < 160 || got[0] > 200 { // less what makes it a drag
			t.Fatalf("height %d: pulled %v, not once by nearly 200", height, got)
		}
		if v.Offset() != 0 {
			t.Errorf("it stays at %d", v.Offset())
		}
		drag(300, 200, 10) // up
		if len(got) != 1 {
			t.Errorf("scrolling up pulled %v", got)
		}
		if height == 100 {
			continue
		}
		at := v.Offset()
		drag(100, 100+at, 10) // back to the start, not past it
		if len(got) != 1 {
			t.Errorf("scrolling back by %d pulled %v", at, got)
		}
		// A flick back to the start goes on past it without the finger.
		v.JumpTo(200)
		r.settle()
		for i := range 5 {
			r.finger(100, 100+40*i, true)
		}
		r.finger(100, 260, false)
		r.settle()
		if len(got) != 1 {
			t.Errorf("a flick from further down pulled %v", got)
		}
	}
}
