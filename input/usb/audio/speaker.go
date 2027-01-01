package audio

import (
	"errors"
	"sync"
	"time"

	"github.com/tinywidget/tinywidget/input/usb"
)

// ErrNone says that a device isn't a loudspeaker that this package knows.
var ErrNone = errors.New("audio: not a loudspeaker for 16-bit stereo sound")

const (
	// ahead is how long the sound is that the controller has. Other goroutines
	// can keep the processor for that long without a gap.
	ahead = 160 * time.Millisecond
	fade  = 10 * time.Millisecond
)

// Speaker plays sound. It goes on all the time, with silence if there is nothing
// to play, because many devices crackle when the sound starts and stops.
//
// It follows its own clock. Devices that want to set the pace (the
// "asynchronous" ones) play too, but may skip a little now and then.
type Speaker struct {
	Name string

	dev    *usb.Connected
	f      format
	rate   int
	sender usb.Sender
	pace   pacer
	pieces int // that go ahead

	mu     sync.Mutex // guards the fields below
	q      fifo
	sent   []int // frames of sound, not silence, in the pieces on their way
	head   int   // the oldest of them
	count  int
	gaps   int
	packet []byte
}

// Is returns whether Open would take a device.
func Is(d *usb.Connected) bool { return d.Speed() == usb.Full && len(parse(d.Config())) > 0 }

// Open gets a loudspeaker ready. Call it in usb.Host.OnDevice. The rate, in frames a
// second, is the nearest one that it knows. Stock is how many frames Write can
// hand over before they are played.
func Open(d *usb.Connected, rate, stock int) (*Speaker, error) {
	if !Is(d) {
		return nil, ErrNone
	}
	const perSecond = 1000
	var f format
	best := 0
	for _, o := range parse(d.Config()) {
		r := o.nearest(rate)
		if r > 0 && (best == 0 || max(r-rate, rate-r) < max(best-rate, rate-best)) {
			f, best = o, r
		}
	}
	if best == 0 {
		return nil, ErrNone
	}
	if f.interval > 1 {
		return nil, errors.New("audio: it doesn't take sound every millisecond")
	}
	if (best+perSecond-1)/perSecond*4 > f.maxPacket {
		return nil, errors.New("audio: the packets are too small for the rate")
	}
	if err := d.SetInterface(f.stream, f.choice); err != nil {
		return nil, err
	}
	if f.setRate {
		r := [3]byte{byte(best), byte(best >> 8), byte(best >> 16)}
		// Some refuse this, and have only one rate.
		if err := d.ControlOut(0x22, 1, 0x0100, uint16(f.endpoint), r[:]); err != nil && err != usb.ErrStall {
			return nil, err
		}
	}
	s := &Speaker{Name: d.Name(), dev: d, f: f, rate: best, pace: pacer{rate: best, perSecond: perSecond},
		pieces: int(ahead / time.Millisecond), q: fifo{b: make([]int16, 2*stock)}, packet: make([]byte, f.maxPacket)}
	s.sent = make([]int, s.pieces)
	s.unmute()
	var err error
	s.sender, err = d.OpenSender(f.endpoint, (best+perSecond-1)/perSecond*4, s.pieces)
	if err != nil {
		return nil, err
	}
	go func() {
		for !d.Gone() {
			s.Feed()
			time.Sleep(5 * time.Millisecond)
		}
	}()
	return s, nil
}

// unitRequest talks to the unit for the volume: what is 1 for mute and 2 for
// volume.
func (s *Speaker) unitRequest(get bool, request, what uint8, channel int, b []byte) error {
	value, index := uint16(what)<<8|uint16(channel), uint16(s.f.unit.id)<<8|uint16(s.f.control)
	if get {
		n, err := s.dev.ControlIn(0x21, request, value, index, b)
		if err == nil && n < len(b) {
			err = usb.ErrNAK
		}
		return err
	}
	return s.dev.ControlOut(0x21, request, value, index, b)
}

// unmute turns the sound on, where it can be off.
func (s *Speaker) unmute() {
	for i := range 32 {
		if s.f.unit.mute>>i&1 != 0 {
			s.unitRequest(false, 1, 1, i, []byte{0})
		}
	}
}

// Volume, which like SetVolume has to be called where Open may be, returns the
// device's own volume and its limits in decibels, times 256.
// ok is false if it has none.
func (s *Speaker) Volume() (now, low, high int, ok bool) {
	for i := range 32 {
		if s.f.unit.volume>>i&1 == 0 {
			continue
		}
		var v [3]int
		for k, request := range [...]uint8{0x81, 0x82, 0x83} {
			var b [2]byte
			if s.unitRequest(true, request, 2, i, b[:]) != nil {
				return 0, 0, 0, false
			}
			v[k] = int(int16(uint16(b[0]) | uint16(b[1])<<8))
		}
		return v[0], v[1], v[2], true
	}
	return 0, 0, 0, false
}

// SetVolume sets the device's own volume, in decibels times 256.
func (s *Speaker) SetVolume(v int) error {
	for i := range 32 {
		if s.f.unit.volume>>i&1 != 0 {
			if err := s.unitRequest(false, 1, 2, i, []byte{byte(v), byte(v >> 8)}); err != nil {
				return err
			}
		}
	}
	return nil
}

// Rate is how many frames it plays in a second.
func (s *Speaker) Rate() int { return s.rate }

// Gone returns whether it was disconnected.
func (s *Speaker) Gone() bool { return s.dev.Gone() }

// Feed hands sound over to the controller. It happens by itself every few
// milliseconds. Call it too where a program works for long without a break.
func (s *Speaker) Feed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feed()
}

func (s *Speaker) feed() {
	if s.dev.Gone() {
		return
	}
	waiting := s.sender.Waiting()
	if waiting == 0 && s.count > 1 {
		s.gaps++
	}
	for s.count > waiting {
		s.head = (s.head + 1) % len(s.sent)
		s.count--
	}
	more := false
	for s.count < s.pieces {
		b := s.packet[:4*s.pace.next()]
		n := s.q.take(b) / 2
		if !s.sender.Send(b) {
			break
		}
		s.sent[(s.head+s.count)%len(s.sent)] = n
		s.count++
		more = true
	}
	if more {
		s.sender.Start()
	}
}

// Free is how many frames Write can take.
func (s *Speaker) Free() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return (len(s.q.b) - s.q.len) / 2
}

// Write adds stereo sound, left before right, and returns how many frames it
// took. It doesn't wait.
func (s *Speaker) Write(samples []int16) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.q.put(samples[:len(samples)&^1]) / 2
}

// Queued is how many frames from Write haven't been played yet.
func (s *Speaker) Queued() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feed()
	n := s.q.len / 2
	for i := range s.count {
		n += s.sent[(s.head+i)%len(s.sent)]
	}
	return n
}

// Drop fades out and throws the rest away. It returns how many frames won't be
// heard. What the controller has already is played.
func (s *Speaker) Drop() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.q.cut(2*s.rate*int(fade/time.Millisecond)/1000) / 2
}

// Trouble returns how often the sound was interrupted because nobody called Feed
// in time, and how many packets weren't sent well.
func (s *Speaker) Trouble() (gaps, failed int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gaps, s.sender.Failed()
}
