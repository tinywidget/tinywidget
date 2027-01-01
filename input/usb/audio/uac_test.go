package audio

import (
	"encoding/hex"
	"slices"
	"testing"
)

// The descriptor of a pair of USB loudspeakers, 1130:1620.
const simple = "09028700030100" + "80fa" +
	"090400000001010000" + "09240100012800" + "0101" + "0c2402010101000203000000" + "0a240602010101020200" + "092403030103000200" +
	"090401000001020000" + "090401010101020000" + "07240101010100" + "0b24020102021001" + "80bb00" + "09050109c000010000" + "07250100000000" +
	"090402000103000000" + "092110010001221f00" + "0705820301000a"

func TestParse(t *testing.T) {
	b, err := hex.DecodeString(simple)
	if err != nil {
		t.Fatal(err)
	}
	list := parse(b)
	if len(list) != 1 {
		t.Fatalf("%+v", list)
	}
	f := list[0]
	if f.control != 0 || f.stream != 1 || f.choice != 1 || f.endpoint != 1 || f.maxPacket != 192 || f.setRate || f.between ||
		!slices.Equal(f.rates, []int{48000}) || f.unit != (unit{id: 2, mute: 1, volume: 6, present: true}) {
		t.Errorf("%+v", f)
	}
	for n := range b { // damaged ones must not crash it
		parse(b[:n])
		c := slices.Clone(b)
		c[n] = 0xFF
		parse(c)
	}
}

func TestNearest(t *testing.T) {
	f := format{rates: []int{8000, 44100, 48000}}
	if f.nearest(24000) != 8000 && f.nearest(24000) != 44100 || f.nearest(47000) != 48000 || f.nearest(44100) != 44100 {
		t.Error("list")
	}
	f = format{rates: []int{8000, 48000}, between: true}
	if f.nearest(96000) != 48000 || f.nearest(44100) != 44100 {
		t.Error("range")
	}
}

func TestPacer(t *testing.T) {
	p := pacer{rate: 44100, perSecond: 1000}
	sum := 0
	for range 1000 {
		n := p.next()
		if n != 44 && n != 45 {
			t.Fatal(n)
		}
		sum += n
	}
	if sum != 44100 {
		t.Error(sum)
	}
}

func TestFifo(t *testing.T) {
	q := fifo{b: make([]int16, 10)}
	in, out := int16(0), int16(0)
	for round := range 50 {
		s := make([]int16, 1+round%7)
		for i := range s {
			s[i] = in + int16(i)
		}
		in += int16(q.put(s))
		b := make([]byte, 2*(round%5))
		for i := range q.take(b) {
			if got := int16(b[2*i]) | int16(b[2*i+1])<<8; got != out {
				t.Fatal(got, out)
			}
			out++
		}
	}
	b := []byte{1, 1, 1, 1}
	q = fifo{b: make([]int16, 4)}
	if q.take(b) != 0 || b[0] != 0 || b[3] != 0 {
		t.Error("an empty one isn't silent")
	}
	q = fifo{b: make([]int16, 8), at: 5}
	q.put([]int16{100, 100, 100, 100, 100, 100})
	if q.cut(4) != 2 || q.len != 4 || q.b[5] != 100 || q.b[7] != 50 || q.b[0] != 50 {
		t.Error(q)
	}
}
