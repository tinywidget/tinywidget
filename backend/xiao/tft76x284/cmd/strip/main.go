//go:build xiao_rp2350

// strip runs the app of backend/xiao/strip on the XIAO. From the folder of
// tinywidget:
//
//	tinygo flash -target=xiao-rp2350 ./backend/xiao/tft76x284/cmd/strip
//
// The first time, hold BOOT while you plug the board in. If a TCS34725 light
// sensor is connected, the page shows what it measures. Any key sent over USB
// serial prints statistics.
package main

import (
	"machine"
	"math"
	"runtime"
	"strconv"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/xiao/strip"
	"github.com/tinywidget/tinywidget/backend/xiao/tft76x284"
	"github.com/tinywidget/tinywidget/paint"
)

func main() {
	board, err := tft76x284.Open()
	if err != nil {
		stop(err)
	}
	sensor, sensorErr := tft76x284.OpenLight()
	_, h := board.Size()
	page := strip.New(h)
	app := tw.NewApp(board, nil, page.Widget)
	app.SetTheme(&tw.Dark)
	var worst time.Duration
	var measured time.Time
	var reading tft76x284.LightReading
	for {
		if sensor != nil && time.Since(measured) > 200*time.Millisecond {
			measured = time.Now()
			if r, ok, err := sensor.Read(); err != nil {
				page.Lux.Set("Sensor gone")
				page.Kelvin.Set("")
			} else if ok {
				reading = r
				show(page, r)
			}
		}
		page.Tick(time.Now())
		start, sent := time.Now(), board.Stats.Sending
		drawn, err := app.Step()
		if err != nil {
			stop(err)
		}
		if drawn {
			worst = max(worst, time.Since(start)-(board.Stats.Sending-sent))
		} else {
			time.Sleep(2 * time.Millisecond)
		}
		if machine.Serial.Buffered() > 0 {
			machine.Serial.ReadByte()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			println("shown", board.Stats.Shown, "pixels", board.Stats.Sent,
				"sending us", board.Stats.Sending.Microseconds(), "longest", board.Stats.Longest.Microseconds(),
				"round without sending, longest us", worst.Microseconds(), "heap", m.HeapInuse, "of", m.HeapSys)
			if sensor == nil {
				println("light sensor:", sensorErr.Error())
			} else {
				println("light sensor: RGB", reading.R, reading.G, reading.B,
					"lux", reading.Lux, "K", reading.Kelvin, "too light", reading.TooLight)
			}
		}
	}
}

// show puts a measurement on the screen. The patch is as light as it can be, so
// that it shows the colour also in the dark.
func show(l *strip.Strip, r tft76x284.LightReading) {
	if r.TooLight {
		l.Lux.Set("Too light")
		l.Kelvin.Set("")
		return
	}
	l.Lux.Set(strconv.Itoa(r.Lux) + " lux")
	if r.Kelvin > 0 {
		l.Kelvin.Set(strconv.Itoa(r.Kelvin/50*50) + " K")
	} else {
		l.Kelvin.Set("Too dark for a colour")
	}
	if top := float64(max(r.R, r.G, r.B)); top > 0 {
		part := func(n int) uint8 { return uint8(255 * math.Pow(float64(n)/top, 1/2.2)) }
		l.Color.Set(paint.RGB(part(r.R), part(r.G), part(r.B)))
	}
}

func stop(err error) {
	for {
		println("FAIL", err.Error())
		time.Sleep(time.Second)
	}
}
