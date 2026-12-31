// Package stream finds HCI packets in a stream of bytes.
package stream

// Source is where the bytes come from.
type Source interface {
	Buffered() int
	Read(p []byte) (int, error)
}

// Reader reads whole packets.
type Reader struct {
	From Source
	buf  [300]byte
	got  int // bytes of the packet
	size int // of the packet, or 0 if that isn't known yet
}

// Receive copies the next packet to buf and returns its length, or 0 if it
// isn't there completely.
func (r *Reader) Receive(buf []byte) (int, error) {
	for {
		want := 1
		switch {
		case r.size > 0:
			want = r.size
		case r.got > 0 && r.buf[0] == 4:
			want = 3
		case r.got > 0:
			want = 5
		}
		if n := min(want-r.got, r.From.Buffered()); n > 0 {
			n, err := r.From.Read(r.buf[r.got : r.got+n])
			if err != nil {
				return 0, err
			}
			r.got += n
		}
		if r.got < want {
			return 0, nil
		}
		switch {
		case r.size > 0:
			n := copy(buf, r.buf[:r.size])
			r.got, r.size = 0, 0
			return n, nil
		case want == 1:
			if r.buf[0] != 2 && r.buf[0] != 4 {
				r.skip()
			}
		case want == 3:
			r.size = 3 + int(r.buf[2])
		default:
			r.size = 5 + int(r.buf[3]) + int(r.buf[4])<<8
			if r.size > len(r.buf) {
				r.skip()
			}
		}
	}
}

// skip drops everything that is there. The radio's memory was full, and part
// of a packet got lost. The next one starts at its beginning.
func (r *Reader) skip() {
	for n := r.From.Buffered(); n > 0; n = r.From.Buffered() {
		if _, err := r.From.Read(r.buf[:min(n, len(r.buf))]); err != nil {
			break
		}
	}
	r.got, r.size = 0, 0
}
