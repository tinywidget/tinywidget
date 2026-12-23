# tinywidget

A UI toolkit for TinyGo on microcontrollers with a touchscreen, using
Flutter's widget names and layout rules. It is at an early stage: see
[PLAN.md](PLAN.md) for what is there and what comes next.

```go
count := tw.NewValue(0)
page := &tw.Center{Child: &tw.Column{
	MainAxisSize: tw.MainAxisMin,
	Children: []tw.Widget{
		&tw.Text{Value: tw.Map(count, strconv.Itoa), Style: tw.DisplayLarge},
		&tw.FilledButton{Label: "Add one", OnPressed: func() { count.Set(count.Get() + 1) }},
	},
}}
err := tw.NewApp(display, touch, page).Run()
```

Unlike in Flutter, an app builds its screen once. `count.Set` redraws just the
text that shows the count.

## Try the examples

`counter`, `elements` (a list with buttons), `form` (text fields and the
keyboard), `gallery` (all widgets) and `wifi` (shows the networks around and
joins one).

On a PC:

    cd backend/desktop
    go run ./cmd/elements

On the Guition JC4880P443C, with `tinygo_gui_playground` next to this
repository:

    cd backend/jc4880
    tinygo flash -target=targets/jc4880p443.json -serial=usb -port /dev/ttyACM0 ./cmd/elements

On the PC, `wifi` uses a pretend radio, whose networks have the password
"password". On the board it also needs `tiny_esp_hosted` next to this
repository.

## Tests

    go test ./...

`widgettest` runs an app without a screen and can save what it shows as a PNG.

The fonts are the Go fonts (BSD 3-clause) and most icons are Google's Material
Icons (Apache License 2.0), converted by the programs in `tools/genfont`.
