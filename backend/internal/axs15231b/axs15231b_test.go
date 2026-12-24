package axs15231b

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

type fakeBus struct{ sent []Cmd }

func (f *fakeBus) Command(cmd byte, params []byte) error {
	f.sent = append(f.sent, Cmd{Cmd: cmd, Data: params})
	return nil
}

func TestInit(t *testing.T) {
	var slept time.Duration
	sleep = func(d time.Duration) { slept += d }
	defer func() { sleep = time.Sleep }()
	bus := &fakeBus{}
	if err := Init(bus, WaveshareInit, 320); err != nil {
		t.Fatal(err)
	}
	if len(WaveshareInit) != 32 || len(bus.sent) != 4+32+2 {
		t.Fatalf("table has %d entries, sent %d commands", len(WaveshareInit), len(bus.sent))
	}
	if c := bus.sent[0]; c.Cmd != 0x01 {
		t.Errorf("first command %x, want a reset", c.Cmd)
	}
	if c := bus.sent[3]; c.Cmd != 0x3A || c.Data[0] != 0x55 {
		t.Errorf("fourth command %x %x, want COLMOD 55", c.Cmd, c.Data)
	}
	if c := bus.sent[36]; c.Cmd != 0x2A || string(c.Data) != "\x00\x00\x01\x3f" {
		t.Errorf("columns %x %x, want 0 to 319", c.Cmd, c.Data)
	}
	if last := bus.sent[37]; last.Cmd != 0x29 {
		t.Errorf("last command %x, want display on", last.Cmd)
	}
	if slept != 340*time.Millisecond {
		t.Errorf("slept %v", slept)
	}
	// Lengths from the vendor's file, to catch a copy slip.
	for c, n := range map[byte]int{0xA0: 17, 0xA2: 31, 0xD0: 30, 0xCF: 27, 0xE5: 17, 0x11: 0} {
		for _, e := range WaveshareInit {
			if e.Cmd == c && len(e.Data) != n {
				t.Errorf("command %x has %d bytes, want %d", c, len(e.Data), n)
			}
		}
	}
}

type fakeI2C struct {
	reply []byte
	err   error
	asked string
}

func (f *fakeI2C) Tx(addr uint16, w, r []byte) error {
	f.asked = string(w)
	if addr != 0x3B {
		return errors.New("wrong address")
	}
	copy(r, f.reply)
	return f.err
}

// report is what the chip sends for one finger.
func report(event byte, x, y int) []byte {
	return []byte{0, 1, event<<6 | byte(x>>8), byte(x), byte(y >> 8), byte(y), 7, 8, 255, 255, 255, 255, 255, 255}
}

func TestTouch(t *testing.T) {
	clock := time.Unix(0, 0)
	now = func() time.Time { return clock }
	defer func() { now = time.Now }()
	bus := &fakeI2C{}
	touch := NewTouch(bus, 320, 480)
	filler := bytes.Repeat([]byte{0xA7}, 14)
	for i, s := range []struct {
		ms    int // since the last read
		reply []byte
		err   error
		x, y  int
		down  bool
	}{
		{0, make([]byte, 14), nil, 0, 0, false},
		{6, filler, nil, 0, 0, false},
		{6, report(landed, 300, 450), nil, 300, 450, true},
		{6, filler, nil, 300, 450, true}, // nothing new, however often
		{6, filler, nil, 300, 450, true},
		{6, filler, nil, 300, 450, true},
		{6, report(touches, 301, 440), nil, 301, 440, true},
		// Recorded: reports that are shifted or cut off.
		{6, []byte{1, 128, 195, 0, 97, 86, 87, 255, 255, 255, 255, 255, 255, 0}, nil, 301, 440, true},
		{6, []byte{128, 186, 0, 254, 44, 45, 255, 255, 255, 255, 255, 255, 0, 1}, nil, 301, 440, true},
		{6, []byte{0, 0, 1, 128, 227, 1, 55, 39, 40, 255, 255, 255, 255, 255}, nil, 301, 440, true},
		{6, bytes.Repeat([]byte{255}, 14), nil, 301, 440, true},
		{6, report(touches, 4000, 4000), nil, 301, 440, true}, // off the screen
		{6, filler, errors.New("bus"), 301, 440, true},
		{6, report(lifted, 302, 400), nil, 302, 400, true}, // first where, then that it lifted
		{6, report(landed, 10, 20), nil, 302, 400, false},  // not read
		{6, report(touches, 10, 20), nil, 10, 20, true},
		{6, report(landed, 50, 60), nil, 10, 20, false}, // the lift was missed
		{6, report(touches, 50, 60), nil, 50, 60, true},
		{65, filler, nil, 50, 60, true},
		{86, filler, nil, 50, 60, false}, // missed again, and nothing comes
		{6, report(lifted, 50, 60), nil, 50, 60, false},
	} {
		clock = clock.Add(time.Duration(s.ms) * time.Millisecond)
		bus.reply, bus.err = s.reply, s.err
		x, y, down, err := touch.Read()
		if x != s.x || y != s.y || down != s.down || err != s.err {
			t.Errorf("read %d: %d %d %v %v, want %d %d %v %v", i, x, y, down, err, s.x, s.y, s.down, s.err)
		}
	}
	if bus.asked != "\xb5\xab\xa5\x5a\x00\x00\x00\x0e\x00\x00\x00" {
		t.Errorf("asked %x", bus.asked)
	}
}
