# Plan: tinywidget, a UI toolkit for TinyGo

Flutter's widgets and layout rules, on microcontrollers with a touchscreen.
Written 2026-12-23, and built since then; see Milestones for what was measured
and the README for what there is today. Paths such as `ui/canvas.go` and
`cmd/desktop` are in `~/src/tinygo_gui_playground`.

## Goals

1. Flutter names and layout behaviour, in ordinary Go.
2. 60 fps scrolling and typing on the ESP32-P4 at 480x800.
3. No heap allocation in a frame unless the app changes its content.
4. No chip code in the toolkit, so an ESP32-S31 needs a new backend, not a
   new toolkit. The same app also runs in a desktop window.
5. A test app that scans for Wi-Fi, takes a password on an on-screen keyboard,
   joins and gets an IP address through the ESP-Hosted port.

Not in version 1: multi-touch, complex scripts and right-to-left text,
gradients, blur, free rotation, screen readers, e-paper screens. Small SPI
screens came later; see the README.

## Name

**`tinywidget`**, singular like TinyDraw, TinyFont and TinyTerm. "Widget" is
also Flutter's own word. A GitHub search found no Go project with this name.
There is a TypeScript project called `tinywidgets`. `tinygui` is taken by
another TinyGo library (itohio/tinygui), and `tinyui` is used by dozens of
projects.

## What we know

Measured on the Guition board (P4 rev 1.3), copying 480x720 pixels in PSRAM:

| Method | Time |
| --- | --- |
| 2D-DMA | 9.3 ms |
| PPA scale/rotate unit | 24 ms |
| CPU | 34 ms |

A frame at 60 fps is 16.7 ms.

| | ESP32-P4 | ESP32-S31 |
| --- | --- | --- |
| CPU | RISC-V | 2 RISC-V cores, up to 320 MHz |
| 2D-DMA and PPA | yes, used here | yes |
| Display | MIPI-DSI, used here | parallel RGB or i80; no MIPI-DSI listed |
| PSRAM | 32 MB | 8-bit DDR at 250 MHz |
| Wi-Fi | through the C6, ESP-Hosted | built in, so ESP-Hosted isn't needed |
| TinyGo | 0.45.0, with two workarounds | **no target**; issue 6013 asks for one |

The S31 column is from Espressif's product page and the ESP-IDF master branch,
where S31 support is still a preview.

So nothing can run on an S31 today, whatever we do in the toolkit. "Performant
on an S31" is a design target until TinyGo supports the chip and we have a
board.

## What to take from Flutter

| Flutter | Here |
| --- | --- |
| Everything is a widget; build screens by nesting | Same |
| Constraints go down, sizes go up, the parent sets positions | Same, in one pass |
| Row, Column, Expanded, Padding, Stack, ... | Same names and behaviour |
| Named arguments | Struct literals |
| Widget, Element and RenderObject trees | **One tree of long-lived widgets** |
| `setState` rebuilds the subtree | **`Value[T]`** updates the widgets that use it |
| ValueNotifier, TextEditingController, ScrollController | Same ideas, same names where possible |
| RepaintBoundary | Same: a layer kept in PSRAM |
| ListView.builder | Same: only visible rows exist |
| Navigator, dialogs, SnackBar, ThemeData | Same, smaller |

The big departure is not rebuilding. Flutter creates new widget objects on
every rebuild and relies on a garbage collector made for that. TinyGo's
collector stops the program while it scans the heap, and the P4 has only
256 KB of usable SRAM. So an app builds a screen once, and values change
inside it.

```go
status := tw.NewValue("Not connected")

page := &tw.Scaffold{
	AppBar: &tw.AppBar{Title: "Wi-Fi"},
	Body: &tw.Padding{
		Padding: tw.All(16),
		Child: &tw.Column{
			Spacing: 12,
			Children: []tw.Widget{
				&tw.Text{Value: status},
				&tw.TextField{Controller: password, Label: "Password", ObscureText: true},
				&tw.FilledButton{Label: "Connect", OnPressed: connect},
			},
		},
	},
}
tw.NewApp(display, touch, page).Run()
```

