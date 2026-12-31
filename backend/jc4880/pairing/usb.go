//go:build esp32p4 && usb

package main

import (
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/usb"
)

func init() {
	wired = func(in *input.Devices) error {
		c, err := usb.Open()
		if err != nil {
			return err
		}
		h := usb.New(c)
		h.OnError = func(what string, err error) { println("usb:", what+":", err.Error()) }
		h.Run(in) // for good
		return nil
	}
}
