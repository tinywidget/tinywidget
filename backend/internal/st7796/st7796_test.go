package st7796

import (
	"bytes"
	"testing"
	"time"

	"github.com/tinywidget/tinywidget/paint"
)

type wire struct {
	dc, cs bool
	log    bytes.Buffer // commands as they are, data after a '.'
}

type pin struct{ level *bool }

func (p pin) Set(high bool) { *p.level = high }

func (w *wire) Write(b []byte) error {
	if w.cs {
		panic("not selected")
	}
	if w.dc {
		w.log.WriteByte('.')
	}
	w.log.Write(b)
	return nil
}

func (w *wire) WritePixels(pix []uint16) error {
	for _, p := range pix {
		if err := w.Write([]byte{byte(p >> 8), byte(p)}); err != nil {
			return err
		}
	}
	return nil
}

func TestDraw(t *testing.T) {
	sleep = func(time.Duration) {}
	w := &wire{}
	d, err := New(Config{Bus: w, DC: pin{&w.dc}, CS: pin{&w.cs}, MADCTL: Portrait | BGR})
	if err != nil {
		t.Fatal(err)
	}
	if want := "\x01\x11\x3A.\x55\x36.\x48\x20\x13"; w.log.String() != want {
		t.Errorf("start: % x, not % x", w.log.String(), want)
	}
	w.log.Reset()
	if err := d.Draw([]uint16{0x1234, 0x5678}, paint.Rect{X0: 300, Y0: 7, X1: 302, Y1: 8}); err != nil {
		t.Fatal(err)
	}
	if want := "\x2A.\x01\x2C\x01\x2D\x2B.\x00\x07\x00\x07\x2C.\x12\x34.\x56\x78"; w.log.String() != want {
		t.Errorf("draw: % x, not % x", w.log.String(), want)
	}
	if !w.cs {
		t.Error("still selected")
	}
	if d.Draw(make([]uint16, 3), paint.Rect{X1: 2, Y1: 2}) == nil {
		t.Error("no error for too few pixels")
	}
}
