# tinywidget

A UI toolkit for TinyGo on microcontrollers with a touchscreen, using
Flutter's widget names and layout rules. The same app runs in a window on a PC
and on the board.

<p align="center">
  <img src="docs/gallery.png" width="30%" alt="Buttons, a checkbox, switches and progress indicators">
  <img src="docs/dialog.png" width="30%" alt="A dialog above a darkened page">
  <img src="docs/dark.png" width="30%" alt="The same page in the dark theme, with a message at the bottom">
</p>
<p align="center">
  <img src="docs/list.png" width="30%" alt="A list of chemical elements with a button in each row">
  <img src="docs/keyboard.png" width="30%" alt="A form with text fields and the on-screen keyboard">
  <img src="docs/wifi.png" width="30%" alt="A list of Wi-Fi networks with signal strength and locks">
</p>

```go
count := tw.NewValue(0)
page := &tw.Center{Child: &tw.Column{
	MainAxisSize: tw.MainAxisMin,
	Children: []tw.Widget{
		&tw.Text{Value: tw.Map(count, strconv.Itoa), Style: tw.DisplayLarge},
		&tw.FilledButton{Label: "Add one", OnPressed: func() { count.Set(count.Get() + 1) }},
	},
}}
```

Unlike in Flutter, an app builds its screen once. `count.Set` redraws just the
text that shows the count.

It is at an early stage. [PLAN.md](PLAN.md) has the measurements, the design
and what comes next.

| Board | Chip | Screen | Package | Target | |
| --- | --- | --- | --- | --- | --- |
| Guition JC4880P443C | ESP32-P4 | 480x800 | `backend/jc4880` | `jc4880p443` | scrolls at the display's 61 frames a second |
| Waveshare ESP32-S3-Touch-LCD-3.5B | ESP32-S3 | 320x480 | `backend/waveshare/s3lcd35b` | `waveshare-s3lcd35b` | scrolls at about 60 frames a second |
| Waveshare ESP32-P4-WIFI6-Touch-LCD-4.3 | ESP32-P4 | 480x800 | `backend/waveshare/p4lcd43` | `waveshare-p4lcd43` | **not tried on the board yet** |

## Try the examples

    git clone https://github.com/tinywidget/tinywidget
    cd tinywidget

