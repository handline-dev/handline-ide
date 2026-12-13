package browser

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestShotIsOnePixelPerCSSPixelUnlessFull(t *testing.T) {
	p := page(t, testBrowser(t))
	if _, err := p.Open(`data:text/html,<body style="margin:0"><div style="height:200px"></div><div style="height:800px;background:red"></div>`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.c.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": 400, "height": 300, "deviceScaleFactor": 2,
		"mobile": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Eval("scrollTo(0, 200)"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		o    Shot
		w, h int
	}{
		{Shot{}, 400, 300},
		{Shot{DevicePixels: true}, 800, 600},
		{Shot{WholePage: true}, 400, 1000},
		{Shot{WholePage: true, DevicePixels: true}, 800, 2000},
	} {
		if c.o.WholePage {
			// The page is the window less a classic scrollbar, which macOS draws when a mouse is attached.
			var pageW int
			if err := p.eval("document.documentElement.scrollWidth", &pageW); err != nil {
				t.Fatal(err)
			}
			c.w = c.w * pageW / 400
		}
		file := filepath.Join(t.TempDir(), "s.png")
		if err := p.Shot(file, c.o); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != c.w || b.Dy() != c.h {
			t.Errorf("%+v: %dx%d; want %dx%d", c.o, b.Dx(), b.Dy(), c.w, c.h)
		}
		if r, g, _, _ := img.At(5, 5).RGBA(); !c.o.WholePage && (r>>8 < 200 || g>>8 > 50) {
			t.Errorf("%+v: the window shot is not of the scrolled window: its corner is not red", c.o)
		}
	}
}
