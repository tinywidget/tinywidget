//go:build cortexa

// camera shows the picture of a USB camera on the Radxa ZERO 3E. From the
// tinygo_rk3566 repository:
//
//	tools/build.sh rk3566 ../tinywidget/backend/radxa/camera
//	go run ./cmd/run build/camera-rk3566.elf
package main

import (
	"errors"
	"image"
	"runtime"
	"strconv"
	"time"

	tw "github.com/tinywidget/tinywidget"
	"github.com/tinywidget/tinywidget/backend/radxa"
	"github.com/tinywidget/tinywidget/backend/radxa/usbinput"
	"github.com/tinywidget/tinywidget/input"
	"github.com/tinywidget/tinywidget/paint"

	"tinygo_rk3566/camera"
	"tinygo_rk3566/camera/jpeg"
	"tinygo_rk3566/usb"
)

// view shows a picture that changes all the time.
type view struct {
	tw.Node
	w, h  int
	shown []uint16
}

func (v *view) Layout(c tw.Constraints) tw.Size { return tw.Size{W: v.w, H: v.h} }
func (v *view) Opaque() bool                    { return true }

func (v *view) Paint(c *paint.Canvas) {
	r := paint.XYWH(0, 0, v.w, v.h).Add(c.Origin).Intersect(c.Clip)
	for y := r.Y0; y < r.Y1; y++ {
		from := (y-c.Origin.Y)*v.w - c.Origin.X
		copy(c.Pix[y*c.W+r.X0:y*c.W+r.X1], v.shown[from+r.X0:from+r.X1])
	}
}

type page struct {
	tw.Scaffold
	view   *view
	spare  []uint16      // the next picture is made here
	busy   chan struct{} // has an element while the app takes the picture over
	status *tw.Value[string]
	bright *tw.Value[bool]
}

// newPage makes the page for a monitor of that size, with the picture as large as
// it fits beside the text.
func newPage(width, height int) *page {
	const side, bar = 272, 72
	w := min(width-side, (height-bar)*4/3) &^ 7
	h := w * 3 / 4
	p := &page{view: &view{w: w, h: h, shown: make([]uint16, w*h)}, spare: make([]uint16, w*h),
		busy: make(chan struct{}, 1), status: tw.NewValue("Looking for a camera"), bright: tw.NewValue(false)}
	p.AppBar = &tw.AppBar{Title: "Camera"}
	p.Body = &tw.Row{CrossAxisAlignment: tw.CrossAxisStart, Children: []tw.Widget{
		p.view,
		&tw.Expanded{Child: &tw.Padding{Padding: tw.All(16), Child: &tw.Column{Spacing: 20, CrossAxisAlignment: tw.CrossAxisStretch, Children: []tw.Widget{
			&tw.Text{Value: p.status},
			&tw.ListTile{Title: "Brighter in the dark", Subtitle: "Fewer pictures", Trailing: &tw.Switch{Value: p.bright}},
		}}}},
	}}
	return p
}

func (p *page) say(app *tw.App, s string) { app.Post(func() { p.status.Set(s) }) }

// run uses the USB port: for the camera, and for a mouse, keyboard or game
// controller.
func (p *page) run(app *tw.App, in *input.Devices) {
	h, err := usb.Open()
	if err == nil {
		err = usbinput.Run(h, in, func(d *usb.Device) {
			c, err := camera.Open(d)
			if err == camera.ErrNoCamera {
				return
			}
			for ; ; c.Stop() {
				if err == nil {
					err = p.show(app, c)
				}
				if d.Gone() {
					c.Stop() // gives its memory back
					p.say(app, "Looking for a camera")
					return
				}
				if err != nil {
					println("camera:", err.Error())
					p.say(app, err.Error())
					time.Sleep(time.Second)
					c.Stop()
					c, err = camera.Open(d)
				}
			}
		})
	}
	p.say(app, err.Error())
}