You need Go 1.27 and, for the board, TinyGo 0.45. On Linux, the PC window
also needs [Ebitengine's packages](https://ebitengine.org/en/documents/install.html).

    cd backend/desktop
    go run ./cmd/gallery

| Example | Shows |
| --- | --- |
| `counter` | the smallest app |
| `elements` | a long list with a button in each row |
| `form` | text fields and the on-screen keyboard |
| `gallery` | every widget, pages, dialogs, the dark theme |
| `wifi` | networks around, joining one; on the PC a pretend radio, password "password" |

On the Guition board:

    cd backend/jc4880
    tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 ./cmd/gallery

`wifi` is in `backend/jc4880/wifi` instead; flash it from there with `.` in
place of `./cmd/gallery`. Its Wi-Fi driver is
[tiny_esp_hosted](https://github.com/tinywidget/tiny_esp_hosted).

On the Waveshare boards, `gallery` and `form`:

    cd backend/waveshare
    tinygo flash -target=targets/waveshare-s3lcd35b.json -port /dev/ttyACM0 ./s3lcd35b/cmd/gallery

The theme's sizes suit 220 pixels per inch. The 3.5B has 165, so everything
looks larger there and less fits on the screen.

## Your own app

    mkdir myapp && cd myapp
    go mod init myapp

`app.go` is the app itself:

```go
package main

import (
	"strconv"

	tw "github.com/tinywidget/tinywidget"
)

func home() tw.Widget {
	glasses := tw.NewValue(0)
	return &tw.Scaffold{
		AppBar: &tw.AppBar{Title: "Water today"},
		Body: &tw.Center{Child: &tw.Column{
			MainAxisSize: tw.MainAxisMin,
			Spacing:      24,
			Children: []tw.Widget{
				&tw.Text{Value: tw.Map(glasses, strconv.Itoa), Style: tw.DisplayLarge},
				&tw.FilledButton{Label: "One more glass", OnPressed: func() { glasses.Set(glasses.Get() + 1) }},
			},
		}},
	}
}
```

`main_pc.go` shows it in a window:

```go
//go:build !tinygo

package main

import (
	"log"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/desktop"
)

func main() {
	win := desktop.Open("Water today", 480, 800)
	if err := win.Run(tw.NewApp(win, win, home())); err != nil {
		log.Fatal(err)
	}
}
```

`main_board.go` shows it on the board:

```go
//go:build tinygo

package main

import (
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/jc4880"
)

func main() {
	board, err := jc4880.Open()
	if err == nil {
		err = tw.NewApp(board, board, home()).Run()
	}
	for { // only after an error
		println(err.Error())
		time.Sleep(time.Second)
	}
}
```

Then, on the PC:

    go mod tidy
    go run .

And on the board, which needs a copy of the `targets` folder, because TinyGo's
own settings for this chip don't work on this board:

    cp -r "$(go list -m -f '{{.Dir}}' github.com/tinywidget/tinywidget/backend/jc4880)/targets" .
    chmod -R u+w targets
    tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 .

For a Waveshare board, import its package from the table above instead, and
copy the targets from the toolkit's own module:

    cp -r "$(go list -m -f '{{.Dir}}' github.com/tinywidget/tinywidget)/backend/waveshare/targets" .

## How it works

**Layout** is Flutter's: a parent tells its child how big it may be, the child
picks a size, and the parent decides where it goes. Sizes are in pixels. A Row
or Column takes all the room along its direction unless `MainAxisSize` is
`MainAxisMin`.

**Changing content** goes through a `Value`:

| To change | Do |
| --- | --- |
| a text, checkbox, switch, progress bar or field error | `Set` the `Value` it was given |
| whether something is there | put it in a `Visibility` and set its value |
| the rows of a `ListView` | change your data and `ItemCount`, then call `Refresh` |
| any other field of a widget, such as a button's `Label` | set it, then call `MarkLayout` on the widget |

A widget can only be in one place at a time.

**Room:** a ListView or SingleChildScrollView in a Column has to be in an
`Expanded`, or it has no limit to its size, and the app stops with a message.
A long Text in a Row needs an `Expanded` too, or it pushes what comes after it
off the screen. Put forms in a SingleChildScrollView: it moves the field you
type in above the keyboard.

**Pages:** `Push` shows another page and `Pop` goes back; the AppBar of a
pushed page has a back button. `ShowDialog` and `ShowSnackBar` are there too.
All are methods of the `App`, which a widget on the screen finds with `App()`:

```go
page := &tw.Scaffold{AppBar: &tw.AppBar{Title: "Home"}}
page.Body = &tw.Center{Child: &tw.FilledButton{
	Label:     "Settings",
	OnPressed: func() { page.App().Push(settings()) },
}}
```

**Goroutines:** widgets and values belong to the goroutine that runs the app.
Do slow work, such as network requests, in another one, and hand back the
result with `Post`:

```go
app := page.App()
go func() {
	t, err := readTemperature()
	app.Post(func() {
		if err != nil {
			app.ShowSnackBar(err.Error())
			return
		}
		temperature.Set(t)
	})
}()
```

**Themes:** `app.SetTheme(&tw.Dark)`, or a copy of `tw.Light` with your own
colours. `paint.Hex(0x6750A4)`, from `github.com/tinywidget/tinywidget/paint`, makes a colour.

`WithOpacity(40)` makes a colour that what is behind it shines through, such
as for a Container on top of a picture.

**Pictures** are `paint.Picture`s: strings of RGB565 pixels, with or without
4 bits of opacity for each. `go doc ./paint Picture` has the layout for a
converter. Flash is slow to read, so on the board an Image copies pictures of
more than 32 KB to PSRAM when it first paints them; that takes about 35 ms for
480x400 pixels. For curves and gradients in a widget of your own, the canvas
has `Polyline` and `Gradient`.

**Text** can have the characters of ASCII and Latin-1 and `– — ‘ ’ “ ” … • €`.
Others show as a box.

**Your own widget** embeds `tw.Node` and has a `Layout` method. Add `Paint` to
draw and `Pointer` to react to touch. [example_test.go](example_test.go) has a
complete one.

`go doc -all .` lists everything in the toolkit itself. `go doc ./paint/icons`
lists the icons, and `go doc -all ./paint` has colours and drawing.

## Widgets

| Group | Widgets |
| --- | --- |
| Layout | Row, Column, Expanded, Spacer, Padding, Center, Align, SizedBox, Container, Card, Stack, Visibility |
| Scrolling | ListView, SingleChildScrollView |
| Display | Text, Image, Icon, Divider, CircularProgressIndicator, LinearProgressIndicator |
| Input | FilledButton, TextButton, IconButton, Checkbox, Switch, TextField |
| Pages | Scaffold, AppBar, ListTile, AlertDialog |

Differences from Flutter, besides `Value`:

- The rows of a ListView all have the same height.
- There is no Positioned: in a Stack, use Align or Padding.
- LinearProgressIndicator counts in percent.
- An Image doesn't scale its picture.
- Of scroll views, only a SingleChildScrollView can be Horizontal. It can be
  inside a vertical one, but a vertical one can't be inside another.
- A vertical scroll view has the theme's Surface as its background, so nothing
  behind it can be seen.

## Tests

`widgettest` runs an app without a screen, and with a clock of its own:

```go
func TestAddOne(t *testing.T) {
	count := tw.NewValue(0)
	button := &tw.FilledButton{Label: "Add one", OnPressed: func() { count.Set(count.Get() + 1) }}
	s := widgettest.NewScreen(480, 800)
	s.Start(&tw.Center{Child: button})
	s.Tap(button)
	if count.Get() != 1 {
		t.Error("a tap did nothing")
	}
}
```

`s.Wait(time.Second)` lets a page slide in, `app.Type` types into the field
that has the focus, and `s.SavePNG` saves a picture.

The toolkit's own tests:

    go test ./...

The backends and `tools/genfont` are Go modules of their own; run their tests
from their folders. `go run ./tools/screenshots` makes the pictures above again
after a change to how things look.

## Licence

Copyright 2026 John Harris. Licensed under the Apache License,
Version 2.0, see [LICENSE](LICENSE).

[THIRD_PARTY.md](THIRD_PARTY.md) lists what comes from others: fonts, icons
and the board's drivers.
