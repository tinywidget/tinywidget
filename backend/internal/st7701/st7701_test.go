package st7701

import (
	"testing"
	"time"
)

// fakeBus records what Init sends, so the order can be checked without a panel.
type fakeBus struct {
	sent []Cmd
}

func (f *fakeBus) WriteDCS(cmd byte, params []byte) error {
	f.sent = append(f.sent, Cmd{Cmd: cmd, Data: append([]byte(nil), params...)})
	return nil
}

func (f *fakeBus) ReadDCS(cmd byte, buf []byte) error {
	for i := range buf {
		buf[i] = byte(i + 1)
	}
	return nil
}

func TestInitOrder(t *testing.T) {
	var slept time.Duration
	sleep = func(d time.Duration) { slept += d }
	defer func() { sleep = time.Sleep }()

	bus := &fakeBus{}
	if err := Init(bus, GuitionInit, 0x00, RGB565); err != nil {
		t.Fatal(err)
	}
	if err := DisplayOn(bus); err != nil {
		t.Fatal(err)
	}
	if got, want := len(bus.sent), 3+len(GuitionInit)+1; got != want {
		t.Fatalf("sent %d commands, want %d", got, want)
	}
	// IDF's st7701 driver sends page 0, MADCTL and COLMOD before the table.
	if c := bus.sent[1]; c.Cmd != 0x36 || c.Data[0] != 0x00 {
		t.Errorf("second command = %#x %x, want MADCTL 00", c.Cmd, c.Data)
	}
	if c := bus.sent[2]; c.Cmd != 0x3A || c.Data[0] != 0x55 {
		t.Errorf("third command = %#x %x, want COLMOD 55", c.Cmd, c.Data)
	}
	if last := bus.sent[len(bus.sent)-1]; last.Cmd != 0x29 || len(last.Data) != 0 {
		t.Errorf("last command = %#x %x, want bare 0x29", last.Cmd, last.Data)
	}
	if slept != 140*time.Millisecond {
		t.Errorf("slept %v, want 140ms (sleep out 120 + display on 20)", slept)
	}
}

func TestTableShape(t *testing.T) {
	// Spot checks against the vendor file, to catch a copy slip.
	if len(GuitionInit) != 39 {
		t.Errorf("table has %d entries, vendor file has 39", len(GuitionInit))
	}
	lens := map[byte]int{0xB0: 16, 0xE1: 11, 0xE2: 13, 0xEB: 7, 0xED: 16}
	for _, c := range GuitionInit {
		if n, ok := lens[c.Cmd]; ok && len(c.Data) > 1 && len(c.Data) != n {
			t.Errorf("command %#x has %d bytes, want %d", c.Cmd, len(c.Data), n)
		}
	}
}

func TestReadID(t *testing.T) {
	id, err := ReadID(&fakeBus{})
	if err != nil || id != [3]byte{1, 2, 3} {
		t.Errorf("ReadID = %x, %v", id, err)
	}
}
