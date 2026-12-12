package sim

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sizeOf(t *testing.T, file string) (int, int) {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	return c.Width, c.Height
}

func TestAnIOSScreenshotIsInPointsUnlessFull(t *testing.T) {
	d := newDriver(t, "x") // its screen is 420x912 points
	pic := pngOf(t, 1260, 2736)
	e := &Env{Run: func(name string, args ...string) ([]byte, error) {
		return nil, os.WriteFile(args[len(args)-1], pic, 0o644)
	}}
	b := &Booted{Platform: "ios", ID: "U1", Name: "iPhone", Port: d.port()}
	for _, c := range []struct {
		o    Shot
		w, h int
	}{{Shot{}, 420, 912}, {Shot{DevicePixels: true}, 1260, 2736}} {
		file := filepath.Join(t.TempDir(), "s.png")
		if err := e.Screenshot(b, file, c.o); err != nil {
			t.Fatal(err)
		}
		if w, h := sizeOf(t, file); w != c.w || h != c.h {
			t.Errorf("%+v: %dx%d, want %dx%d", c.o, w, h, c.w, c.h)
		}
	}
}

func TestAnAndroidScreenshotIsInDensityIndependentPixelsUnlessFull(t *testing.T) {
	sdk := t.TempDir()
	if err := os.MkdirAll(filepath.Join(sdk, "platform-tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sdk, "platform-tools", "adb"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANDROID_HOME", sdk)
	pic := pngOf(t, 1080, 2400)
	density := "Physical density: 420\n"
	e := &Env{Run: func(name string, args ...string) ([]byte, error) {
		switch {
		case slices.Equal(args, []string{"-s", "emulator-5554", "exec-out", "screencap", "-p"}):
			return pic, nil
		case slices.Equal(args, []string{"-s", "emulator-5554", "shell", "wm", "density"}):
			return []byte(density), nil
		}
		t.Errorf("adb %v", args)
		return nil, nil
	}}
	b := &Booted{Platform: "android", Serial: "emulator-5554"}
	for _, c := range []struct {
		density string
		o       Shot
		w, h    int
	}{
		{"Physical density: 420\n", Shot{}, 411, 914},
		{"Physical density: 420\nOverride density: 480\n", Shot{}, 360, 800},
		{"Physical density: 420\n", Shot{DevicePixels: true}, 1080, 2400},
		{"error: no display\n", Shot{}, 1080, 2400},
	} {
		density = c.density
		file := filepath.Join(t.TempDir(), "s.png")
		if err := e.Screenshot(b, file, c.o); err != nil {
			t.Fatal(err)
		}
		if w, h := sizeOf(t, file); w != c.w || h != c.h {
			t.Errorf("%q %+v: %dx%d, want %dx%d", c.density, c.o, w, h, c.w, c.h)
		}
	}
}
