//go:build esp32p4

// Package radio is the Wi-Fi of the Guition JC4880P443C for examples/wifi:
// an ESP32-C6 that runs Espressif's ESP-Hosted. The drivers and the TCP/IP
// stack come from github.com/tinywidget/tiny_esp_hosted.
package radio

import (
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	hosted "github.com/tinywidget/tiny_esp_hosted"
	"github.com/tinywidget/tiny_esp_hosted/jc4880"
	"github.com/tinywidget/tiny_esp_hosted/netlink"

	"github.com/tinywidget/tinywidget/examples/wifi"
)

// Radio is a wifi.Radio.
type Radio struct {
	host *hosted.Host
	link *netlink.Link

	mu      sync.Mutex // guards what follows
	status  wifi.Status
	changed func()
}

var errOff = errors.New("the radio is off")

// open starts the C6, if it isn't running yet.
func (r *Radio) open() error {
	if r.link != nil {
		return nil
	}
	h, err := jc4880.Open()
	if err != nil {
		return err
	}
	// One connection is enough for Test, and saves memory.
	link, err := netlink.New(h, netlink.Config{Hostname: "tinywidget", TCPConns: 1, UDPConns: 1, OnChange: r.follow})
	if err != nil {
		h.Close()
		return err
	}
	r.host, r.link = h, link
	return nil
}

// follow runs on one of the link's goroutines, so it must not wait.
func (r *Radio) follow(s netlink.Status) {
	to := wifi.Status{SSID: s.SSID}
	switch s.State {
	case netlink.Connecting:
		to.State = wifi.Connecting
	case netlink.Connected:
		to.State = wifi.Connected
	case netlink.Reconnecting:
		to.State = wifi.Reconnecting
	case netlink.Failed:
		to.State = wifi.Failed
	}
	if s.Addr.IsValid() {
		to.IP = s.Addr.String()
	}
	if s.Gateway.IsValid() {
		to.Gateway = s.Gateway.String()
	}
	r.mu.Lock()
	r.status = to
	changed := r.changed
	r.mu.Unlock()
	if changed != nil {
		changed()
	}
}

func (r *Radio) Status() wifi.Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status
}

func (r *Radio) OnChange(f func()) {
	r.mu.Lock()
	r.changed = f
	r.mu.Unlock()
}

func (r *Radio) Scan() ([]wifi.Network, error) {
	if err := r.open(); err != nil {
		return nil, err
	}
	aps, err := r.host.Scan(30)
	if err != nil {
		return nil, err
	}
	list := make([]wifi.Network, len(aps))
	for i, ap := range aps {
		list[i] = wifi.Network{SSID: ap.SSID, Signal: int(ap.RSSI), Secure: ap.Auth != 0}
	}
	return list, nil
}

func (r *Radio) Connect(ssid, password string) error {
	if err := r.open(); err != nil {
		return err
	}
	err := r.link.Connect(ssid, password)
	var refused *hosted.ConnectError
	switch {
	case errors.Is(err, netlink.ErrNoAddress):
		return wifi.ErrNoAddress
	case errors.As(err, &refused):
		// ESP-IDF's wifi_err_reason_t
		switch refused.Reason {
		case 201, 210, 211, 212: // no such network, or none that fits
			return wifi.ErrNotFound
		case 2, 14, 15, 202, 204: // the handshake with the password failed
			if password != "" {
				return wifi.ErrPassword
			}
		}
	}
	return err
}

func (r *Radio) Disconnect() error {
	if r.link == nil {
		return nil
	}
	return r.link.Disconnect()
}

func (r *Radio) Signal() (int, error) {
	if r.host == nil {
		return 0, errOff
	}
	ap, err := r.host.AccessPoint()
	return int(ap.RSSI), err
}

// Test looks up a name and loads a small page.
func (r *Radio) Test() (string, error) {
	if r.link == nil {
		return "", errOff
	}
	start := time.Now()
	c, err := net.Dial("tcp", "example.com:80")
	if err != nil {
		return "", err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(c, "GET / HTTP/1.0\r\nHost: example.com\r\n\r\n"); err != nil {
		return "", err
	}
	n, err := io.Copy(io.Discard, c)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", errors.New("example.com sent nothing")
	}
	return "Loaded " + strconv.Itoa(int(n)) + " bytes from example.com in " +
		strconv.Itoa(int(time.Since(start).Milliseconds())) + " ms", nil
}
