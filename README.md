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
| Waveshare ESP32-P4-WIFI6-Touch-LCD-4.3 | ESP32-P4 | 480x800 | `backend/waveshare/p4lcd43` | `waveshare-p4lcd43` | scrolls at the display's 60 frames a second |
| Sunton ESP32-3248S035C | ESP32, no PSRAM | 320x480 | `backend/sunton/s3248s035c` | `sunton-3248s035c` | scrolls at about 19 frames a second |
| Seeed XIAO RP2350 with a 2.25" ST7789P3 | RP2350 | 284x76, no touch | `backend/xiao/tft76x284` | TinyGo's `xiao-rp2350` | sends a whole picture in 9.3 ms |
| Luckfox Lyra Zero W with an 800x480 Raspberry Pi 7" display | RK3506B | 480x800 | `backend/lyra` | see [tinygo_rk3506](https://github.com/tinywidget/tinygo_rk3506) | scrolls at the display's 60 frames a second |
| Radxa ZERO 3E with an HDMI monitor | RK3566 | the monitor's, up to 1920x1080 | `backend/radxa` | with tinygo_rk3566, not published yet | tried at 800x480, with a keyboard, a gamepad, a mouse and a webcam |

## Made with it

[**TinyWeather**](https://github.com/tinywidget/tinyweather) is a complete weather app: live weather over
Wi-Fi, painted scenes, a temperature curve, and a search for cities. It runs on the
Guition board, on the Luckfox Lyra Zero W and on a PC.

<p align="center">
  <img src="docs/weather-sunny.png" width="30%" alt="TinyWeather on a sunny day, with the next hours and a temperature curve">
  <img src="docs/weather-thunderstorm.png" width="30%" alt="The same screen in a thunderstorm">
  <img src="docs/weather-snow.png" width="30%" alt="The same screen in heavy snow">
</p>

[**TinyMusic**](https://github.com/tinywidget/tinymusic) is a music player with a small synthesiser, and
[**tinyutils**](https://github.com/tinywidget/tinyutils) has ten apps behind one launcher, from a calculator to
Solitaire.

<p align="center">
  <img src="docs/music-playing.png" width="30%" alt="TinyMusic playing a track">
  <img src="docs/utils-home.png" width="30%" alt="The launcher of tinyutils with its ten apps">
  <img src="docs/utils-timer.png" width="30%" alt="The timer of tinyutils">
</p>

These go with the toolkit:

| Project | What it is |
| --- | --- |
| [tinyweather](https://github.com/tinywidget/tinyweather) | the weather app above |
| [tinymusic](https://github.com/tinywidget/tinymusic) | the music player, with a sound driver for the Guition board |
| [tinyutils](https://github.com/tinywidget/tinyutils) | the ten small apps, also for the Waveshare 3.5B |
| [tiny_esp_hosted](https://github.com/tinywidget/tiny_esp_hosted) | Wi-Fi for the Guition board, through its ESP32-C6 |
| [tinygo_rk3506](https://github.com/tinywidget/tinygo_rk3506) | TinyGo without an operating system on the Luckfox Lyra Zero W: display, touch, 2D engine, USB, flash |
| [tiny_aic8800](https://github.com/tinywidget/tiny_aic8800) | Wi-Fi for the Lyra Zero W (GPL, version 2) |

## How fast it is

Measured on the boards while a simulated finger scrolls. "Work" is the time to
draw a frame and get it to the display; at 60 frames a second there are 16.7 ms
for it.

| Board | What scrolls | Work per frame, mean | Worst |
| --- | --- | --- | --- |
| Guition, ESP32-P4 at 360 MHz | `gallery` | 10.3 ms | 13.9 ms |
| Guition, ESP32-P4 at 180 MHz, the default | `gallery` | 10.6 ms | 15.8 ms |
| Waveshare 3.5B, ESP32-S3 | 320x400 pixels | 12.5 ms | 32 ms, now and then |
| Lyra Zero W, RK3506B | TinyWeather's main page | 2.2 ms | about 3.5 ms |
| ZERO 3E, RK3566 at 1104 MHz, 800x480 | `gallery` | 0.8 ms | about 1.2 ms |

On the P4 nearly 10 ms of that is the copying of the picture, which its DMA does.
On the Lyra, the chip's 2D engine turns the picture for the display in 1.1 ms.
Scrolling `gallery` allocates no memory, so the garbage collector doesn't
interrupt it.

Opening a page or a dialog takes longer, once, before it moves: 48 and 58 ms on
the Guition board at 180 MHz. [PLAN.md](PLAN.md) has all measurements and how
they were made.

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
| `pairing` | adding keyboards, mice and game controllers over Bluetooth; on the PC pretend ones |
| `wifi` | networks around, joining one; on the PC a pretend radio, password "password" |

### In the browser, with live preview

    go run ./cmd/pad ./examples/...

shows them at http://localhost:8017, with a menu to choose one, both sizes of
screen and the dark theme. Save a file, and about half a second later the page
has the new version. If it doesn't compile, the page lists the problems, with
links that open them in VS Code, and keeps the last version that worked. What
the app prints is there too.

This works for your own app as well, from its folder:

    go run github.com/tinywidget/tinywidget/cmd/pad .

It has to be a package with a function `New` that returns the widget and needs no
arguments. If yours needs some, write a small program that calls
[`web.Run`](backend/web/web_js.go), such as
[backend/web/cmd/wifi](backend/web/cmd/wifi/main.go). After each change the app
starts again from the beginning. The browser runs it with Go and not TinyGo, so
try it on the board too.

### Without installing anything

In the [playground](https://tinywidget.github.io/tinywidget/), you write an app in
the browser and use it next to the code. Go's compiler runs in the browser too, so
any web server can show the site. To run it on your computer:

    go run ./playground -http localhost:8018

While you type, the editor completes widgets, their fields and the values that
fit; Ctrl+Space asks for the list. Hover over a name to read what it is for.

Choose a board and click **Flash prebuilt example** to put the open example on
it, straight from the browser. This takes Chrome or Edge on a computer.
**Download prebuilt example** saves the same program as a file, in any browser:
for `esptool`, or for the XIAO to copy to the board.

The website is a demo and has no server, so it has limits:

- Code that you change runs in the preview only. Boards get the examples as they
  are, which TinyGo built beforehand.
- The preview is compiled with Go. TinyGo may not accept everything that Go does,
  and a board is slower and has less memory.

The examples start at once. The first change downloads about 20 MB, once; after
that a program takes about a second to build. Code can be shared as a link, and
runs in a sandbox. Apps can import the toolkit and the usual packages for
calculating and text, but not files or the network.

#### Your own code on a board

The website compiles with Go, because TinyGo doesn't run in a browser. With
[TinyGo](https://tinygo.org/getting-started/install/) on your computer, the
playground that you run there uses it:

    go run ./playground -http localhost:8018

The buttons are then **Build and flash** and **Build and download**, and use what
you wrote. After flashing, the page shows what the board prints. **Run** uses TinyGo too, so what works there compiles for the board
as well. It takes some 10 seconds; under Compiler you can go back to Go, which
takes one. Only pages from your own computer can use this.

The page looks at the chip first and writes nothing if it isn't the board's. It
can't tell two boards with the same chip apart. If a board doesn't answer, close
other programs that use its port, or hold BOOT, tap RST and let go of BOOT.

### On a board

On the Guition board:

    cd backend/jc4880
    tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 ./cmd/gallery

`wifi` is in `backend/jc4880/wifi` instead; flash it from there with `.` in
place of `./cmd/gallery`. Its Wi-Fi driver is
[tiny_esp_hosted](https://github.com/tinywidget/tiny_esp_hosted).

On the Waveshare boards, `gallery` and `form`:

    cd backend/waveshare
    tinygo flash -target=targets/waveshare-s3lcd35b.json -port /dev/ttyACM0 ./s3lcd35b/cmd/gallery

`pairing` is in `backend/jc4880/pairing` and `backend/waveshare/pairing`. Flash it
from there, on the Guition board with `.` and on the Waveshare boards with
`./s3lcd35b` or `./p4lcd43` at the end. It has run on the 3.5B, and not yet on the
two boards with an ESP32-P4.

On the Sunton ESP32-3248S035C, `gallery` and `form`:

    cd backend/sunton
    tinygo flash -target=targets/sunton-3248s035c.json -port /dev/ttyUSB0 ./s3248s035c/cmd/gallery

Its ESP32 has no room for a whole picture. So the app paints the screen in bands
of 24 rows and keeps no layers: pages come without sliding in, and scrolling
paints everything that moves. Any display with a picture memory of its own can
work this way; see [`BandDisplay`](band.go). `form` has not been run on this
board yet.

The 3.5B and the Sunton board have 165 pixels per inch and the others about 220.
So their widgets are 3/4 as many pixels high, to be about as large to the eye
and the finger. See Sizes below.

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

## Keyboards, mice and game controllers

<img src="docs/pairing.png" width="30%" align="right" alt="The pairing page asks to type six digits on a keyboard">

On a PC and in the browser they work by themselves. On a board, over USB or
Bluetooth, a driver gives an `input.Devices` what they send, and the app gets it
from there:

```go
in := input.New()
app.AddInput(in)
```

- A **mouse** brings an arrow, clicks and turns lists with its wheel.
- A **keyboard** types into the field with the focus, and the on-screen keyboard
  stays away. Tab, the arrows, Enter and Escape work without a touchscreen.
  `in.Layout` is `input.US` or `input.UK`.
- A **touchscreen** on USB covers the whole display, and one finger counts. If it doesn't
  stand like the picture, set `in.TouchTurns`, in quarters clockwise.
- A **game controller** moves the focus: the cross or left stick to go somewhere, A to
  press, B to go back. For a game, read `in.Gamepad(0)`, or set `in.OnGamepad`.

> **What has been tried:** Bluetooth on the Waveshare 3.5B, with a Logitech mouse, an
> 8BitDo keyboard and an 8BitDo Ultimate 2C Wireless controller. USB on the Guition
> board, with the same controller and a keyboard, and on the Lyra Zero W with the
> controller and a mouse, also both at once behind a second hub, and with the USB touch
> of a 7" HDMI display, which often needs several tries to connect. USB on the ESP32-S3 and Bluetooth on the ESP32-P4
> boards have only passed their tests against pretend devices.

**USB** is for the ESP32-P4 and ESP32-S3:

```go
port, err := usb.Open() // input/usb
go usb.New(port).Run(in)
```

and for the Luckfox Lyra Zero W, where Wi-Fi and a camera can use the port at the same time:

```go
port, err := usb.Open() // tinygo_rk3506/usb
go usbinput.Run(port, in, other) // backend/lyra/usbinput; other gets the other devices
```

It takes USB keyboards, mice and touchscreens, also behind a hub or as a wireless receiver, and
controllers for Xbox, PlayStation and Switch and most others. On the Guition board a
mouse behind a hub didn't start: devices as slow as most mice (1.5 Mbit/s) may need the port
for themselves there. The ESP32-S3
has only one USB port: with this, it is no serial port any more, and to flash the
board you hold BOOT while you plug it in.

The device needs 5 V, and the driver can't switch that on:

- **Guition JC4880P443C:** the port beside "Full Speed USB" has 5 V as long as the other
  one is powered. Don't use a hub with its own supply here: both ports share one 5 V
  line, so it could feed your computer.
- **Waveshare ESP32-P4 4.3":** "USB OTG" puts out no 5 V. The device's power has to come
  from elsewhere, such as an OTG adapter with a power input. A controller with a battery
  is found without it, but may stay in its wireless mode and send nothing.

- **Luckfox Lyra Zero W:** the USB host port has power. `backend/lyra/camera` shows the
  live picture of a USB webcam, 640x480 at 30 pictures a second, and takes input from the
  same hub.

The first two have USB-C ports that present themselves as a device, not as a computer. A
hub with a USB-C plug may therefore stay off, and the one that was tried did on both.
Adapters from USB-C to USB-A and back to USB-C between the board and the hub should help:
with them, the Lyra found the same hub.

**Loudspeakers** on USB play on the ESP32-P4, with `input/usb/audio`. They have to be at the
port or behind a hub, and follow USB audio class 1, as most simple ones do:

```go
host := usb.New(port)
host.OnDevice = func(d *usb.Connected) { // before Run; gets every device but hubs
	if audio.Is(d) {
		speaker, err := audio.Open(d, 48000, 4096) // frames a second, and that wait at most
		// speaker.Write takes samples, and speaker.Buttons tells about its buttons.
	}
}
```

The sound goes on for 160 ms while the program does something else. `backend/jc4880/cmd/audiotest`
plays soft tones. Tried with one pair on the Guition board: no gap in 40 seconds of music.

**Bluetooth** is Bluetooth Low Energy, because these chips have nothing else:

```go
radio, err := espradio.Open() // input/ble/esp/espradio: ESP32, C3, C6 and S3
// or, on an ESP32-P4 with an ESP32-C6 beside it, input/ble/esp/hosted:
//	c6, err := jc4880.Open()
//	radio, err := hosted.New(c6)

h := ble.New(radio) // input/ble
h.Store = store     // keeps the paired devices, if you want that
go h.Run(in)
h.Pair(time.Minute) // when the user asks for it
```

| | USB | Bluetooth |
| --- | --- | --- |
| Keyboards and mice | yes | those with Bluetooth Low Energy, which most newer ones have |
| Xbox | 360, One and Series | One and Series, with firmware from 2021 or later |
| PlayStation 4 and 5, Switch Pro | yes | no, they use classic Bluetooth |

New devices are accepted only while `Pair` runs. A keyboard asks for six digits if
`h.OnPasskey` can show them; without it, somebody in between could read along
while you pair. A `Store` gets the keys that protect the connection, so treat what
it writes as a secret. `examples/pairing` has all of this on one page.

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
| anything else that depends on a `Value`, such as a width | put it in a `ValueListenableBuilder` |
| which widgets are in a `Row`, `Column` or `Stack` | call its `SetChildren` with a new slice; those that stay keep their state |
| any other field of a widget, such as a button's `Label`, but not its `Child` or `Children` | set it, then call `MarkLayout` on the widget |

A widget can only be in one place at a time.

A `ValueListenableBuilder` makes its child again after each change. Give it what
stays the same as `Child`:

```go
&tw.ValueListenableBuilder[int]{
	Value: width,
	Builder: func(t *tw.Theme, w int, child tw.Widget) tw.Widget {
		return &tw.SizedBox{Width: w, Child: child}
	},
	Child: &tw.FilledButton{Label: "Wider", OnPressed: func() { width.Set(width.Get() + 10) }},
}
```

An `AnimatedValueListenableBuilder` looks the same and goes to the new value in
small steps, with a `Duration` and a `Curve`. One kind does for sizes, spacing and
colours: only what moves or looks different is painted again. Every step makes
new widgets, though. To save that memory, make the widget once, and let `Builder`
change its fields and return it:

```go
box := &tw.Container{Height: 40}
bar := &tw.AnimatedValueListenableBuilder[paint.Color]{
	Value: color,
	Builder: func(t *tw.Theme, c paint.Color, child tw.Widget) tw.Widget {
		box.Color = c
		return box
	},
}
```

**Room:** a ListView or SingleChildScrollView in a Column has to be in an
`Expanded`, or it has no limit to its size, and the app stops with a message.
A long Text in a Row needs an `Expanded` too, or it pushes what comes after it
off the screen. Put forms in a SingleChildScrollView: it moves the field you
type in above the keyboard.

**Keyboard:** a TextField says what it is for, as in Flutter.
`KeyboardType: tw.KeyboardEmail` puts `@`, `_` and `-` next to the letters,
`KeyboardURL` puts `/`, `:` and `-` there, and `KeyboardNumber` is a keypad.
None of them limits the text, so check it in your app.
`TextCapitalization: tw.CapitalizeWords` or `tw.CapitalizeSentences` turns on
Shift where a word or a sentence starts; the user can turn it off again.

**Keys and buttons:** everything also works without touching the screen. Tab
and the arrows go from widget to widget, with a line around the one that has
the focus. Enter does what a tap does, Escape goes back. A keyboard on a PC or
in the browser works at once. On a board, say which button is which key:

```go
pin.Configure(machine.PinConfig{Mode: machine.PinInputPullup})
app.AddButton(tw.KeyDown, func() bool { return !pin.Get() })
```

Three buttons are enough: `KeyShiftTab`, `KeyTab` and `KeyEnter`. Four arrows,
Enter and Escape are more comfortable. For a text field the keyboard on the
screen comes up, and the buttons pick its keys. For a rotary encoder, call
`app.PressButton` when it turns. To let your own widget have the focus, give it
the methods of `Focusable`; `app.Focus(board)` gives a game the arrow keys.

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

**Themes:** `app.SetTheme(&tw.Dark)` changes the whole app. A `Themed` changes what
is inside it, and only what you set:

```go
&tw.Themed{
	Data:  tw.Theme{Colors: tw.ColorScheme{Primary: paint.Hex(0x1F8A5B)}},
	Child: page,
}
```

The keyboard, dialogs and other pages aren't inside it. `paint.Hex`, from
`github.com/tinywidget/tinywidget/paint`, makes a colour. A pressed button is a
darker `Primary` unless you set `PrimaryPressed` too.

**Sizes:** a theme also has the fonts and the size of every widget, in pixels.
There are two sets: `tw.Regular` for about 220 pixels per inch, and
`tw.Compact`, 3/4 of that, for about 165. The display picks one, and a theme
can change any of them, also how round corners are and how much space is in
a field or a dialog:

```go
&tw.Themed{
	Data: tw.Theme{Sizes: tw.Sizes{
		ButtonRadius: 8, CardRadius: -1, // -1 is square
		FieldPad:     24,
		Fonts:        [5]*paint.Font{tw.BodyMedium: fonts.Regular18},
	}},
	Child: page,
}
```

Fonts are pictures of letters, so there are only the sizes in
`github.com/tinywidget/tinywidget/paint/fonts`, and `tools/genfont` makes others,
with `-ttf` also from a font file of your own. A single Text can have its own
`Font` and `Height`, the distance between its lines.

Numbers in your own code are
pixels and stay as they are. For ones that go with the sizes, use the theme's
`Px`: `t.Px(24)` is 24 or 18. A `tw.Builder` gets the theme when it is put on
the page:

```go
&tw.Builder{Builder: func(t *tw.Theme) tw.Widget {
	return &tw.Padding{Padding: tw.All(t.Px(24)), Child: list}
}}
```

`WithOpacity(40)` makes a colour that what is behind it shines through, such
as for a Container on top of a picture.

**Pictures** are `paint.Picture`s: strings of RGB565 pixels, with or without
4 bits of opacity for each. `go doc ./paint Picture` has the layout for a
converter. Flash is slow to read, so on the board an Image copies pictures of
more than 32 KB to PSRAM when it first paints them; that takes about 35 ms for
480x400 pixels. For curves and gradients in a widget of your own, the canvas
has `Polyline`, `Gradient` and `Fade`.

A picture with a `Palette` of up to 256 colours takes one byte for each pixel,
half as much flash. A `paint.Cutout` is for illustrations made of areas in single
colours: it keeps runs of equal pixels, takes a small part of the flash, and
can be drawn at any size. A widget that paints a big picture itself passes it through
a `PictureCopy`, for the same copy in PSRAM that an Image makes.

**Speed:** a display with little fast memory, such as the ESP32-P4 boards, paints big
opaque widgets there, a strip of a few rows at a time. So `Paint` may be called
often for one frame, with a small `Clip`. Leave out what `Canvas.Sees` says isn't in it,
if working out where it goes takes time. To darken or colour a picture, use
`TintedIn` or `TintedScaled` instead of a `Fill` on top. TinyGo's `-opt=2` makes painting
faster. A program built with `-tags meter` can tell where the time goes: see
package `meter`.

**Movement:** a widget with a `Tick` method is a `Ticker`: the app calls it before
each frame while its page can be seen. An `Animation` is a number that goes to
another in some time. Neither needs memory while it moves:

```go
type door struct {
	tw.Node
	open tw.Animation // door.open.To(1) opens it
}

func (d *door) Tick(dt time.Duration) {
	if d.open.Tick(dt) {
		d.MarkPaint()
	}
}
```

**Swiping:** a `PageView` shows one child at a time. For pages whose parts move at
different speeds, a widget of your own can keep a `scroll.Pager`, which follows
the finger and settles on a page. The header of a `CollapsingScrollView` gets lower
as one scrolls; if it is a `Collapser`, it is told how far.

**Text** can have the characters of ASCII and Latin-1 and `– — ‘ ’ “ ” … • €`.
Others show as a box.

**Your own widget** embeds `tw.Node` and has a `Layout` method. Add `Paint` to
draw, `Pointer` to react to touch, and `CanFocus` and `Key` for a keyboard or
buttons. [example_test.go](example_test.go) has a
complete one.

`go doc -all .` lists everything in the toolkit itself. `go doc ./paint/icons`
lists the icons, and `go doc -all ./paint` has colours and drawing.

## Widgets

| Group | Widgets |
| --- | --- |
| Layout | Row, Column, Expanded, Spacer, Padding, Center, Align, SizedBox, Container, Card, Stack, Visibility, Builder, ValueListenableBuilder, AnimatedValueListenableBuilder, Themed |
| Scrolling | ListView, SingleChildScrollView, CollapsingScrollView, PageView |
| Display | Text, Image, Icon, Divider, CircularProgressIndicator, LinearProgressIndicator |
| Input | FilledButton, TextButton, IconButton, Checkbox, Switch, TextField |
| Pages | Scaffold, AppBar, ListTile, AlertDialog |

Differences from Flutter, besides `Value`:

- The rows of a ListView all have the same height.
- Flutter's Theme widget is called Themed, and its ThemeData is Theme.
- AnimatedValueListenableBuilder does the work of TweenAnimationBuilder and of
  AnimatedContainer and its relatives.
- There is no Positioned: in a Stack, use Align or Padding.
- LinearProgressIndicator counts in percent.
- An Image shows its picture pixel for pixel, unless `Fit` says otherwise. It
  doesn't smooth a scaled one, so a picture of the right size looks best.
- CollapsingScrollView does the work of a CustomScrollView with a pinned
  SliverAppBar. There are no other slivers.
- `PushUp` is Push with `fullscreenDialog`.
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
