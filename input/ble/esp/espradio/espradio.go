//go:build esp32 || esp32c3 || esp32c6 || esp32s3

// Package espradio is Bluetooth for the chips of Espressif that have a radio
// of their own: ESP32, ESP32-C3, ESP32-C6 and ESP32-S3.
//
//	t, err := espradio.Open()
//	h := ble.New(t)
package espradio

import (
	"errors"

	radio "tinygo.org/x/espradio"

	"github.com/tinywidget/tinywidget/input/ble/esp/internal/stream"
)

var errShort = errors.New("ble/espradio: the radio didn't take a packet")

// Transport is a ble.Transport.
type Transport struct{ stream.Reader }

// Open starts the radio.
func Open() (*Transport, error) {
	if err := radio.BLEInit(); err != nil {
		return nil, err
	}
	return &Transport{stream.Reader{From: radio.VHCITransport{}}}, nil
}

// Send gives a packet to the radio.
func (t *Transport) Send(p []byte) error {
	n, err := radio.VHCITransport{}.Write(p)
	if err == nil && n < len(p) {
		err = errShort
	}
	return err
}
