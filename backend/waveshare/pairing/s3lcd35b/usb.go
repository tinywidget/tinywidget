//go:build esp32s3 && usb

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
		usb.New(c).Run(in) // for good
		return nil
	}
}
