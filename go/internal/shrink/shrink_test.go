package shrink

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/internal/shrink/shrinktest"
)

func TestARetinaPNGSaysTwoAndShrinksToHalfWithBlocksAveraged(t *testing.T) {
	raw := shrinktest.Retina(t)
	if d := Density(raw); d != 2 {
		t.Errorf("density %v, want 2 for 144 dpi", d)
	}
	if d := Density(raw[:40]); d != 0 {
		t.Errorf("a cut file: density %v, want 0", d)
	}
	file := filepath.Join(t.TempDir(), "s.png")
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := File(file, 1); err != nil {
		t.Fatal(err)
	}
	if same, _ := os.ReadFile(file); string(same) != string(raw) {
		t.Error("a scale of 1 rewrote the file")
	}
	if err := File(file, 2); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 20 || b.Dy() != 10 {
		t.Fatalf("%dx%d, want 20x10", b.Dx(), b.Dy())
	}
	if r, _, _, _ := img.At(3, 3).RGBA(); r>>8 < 120 || r>>8 > 135 {
		t.Errorf("a black and white checker block is %d, want the grey between", r>>8)
	}
}

func TestANonWholeScaleCoversEveryPixel(t *testing.T) {
	raw := shrinktest.Retina(t)
	file := filepath.Join(t.TempDir(), "s.png")
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := File(file, 2.625); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width != 15 || cfg.Height != 8 {
		t.Errorf("%dx%d, %v; want 15x8", cfg.Width, cfg.Height, err)
	}
}
