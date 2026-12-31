package hid

import (
	"encoding/hex"
	"math/rand"
	"testing"
)

// Descriptors of a Dell KB216 and a Logitech receiver, as Linux read them.
const (
	dell     = "05010906a101050719e029e71500250175019508810295017508810195037501050819012903910295017505910195067508150026ff00050719002aff008100c0"
	receiver = "05010902a10185020901a1000509190129081500250195087501810205011601f826ff07750c95020930093181061581257f7508950109388106050c0a380295018106c0c0050c0901a1018503751095021501268c0219012a8c028160c005010980a10185047502950115012503098209810983816075068103c00600ff0901a101851075089506150026ff000901810009019100c00600ff0902a101851175089513150026ff000902810009029100c0"
)

func parse(t *testing.T, s string) *Map {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestKeyboard(t *testing.T) {
	m := parse(t, dell)
	if m.Kind != IsKeyboard || m.IDs || !m.LED || m.LEDs != 0 || len(m.Fields) != 2 {
		t.Fatalf("%+v", m)
	}
	report := []byte{0x22, 0, 4, 0xE1, 0, 0, 0, 0}
	mods, keys := &m.Fields[0], &m.Fields[1]
	for i := range 8 {
		v, ok := mods.Value(report, i)
		if !ok || v != int32(0x22>>i&1) || mods.Usage(i, v) != PageKeyboard<<16|uint32(0xE0+i) {
			t.Errorf("modifier %d: %d", i, v)
		}
	}
	for i, want := range []uint32{4, 0xE1, 0} {
		v, ok := keys.Value(report, i)
		if !ok || keys.Usage(i, v) != PageKeyboard<<16|want {
			t.Errorf("key %d: %#x", i, keys.Usage(i, v))
		}
	}
	if _, ok := keys.Value(report[:4], 3); ok {
		t.Error("read past the end")
	}
}

func TestMouse(t *testing.T) {
	m := parse(t, receiver)
	if m.Kind != IsMouse || !m.IDs {
		t.Fatalf("%+v", m)
	}
	// 12 bits each: x is -2 and y is 5, then the wheel, -1.
	report := []byte{0, 0xFE, 0x5F, 0x00, 0xFF, 0}
	want := map[uint32]int32{X: -2, Y: 5, Wheel: -1}
	for i := range m.Fields {
		f := &m.Fields[i]
		if w, ok := want[f.First]; ok && f.Report == 2 {
			if v, ok := f.Value(report, 0); !ok || v != w || !f.Relative {
				t.Errorf("%#x is %d, not %d", f.First, v, w)
			}
			delete(want, f.First)
		}
	}
	if len(want) != 0 {
		t.Error("missing", want)
	}
}

// Whatever comes in, nothing may panic or take much memory.
func TestDamaged(t *testing.T) {
	good, _ := hex.DecodeString(receiver)
	rnd := rand.New(rand.NewSource(1))
	report := make([]byte, 32)
	for range 200_000 {
		b := append([]byte(nil), good[:rnd.Intn(len(good)+1)]...)
		for range rnd.Intn(6) {
			if len(b) > 0 {
				b[rnd.Intn(len(b))] = byte(rnd.Intn(256))
			}
		}
		m, err := Parse(b)
		if err != nil {
			continue
		}
		if len(m.Fields) > maxFields {
			t.Fatal(len(m.Fields))
		}
		for i := range m.Fields {
			f := &m.Fields[i]
			for j := range min(f.Count, 300) {
				v, _ := f.Value(report, j)
				f.Usage(j, v)
			}
		}
	}
}
