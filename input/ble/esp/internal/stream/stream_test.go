package stream

import (
	"bytes"
	"testing"
)

type pipe struct{ b []byte }

func (p *pipe) Buffered() int { return len(p.b) }
func (p *pipe) Read(b []byte) (int, error) {
	n := copy(b, p.b)
	p.b = p.b[n:]
	return n, nil
}

func TestReader(t *testing.T) {
	packets := [][]byte{{4, 0x0E, 4, 1, 3, 0x0C, 0}, append([]byte{2, 0x40, 0x20, 30, 0}, make([]byte, 30)...), {4, 0x10, 0},
		append([]byte{4, 0x3E, 255}, make([]byte, 255)...)}
	all := bytes.Join(packets, nil)
	for piece := 1; piece < 40; piece++ {
		p := &pipe{}
		r := Reader{From: p}
		var got [][]byte
		buf := make([]byte, 300)
		for left := all; len(left) > 0; {
			n := min(piece, len(left))
			p.b = append(p.b, left[:n]...)
			left = left[n:]
			for {
				n, err := r.Receive(buf)
				if err != nil {
					t.Fatal(err)
				}
				if n == 0 {
					break
				}
				got = append(got, bytes.Clone(buf[:n]))
			}
		}
		if len(got) != len(packets) {
			t.Fatal(piece, len(got))
		}
		for i := range got {
			if !bytes.Equal(got[i], packets[i]) {
				t.Errorf("% x", got[i])
			}
		}
	}
	// After nonsense, the next packet is found.
	p := &pipe{b: []byte{9, 1, 2, 3}}
	r := Reader{From: p}
	buf := make([]byte, 300)
	if n, _ := r.Receive(buf); n != 0 {
		t.Error(n)
	}
	p.b = bytes.Clone(packets[0])
	if n, _ := r.Receive(buf); n != 7 {
		t.Error(n)
	}
	p.b = []byte{2, 0x40, 0x20, 0, 9, 1}
	if n, _ := r.Receive(buf); n != 0 || len(p.b) != 0 {
		t.Error(n)
	}
}
