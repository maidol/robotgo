package cuse

import (
	"errors"
	"image"
	"image/color"
	"testing"
)

var _ Driver = (*fakeDriver)(nil)
var _ Gate = (*fakeGate)(nil)

type driverCall struct {
	name      string
	x, y      int
	w, h      int
	button    string
	down      bool
	double    bool
	key       string
	mods      []string
	text      string
	amount    int
	direction string
}

type fakeDriver struct {
	calls           []driverCall
	screenW         int
	screenH         int
	scale           float64
	locationX       int
	locationY       int
	captureImg      image.Image
	errByCall       map[string]error
	moveErrAt       int
	moveCalls       int
	foregroundTitle string
	afterCall       func(driverCall)
}

func newFakeDriver() *fakeDriver {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(1, 0, color.RGBA{G: 255, A: 255})
	return &fakeDriver{
		screenW:    1920,
		screenH:    1080,
		scale:      1,
		locationX:  100,
		locationY:  100,
		captureImg: img,
		errByCall:  make(map[string]error),
	}
}

func (d *fakeDriver) record(c driverCall) error {
	d.calls = append(d.calls, c)
	if d.afterCall != nil {
		d.afterCall(c)
	}
	return d.errByCall[c.name]
}

func (d *fakeDriver) resetCalls() {
	d.calls = nil
	d.moveCalls = 0
}

func (d *fakeDriver) ScreenSize() (int, int) {
	_ = d.record(driverCall{name: "screen_size"})
	return d.screenW, d.screenH
}

func (d *fakeDriver) ScaleF() float64 {
	_ = d.record(driverCall{name: "scale_f"})
	return d.scale
}

func (d *fakeDriver) Capture(x, y, w, h int) (image.Image, error) {
	img := d.captureImg
	if img != nil && (img.Bounds().Dx() != w || img.Bounds().Dy() != h) && x >= img.Bounds().Min.X && y >= img.Bounds().Min.Y && x+w <= img.Bounds().Max.X && y+h <= img.Bounds().Max.Y {
		cropped := image.NewRGBA(image.Rect(0, 0, w, h))
		for py := 0; py < h; py++ {
			for px := 0; px < w; px++ {
				cropped.Set(px, py, img.At(x+px, y+py))
			}
		}
		img = cropped
	}
	return img, d.record(driverCall{name: "capture", x: x, y: y, w: w, h: h})
}

func (d *fakeDriver) Move(x, y int) error {
	d.moveCalls++
	err := d.record(driverCall{name: "move", x: x, y: y})
	if d.moveErrAt > 0 && d.moveCalls == d.moveErrAt {
		return errors.New("move failed")
	}
	return err
}

func (d *fakeDriver) Location() (int, int) {
	_ = d.record(driverCall{name: "location"})
	return d.locationX, d.locationY
}

func (d *fakeDriver) Click(button string, double bool) error {
	return d.record(driverCall{name: "click", button: button, double: double})
}

func (d *fakeDriver) Toggle(button string, down bool) error {
	return d.record(driverCall{name: "toggle", button: button, down: down})
}

func (d *fakeDriver) KeyToggle(key string, down bool) error {
	return d.record(driverCall{name: "key_toggle", key: key, down: down})
}

func (d *fakeDriver) KeyTap(key string, mods ...string) error {
	return d.record(driverCall{name: "key_tap", key: key, mods: append([]string(nil), mods...)})
}

func (d *fakeDriver) Type(text string) error {
	return d.record(driverCall{name: "type", text: text})
}

func (d *fakeDriver) ReadClipboard() (string, error) { return "", nil }

func (d *fakeDriver) WriteClipboard(text string) error {
	return d.record(driverCall{name: "write_clipboard", text: text})
}

func (d *fakeDriver) PasteKeys() error { return d.record(driverCall{name: "paste_keys"}) }

func (d *fakeDriver) Scroll(amount int, direction string) error {
	return d.record(driverCall{name: "scroll", amount: amount, direction: direction})
}

func (d *fakeDriver) ForegroundTitle() string {
	_ = d.record(driverCall{name: "foreground_title"})
	return d.foregroundTitle
}

type fakeGate struct {
	stopped   bool
	recordErr error
	calls     []string
	fields    []map[string]any
}

func (g *fakeGate) Stopped() bool {
	g.calls = append(g.calls, "stopped")
	return g.stopped
}

func (g *fakeGate) Record(kind string, fields map[string]any) error {
	g.calls = append(g.calls, "record:"+kind)
	copyFields := make(map[string]any, len(fields))
	for key, value := range fields {
		copyFields[key] = value
	}
	g.fields = append(g.fields, copyFields)
	return g.recordErr
}

func (g *fakeGate) resetCalls() {
	g.calls = nil
	g.fields = nil
}

func newTestExecutor(t *testing.T, d *fakeDriver, g *fakeGate) *Executor {
	t.Helper()
	if d == nil {
		d = newFakeDriver()
	}
	if g == nil {
		g = &fakeGate{}
	}
	e, err := NewExecutor(d, g, ScaleConfig{})
	if err != nil {
		t.Fatalf("NewExecutor: %v", err)
	}
	d.resetCalls()
	g.resetCalls()
	return e
}

func TestNewExecutorRequiresDriverAndGate(t *testing.T) {
	d := newFakeDriver()
	g := &fakeGate{}
	if _, err := NewExecutor(nil, g, ScaleConfig{}); err == nil {
		t.Fatal("NewExecutor accepted nil Driver")
	}
	if _, err := NewExecutor(d, nil, ScaleConfig{}); err == nil {
		t.Fatal("NewExecutor accepted nil Gate")
	}
}
