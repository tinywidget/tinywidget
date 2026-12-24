//go:build esp32p4

// coexist checks that the display and Wi-Fi of the Guition JC4880P443C work
// at the same time (milestone 0). A list scrolls by itself. After 20 seconds
// a goroutine starts the ESP32-C6 and scans for networks without a break.
// Every 5 seconds a line on USB serial compares the two:
//
//	tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 .
package main

import (
	"runtime"
	"time"

	hosted "github.com/tinywidget/tiny_esp_hosted"
	"github.com/tinywidget/tiny_esp_hosted/jc4880"
	"tinygo_gui_playground/p4/dsi"
	"tinygo_gui_playground/ppa"
	"tinygo_gui_playground/scroll"
	"tinygo_gui_playground/ui"
)

const (
	wifiAfter = 20 * time.Second
	reportGap = 5 * time.Second
)

// wifi is written by the Wi-Fi goroutine and read by the display loop. That
// needs no lock: goroutines only switch where one waits.
var wifi struct {
	state         string
	scans, failed int
	networks      int
	scanTime      time.Duration
	host          *hosted.Host
}

func main() {
	time.Sleep(2 * time.Second) // let the USB serial port come back
	println("coexist: start")
	usePSRAM()

	front, back := take(ui.ScreenW, ui.ScreenH), take(ui.ScreenW, ui.ScreenH)
	ppa.Configure()
	var b blitter
	list := ui.NewList(b, ui.RowH, len(ui.Elements),
		take(ui.ScreenW, ui.CacheRows*ui.RowH), take(ui.ScreenW, ui.RowH), take(4, ui.ListH),
		ui.Background, ui.Bar, ui.DrawElement)
	wifi.state = "off"
	for _, c := range []ui.Canvas{front, back} {
		c.Fill(0, 0, c.W, c.H, ui.Background)
		ui.DrawHeader(c, "Wi-Fi off")
		writeBack(c)
		forget(c)
	}
	video := startDisplay(front.Pix)
	measureGC("display only")

	pos := &scroll.Scroller{Content: float32(list.Height()), View: ui.ListH}
	begin := time.Now()
	last, lastShow, lastReport := begin, begin, begin
	shown0, under0 := dsi.Stats()
	var (
		frames, frame, late int
		worstWork, worstGap time.Duration
		headerStale         int
		started             bool
		finger              finger
		wasDown             bool
	)
	for {
		start := time.Now()
		dt := float32(start.Sub(last).Seconds())
		last = start
		if !started && start.Sub(begin) > wifiAfter {
			started = true
			go runWiFi()
		}

		down, y := finger.at(frame)
		frame++
		switch {
		case down && !wasDown:
			pos.Press(y)
		case down:
			pos.Move(y)
		case wasDown:
			pos.Release()
		}
		wasDown = down
		before := pos.Offset()
		pos.Step(min(dt, 0.05))
		offset := pos.Offset()

		check("copy", list.Draw(b, back, ui.HeaderH, ui.ListH, offset))
		if headerStale > 0 {
			headerStale--
			ui.DrawHeader(back, "Wi-Fi "+wifi.state+", scans "+ui.Itoa(wifi.scans)+", networks "+ui.Itoa(wifi.networks))
			writeBack(back.Rows(0, ui.HeaderH))
		}
		list.Prefetch(b, ui.ListH, offset, offset-before)
		worstWork = max(worstWork, time.Since(start))

		check("show", video.Show(back.Pix))
		front, back = back, front
		now := time.Now()
		gap := now.Sub(lastShow)
		lastShow = now
		worstGap = max(worstGap, gap)
		if gap > 25*time.Millisecond { // one and a half frames
			late++
		}
		frames++

		if now.Sub(lastReport) >= reportGap {
			shown, under := dsi.Stats()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			var s hosted.Stats
			if wifi.host != nil {
				s = wifi.host.Stats()
			}
			println(int(now.Sub(begin).Seconds()), "s wifi", wifi.state,
				"| drawn", frames, "of", shown-shown0, "late", late,
				"worst work us", worstWork.Microseconds(), "worst gap us", worstGap.Microseconds(),
				"underruns", under-under0,
				"| scans", wifi.scans, "failed", wifi.failed, "networks", wifi.networks,
				"scan ms", wifi.scanTime.Milliseconds(), "rx errors", s.RxErrors,
				"| heap used", m.HeapInuse, "of", m.HeapSys, "gcs", m.NumGC)
			// Printing takes a while; don't count it as a frame.
			lastReport, lastShow, last = time.Now(), time.Now(), time.Now()
			shown0, under0 = dsi.Stats()
			frames, late, worstWork, worstGap = 0, 0, 0, 0
			headerStale = 2
		}
	}
}

func runWiFi() {
	wifi.state = "starting"
	h, err := jc4880.Open()
	if err == nil {
		wifi.host = h
		err = h.StartStation()
	}
	if err != nil {
		println("FAIL wifi start:", err.Error())
		wifi.state = "failed"
		return
	}
	measureGC("display and Wi-Fi")
	wifi.state = "scanning"
	for {
		start := time.Now()
		aps, err := h.Scan(20)
		wifi.scanTime = time.Since(start)
		if err != nil {
			println("FAIL scan:", err.Error())
			wifi.failed++
			if h.Err() != nil {
				wifi.state = "dead"
				return
			}
			time.Sleep(time.Second)
			continue
		}
		wifi.scans++
		wifi.networks = len(aps)
		time.Sleep(200 * time.Millisecond)
	}
}

// measureGC times full collections. Nothing else runs during one, so this is
// how long the screen can stutter.
func measureGC(when string) {
	var worst time.Duration
	for range 5 {
		start := time.Now()
		runtime.GC()
		worst = max(worst, time.Since(start))
	}
	println("     garbage collection,", when+":", worst.Microseconds(), "us")
}

// finger flicks through the list, up twice and then down twice.
type finger struct{}

func (finger) at(frame int) (down bool, y float32) {
	t := frame % 100
	if t >= 20 {
		return false, 0
	}
	if frame/100%4 < 2 {
		return true, float32(700 - t*30)
	}
	return true, float32(200 + t*30)
}
