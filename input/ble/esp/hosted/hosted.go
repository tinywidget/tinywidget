// Package hosted is Bluetooth for a chip without a radio, such as the
// ESP32-P4, by an ESP32-C6 beside it that runs Espressif's ESP-Hosted.
//
//	c6, err := jc4880.Open() // of tiny_esp_hosted
//	t, err := hosted.New(c6)
//	h := ble.New(t)
//
// Wi-Fi can use the same C6 at the same time.
package hosted

import (
	"errors"
	"sync"

	esp "github.com/tinywidget/tiny_esp_hosted"
)

var errFull = errors.New("ble/hosted: packets were lost, because nobody read them")

// Transport is a ble.Transport.
type Transport struct {
	c6 *esp.Host

	mu    sync.Mutex
	queue []byte // packets, each with its length in two bytes in front
	first int    // where the next one starts
	lost  int
}

// most is how many bytes can wait. That is more than a second of a busy place.
const most = 16 << 10

// New switches Bluetooth of the C6 on.
func New(c6 *esp.Host) (*Transport, error) {
	t := &Transport{c6: c6}
	c6.OnHCI = t.take
	if err := c6.StartBluetooth(); err != nil {
		return nil, err
	}
	return t, nil
}

// take runs on the C6's goroutine.
func (t *Transport) take(p []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.first > 0 && len(t.queue)+2+len(p) > cap(t.queue) {
		t.queue = t.queue[:copy(t.queue, t.queue[t.first:])]
		t.first = 0
	}
	// What was heard while scanning is said again. The rest is needed.
	advert := len(p) > 3 && p[0] == 4 && p[1] == 0x3E && p[3] == 2
	if n := len(t.queue) - t.first; n > most || advert && n > most/4 {
		if !advert {
			t.lost++
		}
		return
	}
	t.queue = append(append(t.queue, byte(len(p)), byte(len(p)>>8)), p...)
}

// Receive returns the next packet, or 0 if there is none.
func (t *Transport) Receive(buf []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.first < len(t.queue) {
		q := t.queue[t.first:]
		size := int(q[0]) | int(q[1])<<8
		t.first += 2 + size
		if size <= len(buf) { // no packet for this host is longer
			return copy(buf, q[2:2+size]), nil
		}
	}
	t.queue, t.first = t.queue[:0], 0
	if t.lost > 0 {
		return 0, errFull
	}
	return 0, t.c6.Err()
}

// Send gives a packet to the C6.
func (t *Transport) Send(p []byte) error { return t.c6.SendHCI(p) }
