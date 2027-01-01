//go:build esp32p4

// Command audiotest plays soft tones on a USB loudspeaker: left, right, both. Then
// it shows whether anything was lost. The display stays black.
package main

import (
	"fmt"
	"math"
	"time"

	"github.com/tinywidget/tinywidget/backend/jc4880"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/input/usb"
	"github.com/tinywidget/tinywidget/input/usb/audio"
)

func main() {
	time.Sleep(2 * time.Second)
	if _, err := jc4880.Open(); err != nil { // for the processor's speed, and as in an app
		println("FAIL", err.Error())
	}
	c, err := usb.Open()
	for err != nil {
		println("FAIL", err.Error())
		time.Sleep(time.Second)
	}
	h := usb.New(c)
	h.OnError = func(what string, err error) { println("usb:", what+":", err.Error()) }
	h.OnDevice = func(d *usb.Connected) {
		println("found", d.Name(), "loudspeaker:", audio.Is(d))
		if !audio.Is(d) {
			return
		}
		s, err := audio.Open(d, 48000, 6000)
		if err != nil {
			println("FAIL", err.Error())
			return
		}
		println("buttons:", s.Buttons(func(b audio.Button) { fmt.Printf("button %#x\n", b) }))
		now, low, high, ok := s.Volume()
		fmt.Printf("%d frames a second, volume %d of %d to %d dB/256, %v\n", s.Rate(), now, low, high, ok)
		go play(s)
	}
	go h.Run(&input.Devices{})
	for println("waiting for a loudspeaker"); ; time.Sleep(time.Hour) {
	}
}

func play(s *audio.Speaker) {
	start, total := time.Now(), 0
	for i, t := range []struct {
		name        string
		period      int // in frames
		left, right int
	}{{"left", 109, 1, 0}, {"right", 87, 0, 1}, {"both", 73, 1, 1}} {
		println("tone", i+1, t.name)
		wave := make([]int, t.period)
		for k := range wave {
			wave[k] = int(2500 * math.Sin(2*math.Pi*float64(k)/float64(t.period)))
		}
		frames := 2 * s.Rate()
		var b [512]int16
		for at := 0; at < frames; at += len(b) / 2 {
			for k := range len(b) / 2 {
				n := at + k
				v := wave[n%t.period] * min(2000, n, max(frames-n, 0)) / 2000
				b[2*k], b[2*k+1] = int16(v*t.left), int16(v*t.right)
			}
			for s.Free() < len(b)/2 && !s.Gone() {
				time.Sleep(5 * time.Millisecond)
			}
			total += s.Write(b[:])
		}
	}
	for s.Queued() > 0 && !s.Gone() {
		time.Sleep(time.Millisecond)
	}
	gaps, failed := s.Trouble()
	fmt.Printf("%d frames in %d ms, should be %d; gaps %d, packets with errors %d\n", total,
		time.Since(start).Milliseconds(), total*1000/s.Rate(), gaps, failed)
}
