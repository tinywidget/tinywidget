package usb

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/tinywidget/tinywidget/input"
)

// A device that is no input device goes to OnDevice, is asked at every turn, and is
// gone when it is pulled out.
func TestOnDevice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// A loudspeaker's interfaces, without what only audio knows.
		b := &bus{t: t, root: &fake{speed: Full, name: "Speaker", config: "090400000001010000090401000001020000090401010101020000" + "07050109c00001"}}
		h := New(b)
		h.in = input.New()
		var got *Connected
		turns := 0
		h.OnDevice = func(d *Connected) {
			got = d
			d.Each = func(time.Time) { turns++ }
			if err := d.SetInterface(1, 1); err != nil {
				t.Error(err)
			}
			if _, err := d.OpenSender(1, 192, 8); err == nil {
				t.Error("this bus can't send sound")
			}
		}
		for range 50 {
			h.step(time.Now())
			time.Sleep(10 * time.Millisecond)
		}
		if got == nil || got.Name() != "Speaker" || got.Gone() || turns < 10 || len(got.Config()) == 0 {
			t.Fatal(got, turns)
		}
		b.root = nil
		h.step(time.Now())
		if !got.Gone() {
			t.Error("it is not gone")
		}
	})
}
