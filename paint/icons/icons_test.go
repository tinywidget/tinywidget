package icons_test

import (
	"flag"
	"testing"

	"github.com/tinywidget/tinywidget/paint"
	"github.com/tinywidget/tinywidget/paint/icons"
	"github.com/tinywidget/tinywidget/widgettest"
)

var save = flag.String("png", "", "write a picture of the icons to this file")

func TestIcons(t *testing.T) {
	all := []*paint.Icon{icons.ArrowBack, icons.Backspace, icons.Check, icons.Close, icons.ExpandMore, icons.KeyboardReturn,
		icons.Lock, icons.Place, icons.Refresh, icons.Settings, icons.Shift, icons.ShiftLock, icons.Visibility, icons.Wifi1, icons.Wifi2, icons.Wifi3, icons.Wifi4}
	s := widgettest.NewScreen(len(all)*40, 40)
	c := paint.NewCanvas(s.Back(), s.W, s.H)
	c.Fill(c.Clip, paint.Hex(0xFFFFFF))
	for i, icon := range all {
		c.Icon(icon, i*40+4, 4, paint.Hex(0x000000))
		dark := 0
		for y := 4; y < 36; y++ {
			for x := range 32 {
				if s.Back()[y*s.W+i*40+4+x] == 0 {
					dark++
				}
			}
		}
		if dark < 20 || dark > 700 {
			t.Errorf("icon %d has %d dark pixels", i, dark)
		}
	}
	if *save != "" {
		s.Show(nil)
		if err := s.SavePNG(*save); err != nil {
			t.Fatal(err)
		}
	}
}
