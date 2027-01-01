package audio

// Button is a button on a loudspeaker.
type Button uint16

// The numbers are those of USB's "consumer" page.
const (
	Louder   Button = 0xE9
	Softer   Button = 0xEA
	Mute     Button = 0xE2
	PlayStop Button = 0xCD
	Next     Button = 0xB5
	Previous Button = 0xB6
)

// field is a place in a report that tells about buttons.
type field struct {
	report uint8 // the first byte of its reports, or 0 if they have no number
	bit    int   // where it begins, after that byte
	size   int   // in bits
	// A field with one bit is for the button. A bigger one holds the number of
	// the button that is down, counted so that base is 0.
	button Button
	array  bool
	base   int
}

// parseHID finds the buttons in a report descriptor.
func parseHID(b []byte) (list []field) {
	var page, size, count, low, report int
	var usages []int
	var first, last int
	at := map[int]int{} // how long each report is so far
	for len(b) > 0 {
		kind := b[0] & 0xFC
		n := int(b[0] & 3)
		if n == 3 {
			n = 4
		}
		if b[0] == 0xFE || len(b) < 1+n { // a long item, which nobody uses, or damaged
			return list
		}
		v := 0
		for i := range n {
			v |= int(b[1+i]) << (8 * i)
		}
		b = b[1+n:]
		switch kind {
		case 0x04:
			page = v
		case 0x14:
			low = v
		case 0x74:
			size = v
		case 0x84:
			report = v
		case 0x94:
			count = v
		case 0x08:
			usages = append(usages, v)
		case 0x18:
			first = v
		case 0x28:
			last = v
			for u := first; u <= last && len(usages) < 1024; u++ {
				usages = append(usages, u)
			}
		case 0x80: // input
			if size < 1 || size > 32 || count < 1 || count > 1024 {
				return list
			}
			for i := range count {
				f := field{report: uint8(report), bit: at[report] + i*size, size: size}
				switch {
				case v&1 != 0 || page != 0x0C || len(usages) == 0: // padding, or something else
					continue
				case v&2 == 0:
					f.array, f.base = true, usages[0]-low
				case size == 1:
					f.button = Button(usages[min(i, len(usages)-1)])
				default: // a knob
					continue
				}
				list = append(list, f)
			}
			at[report] += size * count
			usages, first, last = nil, 0, 0
		case 0x90, 0xB0, 0xA0, 0xC0:
			usages, first, last = nil, 0, 0
		}
	}
	return list
}

// pressed returns the button that a report says is down, or 0.
func pressed(list []field, report []byte) Button {
	for _, f := range list {
		b := report
		if f.report != 0 {
			if len(b) == 0 || b[0] != f.report {
				continue
			}
			b = b[1:]
		}
		v := 0
		for i := range f.size {
			at := f.bit + i
			if at/8 >= len(b) {
				v = 0
				break
			}
			v |= int(b[at/8]>>(at%8)&1) << i
		}
		switch {
		case v == 0:
		case f.array:
			return Button(f.base + v)
		default:
			return f.button
		}
	}
	return 0
}