// show shows pictures until the switch changes, or there is an error.
func (p *page) show(app *tw.App, c *camera.Camera) error {
	var size camera.Size
	for _, s := range c.Sizes {
		if s.W == 640 && s.H == 480 {
			size = s
		}
	}
	if size.W == 0 {
		return errors.New("camera: it has no 640x480")
	}
	bright := p.bright.Get()
	c.KeepRate(!bright) // not all can
	if err := c.Start(size); err != nil {
		return err
	}
	since, shown := time.Now(), 0
	var decoder jpeg.Decoder
	from := &reader{}
	for p.bright.Get() == bright {
		file, err := c.Next(2 * time.Second)
		if err != nil {
			return err
		}
		from.b = file
		img, err := decoder.Decode(from)
		if err != nil {
			println("camera:", err.Error())
			continue
		}
		p.busy <- struct{}{} // until the app has taken the last one
		if err := p.convert(img); err != nil {
			return err
		}
		app.Post(func() {
			p.view.shown, p.spare = p.spare, p.view.shown
			p.view.MarkPaint()
			<-p.busy
		})
		shown++
		if d := time.Since(since); d > 2*time.Second {
			ms := int(d.Milliseconds())
			rate := strconv.Itoa((shown*1000+ms/2)/ms) + " pictures a second"
			println("camera:", rate+", damaged", c.Damaged, "skipped", c.Skipped, "late", c.Late)
			p.say(app, c.Name+"\n"+rate)
			since, shown = time.Now(), 0
		}
	}
	return nil
}

// reader gives the decoder a little at a time, and lets the other goroutines
// run in between.
type reader struct{ b []byte }

func (r *reader) Read(b []byte) (int, error) {
	runtime.Gosched()
	n := copy(b[:min(len(b), 1024)], r.b)
	r.b = r.b[n:]
	if n == 0 {
		return 0, errors.New("camera: the picture ends too soon")
	}
	return n, nil
}

// convert makes p.spare from a picture of any size, by taking the nearest
// pixel of each.
func (p *page) convert(img image.Image) error {
	y, ok := img.(*image.YCbCr)
	if !ok {
		return errors.New("camera: the picture has no colours")
	}
	w, h := p.view.w, p.view.h
	iw, ih := y.Rect.Dx(), y.Rect.Dy()
	shift, down := uint(0), 1
	switch y.SubsampleRatio {
	case image.YCbCrSubsampleRatio422:
		shift = 1
	case image.YCbCrSubsampleRatio420:
		shift, down = 1, 2
	case image.YCbCrSubsampleRatio444:
	default:
		return errors.New("camera: the picture has an unusual format")
	}
	step := iw << 16 / w
	for row := range h {
		if row%60 == 0 {
			runtime.Gosched()
		}
		from := row * ih / h
		light := y.Y[from*y.YStride:][:iw]
		cb, cr := y.Cb[from/down*y.CStride:], y.Cr[from/down*y.CStride:]
		out := p.spare[row*w:][:w]
		at := step / 2
		for i := range out {
			x := at >> 16
			at += step
			l, b, r := int32(light[x])<<16+1<<15, int32(cb[x>>shift])-128, int32(cr[x>>shift])-128
			red, green, blue := (l+91881*r)>>16, (l-22554*b-46802*r)>>16, (l+116130*b)>>16
			if uint32(red|green|blue) > 255 {
				red, green, blue = min(max(red, 0), 255), min(max(green, 0), 255), min(max(blue, 0), 255)
			}
			out[i] = uint16(red>>3<<11 | green>>2<<5 | blue>>3)
		}
	}
	return nil
}

func main() {
	println("camera: start")
	board, err := radxa.Open()
	if err == nil {
		p, in := newPage(board.Size()), input.New()
		app := tw.NewApp(board, board, p)
		app.AddInput(in)
		go p.run(app, in)
		err = app.Run()
	}
	println("camera:", err.Error())
}