`status.Set("Connected")` marks that one Text dirty. `tw.ValueListenableBuilder`
covers parts whose structure changes, such as a spinner that becomes a list; it
allocates, but only when its value changes. Its `Child` stays mounted meanwhile, and
if `Builder` returns the same widget again, nothing is allocated.

## How a frame works

1. Read touch, find the widget under the finger, run gestures.
2. Run functions other goroutines queued with `App.Post`.
3. Advance animations and scrolling.
4. Lay out only what was marked dirty.
5. Paint only the damaged rectangles into the hidden framebuffer.
6. Show it at the next frame. If nothing changed, skip 4 to 6 and sleep.

- **Two framebuffers:** the hidden one is a frame behind, so each frame repairs
  its own damage plus the previous frame's.
- **Layers:** list rows, the keyboard and sliding pages are drawn once and
  then copied by 2D-DMA. This is what makes the current list smooth.
- **Text and rounded corners** use precomputed coverage and are blended by the
  CPU over what is already in the hidden framebuffer. Those pixels were just
  painted, so they are usually still in the CPU's cache.
- **Dimming behind dialogs** is drawn once, not blended every frame.
- **Gestures:** a press belongs to the button until the finger moves past a
  small limit; then the scrolling parent takes it.

**The UI must yield.** TinyGo's scheduler here is cooperative, so every wait in
a backend has to let other goroutines run, or Wi-Fi stops. `WaitFrame` and the
DMA wait now do.

## Packages

| Package | Contents | State |
| --- | --- | --- |
| `tinywidget` | widgets, layout, gestures, themes, the app | exists |
| `paint` | canvas, clipping, text, rounded rectangles, outlines, pictures | exists |
| `paint/fonts`, `tools/genfont` | the fonts and their generator | exists |
| `widgettest` | a screen in memory, for tests | exists |
| `scroll` | scroll physics | exists |
| `paint/icons`, `tools/genfont/icons` | icons and their generator | exists |
| `backend/desktop` | Ebitengine window | exists |
| `backend/web` | a canvas in the browser | exists |
| `cmd/pad` | live preview in the browser; see Playground below | exists |
| `playground` | the website with an editor; see Playground below | exists; `.github/workflows/playground.yml` publishes it |
| `backend/jc4880` | the Guition board, with its drivers in `internal` | exists |
| `backend/jc4880/wifi` | the Wi-Fi test app and its radio; a module of its own, because it needs `tiny_esp_hosted` | exists |
| `examples/counter` | the smallest app | exists |
| `examples/elements` | a list with a button in each row | exists |
| `examples/form` | text fields and the keyboard | exists |
| `examples/gallery` | every widget on one scrolling screen | exists, grows with the toolkit |
| `examples/wifi` | the test app, with a pretend radio for the PC | exists |

A backend provides these interfaces:

```go
type Display interface {
	Size() (w, h int)
	Back() []uint16                  // the hidden framebuffer
	Show(changed []paint.Rect) error // swap at the next frame; yields while waiting
}
type Pointer interface{ Read() (x, y int, down bool, err error) }
```

A display can also be a `Blitter`, which has memory for layers and copies them
with DMA. Without one the CPU does that.

The backends are Go modules of their own, so the toolkit itself doesn't pull
in Ebitengine or P4 code. Examples hold only the screen; each backend has a
small program in `cmd/` that shows it.

## Widgets

| Group | Version 1 | Later |
| --- | --- | --- |
| Layout | Row, Column, Expanded, Spacer, Padding, Center, Align, SizedBox, Container, Card, Stack (with Align; there is no Positioned) | Wrap, GridView |
| Display | Text, Image, Icon, Divider, CircularProgressIndicator, LinearProgressIndicator | charts |
| Input | FilledButton, TextButton, IconButton, Checkbox, Switch, TextField | Slider, Radio, DropdownButton |
| Scrolling | ListView, SingleChildScrollView (also sideways), PageView, CollapsingScrollView, ListTile | pull to refresh |
| Structure | Scaffold, AppBar, `Push` and `Pop` of the App, AlertDialog, SnackBar, Themed | tabs, drawer |

