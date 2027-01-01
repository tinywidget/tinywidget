package input

import (
	"testing"
	"time"

	"github.com/tinywidget/tinywidget/input/hid"
)

const (
	finger = "0922a10209421500250175019501810295078103" + "75080951150025 7f95018102" +
		"05010930150026 1f0375109501 8102" + "093126df018102" + "050dc0"
	// Two fingers in a report, 800x480, and how many count.
	touchscreen = "050d0904a1018501" + finger + finger + "0954250a750895018102c0"
	// A report for each finger.
	oneByOne = "050d0904a1018501" + finger + "0954250a750895018102c0"
)

// place is a finger in a report.
func place(down bool, id, x, y int) []byte {
	b := []byte{0, byte(id), byte(x), byte(x >> 8), byte(y), byte(y >> 8)}
	if down {
		b[0] = 1
	}
	return b
}

func fingers(places ...[]byte) []byte {
	b := []byte{1}
	for _, p := range places {
		b = append(b, p...)
	}
	return append(b, byte(len(places)))
}

func TestTouch(t *testing.T) {
	r := start(t) // 480x800
	d := r.in.Connect(Info{}, parse(t, touchscreen))
	if d.Kind != hid.IsTouch {
		t.Fatal(d.Kind)
	}
	none := place(false, 0, 0, 0)
	b := r.app.OnScreen(r.field)
	x, y := 400, (b.Y1+20)*480/800 // the button, in the middle
	// A tap so quick that the app gets it at once, with the second finger on nothing.
	d.Report(fingers(place(true, 3, x, y), none))
	d.Report(fingers(place(false, 3, x, y), none))
	r.s.Wait(300 * time.Millisecond)
	if r.ok != 1 {
		t.Fatalf("pressed %d times", r.ok)
	}
	// The first finger counts, also if the second one comes first in the report.
	d.Report(fingers(place(true, 3, x, y), none))
	r.step()
	d.Report(fingers(place(true, 4, 10, 470), place(true, 3, x, y)))
	r.step()
	d.Report(fingers(place(true, 4, 10, 470), place(false, 3, x, y)))
	r.s.Wait(300 * time.Millisecond)
	if r.ok != 2 {
		t.Errorf("with a second finger: %d", r.ok)
	}
	// What is left of the second one is no tap.
	d.Report(fingers(place(true, 4, x, y), none))
	d.Report(fingers(place(false, 4, x, y), none))
	r.s.Wait(300 * time.Millisecond)
	if r.ok != 2 {
		t.Errorf("the second finger pressed: %d", r.ok)
	}
	// Unplugging it lets go, and a drag presses nothing.
	d.Report(fingers(place(true, 1, x, y), none))
	r.step()
	for i := range 10 {
		d.Report(fingers(place(true, 1, x, y+20*i), none))
		r.step()
	}
	d.Close()
	r.s.Wait(300 * time.Millisecond)
	if r.ok != 2 {
		t.Errorf("dragging pressed: %d", r.ok)
	}
	// And nothing stays down.
	d = r.in.Connect(Info{}, parse(t, oneByOne))
	d.Report(fingers(place(true, 0, x, y)))
	d.Report(fingers(place(true, 1, 10, 470)))
	d.Report(fingers(place(false, 1, 10, 470)))
	r.step()
	d.Report(fingers(place(false, 0, x, y)))
	r.s.Wait(300 * time.Millisecond)
	if r.ok != 3 {
		t.Errorf("one report for each finger: %d", r.ok)
	}
}

// A drag scrolls the list.
func TestTouchScrolls(t *testing.T) {
	r := start(t)
	d := r.in.Connect(Info{}, parse(t, touchscreen))
	none := place(false, 0, 0, 0)
	before := append([]uint16(nil), r.s.Back()...)
	for i := range 15 {
		d.Report(fingers(place(true, 0, 400, 450-15*i), none))
		r.step()
	}
	d.Report(fingers(none, none))
	r.s.Wait(time.Second)
	same := 0
	after := r.s.Back()
	for i := 480 * 400; i < len(after); i++ {
		if after[i] == before[i] {
			same++
		}
	}
	if same == len(after)-480*400 {
		t.Error("the list didn't move")
	}
}

func TestTouchTurns(t *testing.T) {
	const end = 65535
	// Where the left top corner goes, and the right top one.
	for turns, want := range map[int][4]int{0: {0, 0, end, 0}, 1: {end, 0, end, end}, 2: {end, end, 0, end}, 3: {0, end, 0, 0}, -1: {0, end, 0, 0}} {
		in := &Devices{TouchTurns: turns}
		var got [4]int
		got[0], got[1] = in.turn(0, 0)
		got[2], got[3] = in.turn(end, 0)
		if got != want {
			t.Errorf("%d: %v, not %v", turns, got, want)
		}
	}
}
