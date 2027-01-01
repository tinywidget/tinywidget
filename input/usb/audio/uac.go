// Package audio plays sound on USB loudspeakers and headphones, those that follow
// version 1 of USB's audio class. That is most of the simple ones.
package audio

// format is one way in which a device takes sound.
type format struct {
	control        uint8 // the interface with the settings
	stream, choice uint8 // the interface for the sound, and its number for this format
	endpoint       uint8
	maxPacket      int
	interval       uint8
	setRate        bool // the endpoint can be told the rate
	rates          []int
	between        bool // rates are the lowest and the highest
	unit           unit // for the volume, or zero
}

// unit is a "feature unit", for the volume and the like.
type unit struct {
	id      uint8
	mute    uint32 // a bit for each channel that has it; bit 0 is all together
	volume  uint32
	present bool
}

func le24(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }

// parse returns how a device takes stereo sound with 16 bits, from its
// configuration descriptor.
func parse(b []byte) (list []format) {
	var class, sub uint8
	var control unit
	var at uint8
	var f format
	var fits, pcm bool
	for len(b) >= 2 {
		n := int(b[0])
		if n < 2 || n > len(b) {
			break
		}
		d := b[:n]
		b = b[n:]
		switch {
		case d[1] == 4 && n >= 9: // an interface
			class, sub, fits, pcm = d[5], d[6], false, false
			if d[7] != 0 { // a later version of the class, which works differently
				class = 0
			}
			if class == 1 && sub == 1 {
				at, control = d[2], unit{}
			}
			f = format{control: at, stream: d[2], choice: d[3]}
		case class != 1:
		case d[1] == 0x24 && sub == 1 && n >= 7 && d[2] == 6 && !control.present:
			control = unit{id: d[3], present: true}
			if size := int(d[5]); size > 0 {
				for i := 0; 6+i*size < n-1 && i < 32; i++ {
					control.mute |= uint32(d[6+i*size]&1) << i
					control.volume |= uint32(d[6+i*size]>>1&1) << i
				}
			}
		case d[1] == 0x24 && sub == 2 && n >= 7 && d[2] == 1:
			pcm = d[5] == 1 && d[6] == 0
		case d[1] == 0x24 && sub == 2 && n >= 11 && d[2] == 2:
			fits = d[3] == 1 && d[4] == 2 && d[5] == 2 && d[6] == 16
			count := int(d[7])
			f.between = count == 0
			if f.between {
				count = 2
			}
			f.rates = nil
			for i := 0; i < count && 8+3*i+3 <= n; i++ {
				f.rates = append(f.rates, le24(d[8+3*i:]))
			}
		case d[1] == 5 && n >= 7 && sub == 2 && fits && pcm && d[2]&0x80 == 0 && d[3]&3 == 1:
			f.endpoint, f.maxPacket, f.interval = d[2], int(d[4])|int(d[5]&7)<<8, d[6]
		case d[1] == 0x25 && n >= 4 && sub == 2 && f.endpoint != 0 && d[2] == 1:
			f.setRate = d[3]&1 != 0
			list = append(list, f)
			f.endpoint = 0
		}
	}
	for i := range list {
		if list[i].control == at {
			list[i].unit = control
		}
	}
	return list
}

// nearest returns the rate that a format offers closest to the one wanted.
func (f *format) nearest(want int) int {
	if len(f.rates) == 0 {
		return 0
	}
	if f.between {
		return min(max(want, f.rates[0]), f.rates[len(f.rates)-1])
	}
	best := f.rates[0]
	for _, r := range f.rates {
		if max(r-want, want-r) < max(best-want, want-best) {
			best = r
		}
	}
	return best
}

// pacer says how many frames go into each packet, so that the rate is right in
// the long run.
type pacer struct{ rate, perSecond, rest int }

func (p *pacer) next() int {
	p.rest += p.rate
	n := p.rest / p.perSecond
	p.rest -= n * p.perSecond
	return n
}

// fifo holds samples until they are sent.
type fifo struct {
	b       []int16 // stereo
	at, len int
}

func (q *fifo) put(s []int16) int {
	n := min(len(s), len(q.b)-q.len)
	to := (q.at + q.len) % len(q.b)
	if k := copy(q.b[to:], s[:n]); k < n {
		copy(q.b, s[k:n])
	}
	q.len += n
	return n
}

// take writes up to len(out)/2 samples as bytes, and zeros where there are none.
func (q *fifo) take(out []byte) int {
	n := min(len(out)/2, q.len)
	for i := range n {
		v := q.b[q.at]
		out[2*i], out[2*i+1] = byte(v), byte(v>>8)
		if q.at++; q.at == len(q.b) {
			q.at = 0
		}
	}
	clear(out[2*n:])
	q.len -= n
	return n
}

// cut throws away all but the next keep samples, which fade out. It returns how
// many went.
func (q *fifo) cut(keep int) int {
	keep = min(keep, q.len) &^ 1
	gone := q.len - keep
	q.len = keep
	for i := range keep {
		p := &q.b[(q.at+i)%len(q.b)]
		*p = int16(int(*p) * (keep - i/2*2) / keep)
	}
	return gone
}
