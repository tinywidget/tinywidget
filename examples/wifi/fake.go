package wifi

import (
	"errors"
	"sync"
	"time"
)

// Fake is a pretend Radio, for a PC and for tests. The password of its
// networks is "password".
type Fake struct {
	Delay time.Duration // how long a scan takes; 0 is no waiting at all

	mu      sync.Mutex
	status  Status
	changed func()
	scans   int
}

func (f *Fake) wait(times int) { time.Sleep(time.Duration(times) * f.Delay) }

func (f *Fake) Scan() ([]Network, error) {
	f.wait(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scans++
	list := []Network{
		{"Home", -48, true},
		{"Home", -75, true}, // a second access point
		{"Café Zürich", -61, false},
		{"", -66, true},
		{"No addresses here", -70, false},
		{"A name that has 32 letters in it", -74, true},
		{"Lost before you know it", -82, true},
		{"\xff\xfe\x80", -88, true}, // names may be any bytes
		{"日本語", -90, true},
	}
	if f.scans%2 == 0 {
		list = append(list, Network{"Only sometimes", -79, false})
	}
	return list, nil
}

func (f *Fake) set(s Status) {
	f.mu.Lock()
	f.status = s
	changed := f.changed
	f.mu.Unlock()
	if changed != nil {
		changed()
	}
}

func (f *Fake) Connect(ssid, password string) error {
	f.set(Status{State: Connecting, SSID: ssid})
	f.wait(1)
	var err error
	switch ssid {
	case "Home", "A name that has 32 letters in it", "\xff\xfe\x80", "日本語":
		if password != "password" {
			err = ErrPassword
		}
	case "No addresses here":
		f.wait(2)
		err = ErrNoAddress
	case "Lost before you know it":
		err = ErrNotFound
	}
	if err != nil {
		f.set(Status{})
		return err
	}
	f.set(Status{State: Connected, SSID: ssid, IP: "192.168.1.23", Gateway: "192.168.1.1"})
	return nil
}

func (f *Fake) Disconnect() error {
	f.wait(1)
	f.set(Status{})
	return nil
}

func (f *Fake) Signal() (int, error) {
	if f.Status().State != Connected {
		return 0, errors.New("not connected")
	}
	return -50 - time.Now().Second()%8, nil
}

func (f *Fake) Test() (string, error) {
	f.wait(1)
	return "Loaded a page in 120 ms", nil
}

func (f *Fake) Status() Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *Fake) OnChange(changed func()) { f.mu.Lock(); f.changed = changed; f.mu.Unlock() }

// Drop makes the network disappear for a while.
func (f *Fake) Drop() {
	s := f.Status()
	f.set(Status{State: Reconnecting, SSID: s.SSID})
	f.wait(3)
	f.set(s)
}
