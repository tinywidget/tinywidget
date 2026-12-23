//go:build esp32p4

package main

import (
	"errors"
	"machine"
	"time"
	"unsafe"

	"tinygo_gui_playground/p4/dsi"
	"tinygo_gui_playground/p4/st7701"
	"tinygo_gui_playground/ppa"
	"tinygo_gui_playground/ui"
)

// This file repeats what the playground's cmd/scrolllist does to set up the
// board. In milestone 1 it becomes the toolkit's board backend.

// TinyGo 0.45.0 tries to start the PSRAM once, which often fails here.
//
//go:linkname startPSRAM runtime.startPSRAM
func startPSRAM()

var (
	pixels []uint16
	taken  uintptr
)

func usePSRAM() {
	tries := 1
	for ; len(machine.PSRAM()) == 0; tries++ {
		if tries == 50 {
			check("PSRAM", errors.New("did not start"))
		}
		time.Sleep(10 * time.Millisecond)
		startPSRAM()
	}
	println("ok   PSRAM, tries:", tries)
	ram := machine.PSRAM()
	pixels = unsafe.Slice((*uint16)(unsafe.Pointer(&ram[0])), len(ram)/2)
}

// take cuts a canvas from the PSRAM, starting on a cache line.
func take(w, h int) ui.Canvas {
	const line = 64
	base := uintptr(unsafe.Pointer(&pixels[0]))
	at := (base+taken+line-1)&^(line-1) - base
	taken = at + uintptr(w*h*2)
	return ui.Canvas{Pix: pixels[at/2:][:w*h], W: w, H: h}
}

// blitter copies with the 2D-DMA.
type blitter struct{}

func (blitter) Copy(dst ui.Canvas, dx, dy int, src ui.Canvas, sx, sy, w, h int) error {
	return ppa.Copy(ppa.DMA, ppa.Image(dst), dx, dy, ppa.Image(src), sx, sy, w, h)
}

func (blitter) Drawn(c ui.Canvas) { writeBack(c) }

func writeBack(c ui.Canvas) {
	machine.CacheWriteBack(uintptr(unsafe.Pointer(&c.Pix[0])), uintptr(c.W*c.H*2))
}

func forget(c ui.Canvas) {
	machine.CacheInvalidate(uintptr(unsafe.Pointer(&c.Pix[0])), uintptr(c.W*c.H*2))
}

func startDisplay(fb []uint16) *dsi.Video {
	const reset, backlight = machine.GPIO5, machine.GPIO23
	backlight.Configure(machine.PinConfig{Mode: machine.PinOutput})
	backlight.Low()
	reset.Configure(machine.PinConfig{Mode: machine.PinOutput})
	check("LDO3", machine.LDOConfigure(machine.LDO3, 2500))
	bus, err := dsi.Open(dsi.JC4880P443)
	check("DSI", err)
	video, err := bus.NewVideo(fb)
	check("video", err)
	reset.Low()
	time.Sleep(10 * time.Millisecond)
	reset.High()
	time.Sleep(120 * time.Millisecond)
	check("panel init", st7701.Init(bus, st7701.GuitionInit, 0x00, st7701.RGB565))
	video.Start()
	check("display on", st7701.DisplayOn(bus))
	dsi.WaitFrame()
	backlight.High()
	println("ok   display")
	return video
}

// check stops the program if err is set, repeating the message.
func check(what string, err error) {
	for err != nil {
		println("FAIL", what+":", err.Error())
		time.Sleep(time.Second)
	}
}
