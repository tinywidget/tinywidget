// screenshots makes the README's pictures from the examples. Run it from the
// repository's folder:
//
//	go run ./tools/screenshots
package main

import (
	"flag"
	"log"
	"path/filepath"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/examples/elements"
	"github.com/tinywidget/tinywidget/examples/form"
	"github.com/tinywidget/tinywidget/examples/gallery"
	"github.com/tinywidget/tinywidget/examples/wifi"
	"github.com/tinywidget/tinywidget/widgettest"
)

// radio is the pretend one, with ordinary names.
type radio struct{ wifi.Fake }

func (*radio) Scan() ([]wifi.Network, error) {
	return []wifi.Network{
		{SSID: "Home", Signal: -48, Secure: true}, {SSID: "Workshop", Signal: -58, Secure: true},
		{SSID: "Café Zürich", Signal: -63}, {SSID: "Guest", Signal: -71},
		{SSID: "Printer", Signal: -78, Secure: true}, {SSID: "Neighbours", Signal: -86, Secure: true},
	}, nil
}

func main() {
	dir := flag.String("o", "docs", "folder to write to")
	flag.Parse()
	for _, p := range []struct {
		name string
		root tw.Widget
		do   func(s *widgettest.Screen, app *tw.App)
	}{
		{"gallery", gallery.New(), func(*widgettest.Screen, *tw.App) {}},
		{"dialog", gallery.New(), func(s *widgettest.Screen, app *tw.App) { s.TapAt(200, 170) }},
		{"dark", gallery.New(), func(s *widgettest.Screen, app *tw.App) {
			s.TapAt(398, 272) // the switch
			app.ShowSnackBar("A message for four seconds")
		}},
		{"list", elements.New(), func(s *widgettest.Screen, app *tw.App) {
			s.TapAt(420, 230)
			s.TapAt(420, 445)
		}},
		{"keyboard", form.New(), func(s *widgettest.Screen, app *tw.App) {
			s.TapAt(200, 220)
			s.Wait(time.Second)
			app.Type("Ada Lovelace")
		}},
		{"wifi", wifi.New(&radio{}), func(s *widgettest.Screen, app *tw.App) {
			time.Sleep(200 * time.Millisecond) // the pretend radio has its own goroutine
		}},
	} {
		s := widgettest.NewScreen(480, 800)
		app := s.Start(p.root)
		s.Wait(100 * time.Millisecond)
		p.do(s, app)
		s.Wait(500 * time.Millisecond)
		if err := s.SavePNG(filepath.Join(*dir, p.name+".png")); err != nil {
			log.Fatal(err)
		}
	}
}
