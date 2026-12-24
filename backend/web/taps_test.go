package web

import (
	"slices"
	"testing"
)

func TestTaps(t *testing.T) {
	for _, c := range []struct {
		name     string
		in, want []touch
	}{
		{"a tap within a frame", []touch{{5, 5, true}, {5, 5, false}}, []touch{{5, 5, true}, {5, 5, false}}},
		{"two taps", []touch{{1, 1, true}, {1, 1, false}, {2, 2, true}, {2, 2, false}},
			[]touch{{1, 1, true}, {1, 1, false}, {2, 2, true}, {2, 2, false}}},
		{"only the last movement", []touch{{1, 1, true}, {2, 2, true}, {3, 3, true}, {4, 4, true}, {4, 4, false}},
			[]touch{{1, 1, true}, {4, 4, true}, {4, 4, false}}},
		{"moving without a press", []touch{{1, 1, false}, {2, 2, false}}, []touch{{2, 2, false}}},
	} {
		var q taps
		for _, n := range c.in {
			q.add(n)
		}
		var got []touch
		for len(q.queued) > 0 {
			got = append(got, q.next())
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if q.next() != c.want[len(c.want)-1] {
			t.Errorf("%s: doesn't stay", c.name)
		}
	}
}