A label is `Text`, a text box is `TextField`, as in Flutter.

### Text

- UTF-8 throughout. Today's fonts have ASCII only; version 1 adds Latin-1 and
  a few symbols, and shows a box for anything else. This matters for Wi-Fi,
  because network names can contain any bytes.
- Word wrap, ellipsis, three sizes and two weights, stored in flash.

### TextField and keyboard

- Controller with text and cursor, tap to place the cursor, `ObscureText` with
  a show/hide button, maximum length, `OnSubmitted`.
- Focusing a field slides the keyboard up, and the Scaffold shrinks its body
  so the field stays visible (Flutter's `viewInsets`).
- Layouts: letters, shift and caps, numbers, symbols. Every printable ASCII
  character must be reachable, since passwords use them all.
- Keys show a popup above the finger, backspace repeats, and touches between
  keys go to the nearest key.
- Each layout is one cached layer, so a key press repaints one key.
- On the desktop, the PC's keyboard works too.
- As in Flutter, a field says what it is for: `KeyboardType` (text, e-mail,
  web address or number)
  and `TextCapitalization` (none, sentences or words).
- Selection, copy and paste come later.

## Performance rules

| Case, at 480x800 | P4 limit |
| --- | --- |
| Full-screen scroll | 60 fps, at most 12 ms of work per frame |
| Key press to visible change | at most 2 frames |
| Page or keyboard slide | 60 fps |
| Idle screen | nothing drawn |
| Allocations while scrolling, sliding or pressing keys | 0 |
| Toolkit's SRAM, without framebuffers and layers | at most 64 KB |

These are targets, not measurements. Tests check allocations and painted
pixels on the PC; `examples/gallery` reports frame times on the board.

**For the S31:** its PSRAM may well be slower for us than the P4's. If a copy
took twice as long, the 9.3 ms one would become about 19 ms and miss 60 fps.
Two precautions:

- Count bytes copied per frame in every benchmark, so the S31's speed can be
  estimated from one number once it is known.
- Try scrolling with no copy at all: point the display's DMA list straight at
  the cached rows. The S31's RGB output may allow the same trick. This is an
  experiment, not something the plan relies on.

The S31 also has SIMD instructions. TinyGo doesn't generate them, so they
would need assembly, and the plan doesn't count on them.

## Test app: `examples/wifi`

| Screen | Contents |
| --- | --- |
| Networks | current status, Scan button, list with name, signal and lock icon |
| Password | TextField, show/hide, keyboard, Connect button; skipped for open networks |
| Connecting | spinner, then success or a readable reason |
| Connected | name, signal, IP address, gateway, Disconnect button |

Rows come from `Host.Scan`, joining uses `Host.Connect`, and `ConnectError`
reasons become plain messages such as "Wrong password?".

- **Goroutines:** the radio work runs in its own goroutine and reports with
  `App.Post`. UI code never waits for the C6.
- **IP address:** `tiny_esp_hosted/netlink` does DHCP, DNS and TCP with
  `soypat/lneto` (BSD licence), and restores a lost connection. A button loads
  a small page from example.com to prove that the connection works.
- **Behind an interface:** `Scan`, `Connect`, `Disconnect`, `Status`. The
  desktop gets a fake with slow, failing and oddly named networks. An S31
  would use its own radio.
- **Passwords** stay in RAM and are never printed. Remembering networks means
  storing them in flash, which is a separate decision.

## Milestones

Each ends with something to try on the board and the desktop.

| # | Build | Done when |
| --- | --- | --- |
| 0 | **Prove the risky part.** Yielding waits; the current list and a Wi-Fi scan in one program | list stays at 60 fps during repeated scans; 10 minutes without a crash |
| 1 | Core: tree, layout, damage, Text, buttons, `Value`, both backends | a counter app runs on both; pressing repaints only the button and number |
| 2 | Scrolling and layers: ListView, ListTile, SingleChildScrollView | matches today's list, with buttons inside rows |
| 3 | TextField and keyboard | every printable ASCII character typed with a finger |
| 4 | Navigator, dialogs, SnackBar, progress, Checkbox, Switch, themes | `examples/gallery` meets the limits above |
| 5 | `examples/wifi` | joins your network, shows an IP address, handles a wrong password and a lost connection |
| 6 | API review, docs, examples, licences | someone else can build a small app from the README |
| 7 | S31 backend | starts when TinyGo has a target and there is a board |

Outside of the milestones, 2026-12-30: mice, keyboards and game controllers over
USB and Bluetooth (`input`), and `examples/pairing`. On the Waveshare 3.5B, the
user paired a Logitech mouse, an 8BitDo keyboard and an 8BitDo Ultimate 2C
Wireless controller over Bluetooth, and they work. The same controller and a
keyboard work over USB on the Guition board. On the Waveshare P4 it is found but sends nothing,
because the port puts out no 5 V. A hub with a USB-C plug that works on a PC was
found on neither board, on the Waveshare not by ESP-IDF's example either; the
likely reason is that the boards' CC pins present a device: the Lyra found the
same hub through adapters to USB-A and back, which don't pass those pins on. On the Lyra Zero
W, the controller and a USB mouse work through the board's own hub. That mouse,
a low-speed device, never answered what was sent right after the start of a
frame; `slow` in `input/usb/dwc2.go` avoids that. Still to do: using USB input
and Wi-Fi together on the Lyra (the driver runs the port at full speed, the Wi-Fi
driver at high speed), a USB-A hub on the ESP32-P4, USB on the ESP32-S3, Bluetooth on the ESP32-P4
boards, how much scanning costs the frame rate and Wi-Fi, and storing the paired
devices on the boards.

TinyGo 0.45.0 restarts in a loop on an ESP32-S3 with PSRAM once a program is large
enough: `calibratePSRAMTiming` switches the flash off and then calls
`runtime.memequal`, which is in flash. `waveshare-s3lcd35b.ld` puts that function in
RAM. Look at this again with the next version of TinyGo.

Row, Column, Expanded, Spacer, Padding, Align, Center, SizedBox, Container,
Text, FilledButton, TextButton, Scaffold and AppBar are in milestone 1. Stack
and Positioned move to 4, where dialogs need them.

Milestone 0, 2026-12-23: display and scanning together pass, see
`experiments/coexist/README.md`. The user tested joining a real network with
`experiments/join.sh`, and reported that Wi-Fi works.

Milestone 1, 2026-12-23, `examples/counter` on the board, tapped by a
simulated finger (`-tags=demo`):

| | |
| --- | --- |
| Drawing a frame after a tap | at most 1.8 ms |
| Pixels repainted | about 15,000 of 384,000 |
| Drawing the whole screen | 22 to 26 ms |
| Allocations per second | 0 |
| Heap in use | 36 KB |

A whole screen takes longer than the 16.4 ms of a frame. So sliding pages and
the keyboard must be copied from layers, as planned, and not redrawn.

Milestone 2, 2026-12-23, on the board with a simulated finger that flicks:

| | `elements` | `gallery` |
| --- | --- | --- |
| Work per frame, mean | 9.8 ms | 10.2 ms |
| Work per frame, worst after start-up | 12.3 ms | 13.4 ms |
| Late frames after start-up | 0 | 0 |
| Allocations while scrolling | 0 | 0 |
| First frame | 62 ms | 66 ms |

Scrolling runs at the display's full 61 fps, but the worst frames are over the
12 ms this plan allows. Nearly 10 ms of each is the copy itself. The second
frame takes 34 ms, because it paints the other framebuffer in full.

Not supported yet: a scroll view inside another, and horizontal scrolling.
(Since then a horizontal one works, also inside a vertical one.)

Milestone 3, 2026-12-23, `examples/form` on the board, typed on by a simulated
finger five times a second:

| | |
| --- | --- |
| Work per frame, mean | 2.3 ms |
| Work per frame, worst after start-up | 14.6 ms, when the keyboard opens or closes |
| Late frames | about 1 each time it opens and closes |
| Allocations | about 9 a second, for the text itself |

The keyboard is part of the toolkit's main package, not a package of its own:
it needs the app's focus, layers and layout. Tests type every printable ASCII
character with a simulated finger; nobody has typed on the real screen yet.

Milestone 4, 2026-12-23, `examples/gallery` on the board. A simulated finger
scrolls, opens a page and goes back, and opens and closes a dialog:

| | |
| --- | --- |
| Work per frame while scrolling or sliding, worst | 14 ms, no late frames |
| Before a page starts to slide in | about 40 ms, once |
| Before a page starts to slide out | about 25 ms, once |
| Before a dialog appears | about 50 ms, once |
| Allocations while scrolling or sliding | 0 |

So movement is smooth, but two limits above are missed: 12 ms of work per
frame, and a visible change within 2 frames of a tap when that opens a page
or a dialog.

`App.Push` and `App.Pop` are the Navigator: Flutter's needs a BuildContext,
which this toolkit doesn't have. A widget reaches its app with `App()`. While
a page slides, scrolling and spinners on all pages stand still. There is no
Positioned: in a Stack, Padding and Align do its work.

Milestone 5, 2026-12-23, `examples/wifi`. The user tried it by hand on the
board, with a real network, and reported that it works. Also tested:

- On the PC, with a pretend radio: a wrong password, a network without
  addresses, one out of reach, a lost connection, and odd names.
- On the board: starting the radio, scanning, and joining a network that
  doesn't exist. While it scans: 0 late frames, 0 underruns.
- Not measured: the display's timing while a lot of data moves.

Memory was the problem here. Every goroutine had a 32 KB stack, which left
13 KB of heap with Wi-Fi running. The deepest use found was 3.3 KB, without
real traffic, so the board's target now uses 16 KB. That leaves about 78 KB.

Milestone 6, 2026-12-23. An agent that had not seen the toolkit built a
shopping list app from the README and `go doc` alone, for the PC and the board
(built, not flashed). The setup steps worked as written. What it ran into is
fixed:

- A widget that got another `Value`, such as a used list row, kept following
  the old one. Widgets now check that in every layout.
- Taps went through a snack bar to the button below it.
- A list in a Column without Expanded was invisible, and `Focus` before `Push`
  crashed without an explanation. Both now stop with a message.
- `ScrollTo`, `ListView.Item`, `App.OnScreen`, and `Start`, `Tap` and `Wait` in
  `widgettest` were missing.

Also changed: a value made by `Map` listens to its source only while something
listens to it, `Listen` returns a function that stops it, and the board's
drivers are part of the backend. Timing on the board is as in milestones 2 and
4, still without allocations while scrolling.

tinywidget is under the Apache License 2.0, like the Espressif drivers in it.

The module is `github.com/tinywidget/tinywidget`. The backends are modules of
their own in the same repository, so a release needs a tag for each:
`v0.1.0`, `backend/desktop/v0.1.0` and `backend/jc4880/v0.1.0`. Their `go.mod`
files name the toolkit version they need; the `replace` lines there only count
inside this repository.

After the first release, 2026-12-23, for a weather app: Image, Card,
translucent colours, horizontal scrolling, `Polyline` and `Gradient`. On the
board, a strip of 24 cells on a translucent card over a 480x400 picture:

| | |
| --- | --- |
| Work per frame while the strip moves | 8.9 ms, worst 9.1 ms, no late frames |
| The same without remembering what is behind it | 18.2 ms |
| Reading 112 KB of a picture from flash | 11 ms, from PSRAM 2.4 ms |
| Curve of 100 points across the screen, once | 5.8 ms |
| Allocations while scrolling | 0 |

Scrolling the page up and down over that picture is late for about 2 frames in
100, when it paints the picture and the card again. Not made: Slider,
RefreshIndicator, and PageView, which would have to paint a whole screen for
each frame.

A Seeed XIAO RP2350 with a 76x284 display, 2026-12-24. There is no touch, so
its app, `backend/xiao/strip`, scrolls by itself, and shows what a TCS34725
light sensor measures. The display's clock is on a pin that the chip's SPI
can't use, so a programmable I/O block sends the pixels, fed by DMA. At 37.5
MHz a whole picture takes 9.3 ms, and the pixels read back from the display were
all right, also at 75 MHz. The slowest frame took another 15.5 ms to draw. The
display keeps its own copy, so one framebuffer of 43 KB is enough. The pins may
not be let go when they change hands: a pull-up on the clock then makes one bit
too many.

Two Waveshare boards, 2026-12-23. What the P4 boards share is in
`backend/internal/p4`. The ESP32-P4-WIFI6-Touch-LCD-4.3 needs only other
settings, and on chip revision 3 another clock for the display link. It ran on
a board with revision 1.3 on 2026-12-24, at 60 frames a second and with 10 ms of
work per frame; revision 3 is still untested. The first message to its touch
chip always fails, so the driver tries again. The ESP32-S3-Touch-LCD-3.5B has a driver of its own, because
its display has memory and a QSPI link that takes 15.4 ms for a whole picture:

| On the ESP32-S3, scrolling 320x400 pixels | |
| --- | --- |
| Copying them, with TinyGo's `copy` | 19 ms |
| with a loop over words | 11 ms |
| with DMA, nothing else going on | 6.3 ms |
| with DMA while a picture is being sent | up to 9.7 ms |
| Work per frame | 12.5 ms, now and then 20, at the most 32 |
| Frames per second | 61; 25 when sending didn't overlap with drawing |

- An interrupt sends the picture in pieces, through internal memory, while the
  app draws the next one.
- Over QSPI the display always starts in the first row, so a change at the
  bottom sends everything above it as well.
- Its signal for the start of a frame isn't connected, so tearing is possible.
- Checked by running the same taps and swipes on the board and on the PC, with
  a clock that the program sets: all of about 1,000 pictures were the same.
  That compares memory, not the screen: the display showed nothing at first,
  and only looking at it found that.
- The clock has to rest low between transfers (SPI mode 0). With mode 3, which
  Waveshare's code sets, the display was on but took no pictures.
- The touch part has a report about every 16 ms. Read sooner, it returns filler,
  which doesn't mean that the finger lifted; taking it so made taps of a swipe.
- Tried by hand: colours, scrolling and taps are right.

## Risks

| Risk | Plan |
| --- | --- |
| Display and Wi-Fi traffic: only scanning is tested so far, not heavy data | measure it with real traffic before an app depends on it |
| Garbage collection pauses cause visible stutter: 2.6 ms with Wi-Fi running | small heap, no per-frame allocation, pixels outside the heap |
| TinyGo 0.45.0 heap and PSRAM bugs | keep the custom target and the retry until fixed upstream |
| The Guition board can corrupt its memory at 360 MHz | for now `jc4880.Open` sets 180 MHz; see Core clock below |
| Driver copies drift apart | one shared driver module used by the game, toolkit and Wi-Fi port |
| Two sessions flash one board | keep using the `/tmp/ttyACM0.lock` lock |

### Core clock (temporary fix)

On 2026-12-23 the JC4880P443C began to corrupt its internal memory at
TinyGo 0.45.0's 360 MHz while the display was on and a program wrote much to
the PSRAM. It never did at 180 MHz, so `jc4880.Open` sets that. The weather app
found this; the driver was not the cause.

A second JC4880P443C (also revision v1, eFuse block version 3) has no damage at
360 MHz, in about 190 rounds each with and without the adjustment below. There
the gallery costs this much more at 180 MHz, because the DMA does most of it:

| | 360 MHz | 180 MHz |
| --- | --- | --- |
| Scrolling, mean work per frame | 10.3 ms | 10.6 ms |
| Scrolling, worst | 13.9 ms | 15.8 ms |
| A page opens, first frame | 40 ms | 48 ms |
| A dialog opens, first frame | 51 ms | 58 ms |

Late frames were as few at both. Scrolling is now close to the limit of
16.7 ms, though.

Don't lower the voltage to learn more: at step 20 (27 is normal) the second
board hung, and only power off and the BOOT button brought it back.

The real fix may be the core voltage; that isn't proven. TinyGo sets it once.
ESP-IDF 5.5.1 lets the hardware adjust it all the time (`ESP_ENABLE_PVT`, "must
enable for MP"). `backend/jc4880/cmd/coreclock` has a port of that, and compares 360 MHz
with and without it, and 180 MHz. If the adjustment stops the damage:

1. let `Open` start it and go back to 360 MHz;
2. run the gallery and the weather app for hours, warm and cold, because the
   board also worked for hours before this began;
3. offer it to TinyGo, and remove it here once a release has it.

The Waveshare P4 board may need the same; nobody has run it yet.

## Playground

Something like DartPad: write an app in the browser and use it at once.

| # | Build | State |
| --- | --- | --- |
| 1 | `backend/web` | done |
| 2 | `cmd/pad`: the page follows the files of an editor on the same PC | done |
| 3 | a website with an editor, problems by line, examples, links to share | done |
| 4 | completion, formatting, download as a project, "does it fit the board?" | formatting and completion of the toolkit are done |
| 5 | flash a board: examples from the website, own code with TinyGo on the PC | written; not yet tried on a real board |

The website needs no server that compiles, because Go's own compiler and linker
run in the browser as WebAssembly. In Chromium on the PC, 2026-12-23: 19.7 MB to
download once, then 1.8 s for the first program and 0.6 s for each one after that.
The examples come compiled and need none of this.

`playground/main.go` writes the website to a folder: the tools, what the compiler
made of the packages that can be imported, the examples, and `playground/site`.
`playground/editor` is only needed to change the editor, which is CodeMirror
(`npm ci && npm run build`; `npm test` needs a finished `playground/dist`). All of it belongs to one version of Go, so it has to be
made again for a new one.

Flashing: `playground/boards.go` lists the boards and builds for them with TinyGo,
which can't run in the browser. `playground/server.go` does that for the person
at the computer (`-http`); the public website has no server and gets the examples
ready made (`-firmware`). `playground/site/flash.js` writes with esptool-js at
115200 baud, since changing the speed reopens the port and may reset the board.
Like TinyGo's own tool, it puts the size of the flash in the header first; this
is in `image.js`, because esptool-js 0.8.0 gets the hash wrong then.

Completion uses `words.json`, which `playground/words.go` makes from the toolkit's
source: names, comments, fields, and what fits each type. `editor/complete.js` finds
the place in the code by its brackets, because code is seldom complete while someone
types. It doesn't know the types of someone's own variables, so `count.` lists
nothing yet. That needs `go/types` in the helper.

Apps run in a frame with `sandbox="allow-scripts"` and a policy that allows no
downloads. So it is a stranger to the page, which may be on the same server. Code
from a link starts only after someone presses Run. An app that never stops can
still block its frame, and in some browsers the page, until the tab is closed.

## Decisions

Agreed on 2026-12-23:

1. The name is `tinywidget`.
2. One tree of widgets and `Value[T]`, instead of Flutter's rebuilds.
3. A Material-like look first. Themes can change it.
4. Its own repository, `~/src/tinywidget`. The playground stays for
   experiments.
5. Two sets of finished sizes in the theme, `Regular` and `Compact`, instead
   of a factor that everything is multiplied by. The display picks one, and
   only the fonts of that one are linked. Numbers in an app stay pixels;
   `Theme.Px` converts.

## Sources

- S31: https://www.espressif.com/en/products/socs/esp32-s31 and
  `components/soc/esp32s31/include/soc/soc_caps.h` in ESP-IDF master
- S31 in TinyGo: https://github.com/tinygo-org/tinygo/issues/6013
- P4 heap bug: https://github.com/tinygo-org/tinygo/issues/6893
- TCP/IP: https://github.com/soypat/lneto
- TinyGo's own radio package: https://github.com/tinygo-org/espradio
- Existing TinyGo GUI: https://github.com/itohio/tinygui
