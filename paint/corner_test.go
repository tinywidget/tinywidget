package paint

import (
	"slices"
	"testing"
)

// A circle that grows needs another corner in every frame. Only some stay.
func TestCornersAreForgotten(t *testing.T) {
	size := func() (n int) {
		for _, m := range corners {
			n += len(m.a)
		}
		return n
	}
	corners = nil
	first := slices.Clone(corner(12))
	for radius := 1; radius <= 200; radius++ {
		corner(12) // a button that is always there
		corner(radius)
	}
	if most := 2*200*200 + cornerMemory; size() > most {
		t.Errorf("the corners take %d bytes, more than %d", size(), most)
	}
	if !slices.ContainsFunc(corners, func(m cornerMask) bool { return m.radius == 12 }) {
		t.Error("the one that is used all the time is gone")
	}
	for radius := 1; radius <= 20; radius++ {
		corner(radius)
	}
	if size() > cornerMemory {
		t.Errorf("the big ones stay: %d bytes", size())
	}
	if !slices.Equal(first, corner(12)) {
		t.Error("the corner has changed")
	}
	// The two edges of a big outline don't push each other out.
	corner(200)
	corner(197)
	if n := testing.AllocsPerRun(5, func() { corner(200); corner(197) }); n > 0 {
		t.Errorf("%v allocations for corners that were just used", n)
	}
}
