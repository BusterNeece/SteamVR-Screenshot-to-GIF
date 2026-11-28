package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kettek/apng"
)

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRunConvertsBothEyes(t *testing.T) {
	input := t.TempDir()
	output := filepath.Join(t.TempDir(), "output")
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			if x < 2 {
				img.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				img.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	img.Set(3, 1, color.NRGBA{})
	writePNG(t, filepath.Join(input, "stereo.PNG"), img)
	if err := os.WriteFile(filepath.Join(input, "ignored.txt"), []byte("ignored"), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := run([]string{"-shift", "0", "-delay", "120", input, output}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(output, "stereo.gif"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	animation, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(animation.Image) != 2 || animation.LoopCount != 0 ||
		animation.Delay[0] != 12 || animation.Delay[1] != 12 {
		t.Fatalf("unexpected animation: frames=%d loop=%d delays=%v", len(animation.Image), animation.LoopCount, animation.Delay)
	}
	if animation.Config.Width != 2 || animation.Config.Height != 2 {
		t.Fatalf("unexpected dimensions: %dx%d", animation.Config.Width, animation.Config.Height)
	}
	checks := []struct {
		frame, x, y int
		want        color.RGBA
	}{
		{0, 0, 0, color.RGBA{R: 255, A: 255}},
		{1, 0, 0, color.RGBA{B: 255, A: 255}},
		{1, 1, 1, color.RGBA{A: 255}},
	}
	for _, check := range checks {
		got := color.RGBAModel.Convert(animation.Image[check.frame].At(check.x, check.y)).(color.RGBA)
		if got != check.want {
			t.Errorf("frame %d pixel (%d,%d) = %v, want %v", check.frame, check.x, check.y, got, check.want)
		}
	}
}

func TestDefaultShift(t *testing.T) {
	input := t.TempDir()
	output := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 122, 1))
	writePNG(t, filepath.Join(input, "stereo.png"), img)

	var stdout, stderr bytes.Buffer
	if err := run([]string{input, output}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(output, "stereo.gif"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	animation, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if animation.Config.Width != 1 {
		t.Fatalf("width = %d, want 1", animation.Config.Width)
	}
}

func TestRunReportsErrorsAndContinues(t *testing.T) {
	input, output := t.TempDir(), t.TempDir()
	writePNG(t, filepath.Join(input, "odd.png"), image.NewRGBA(image.Rect(0, 0, 3, 1)))
	writePNG(t, filepath.Join(input, "valid.png"), image.NewRGBA(image.Rect(0, 0, 4, 1)))
	writePNG(t, filepath.Join(input, "existing.png"), image.NewRGBA(image.Rect(0, 0, 4, 1)))
	existing := filepath.Join(output, "existing.gif")
	if err := os.WriteFile(existing, []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	err := run([]string{"-shift", "0", input, output}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "odd.png") || !strings.Contains(err.Error(), "existing.png") {
		t.Fatalf("expected errors for odd and existing files, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(output, "valid.gif")); err != nil {
		t.Fatalf("valid image was not converted: %v", err)
	}
	data, err := os.ReadFile(existing)
	if err != nil || string(data) != "keep me" {
		t.Fatalf("existing output changed: %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(output, "odd.gif")); !os.IsNotExist(err) {
		t.Fatalf("odd image should not produce output: %v", err)
	}
}

func TestInvalidDelay(t *testing.T) {
	for _, delay := range []string{"0", "9", "11", "655360"} {
		t.Run(delay, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := run([]string{"-delay", delay, "input", "output"}, &stdout, &stderr); err == nil {
				t.Fatal("expected invalid delay error")
			}
		})
	}
}

func TestShiftAndLosslessAPNG(t *testing.T) {
	input := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 1))
	colors := []color.NRGBA{
		{12, 34, 56, 255}, {78, 90, 123, 255},
		{1, 2, 3, 255}, {4, 5, 6, 255},
		{7, 8, 9, 255}, {10, 11, 12, 255},
		{135, 157, 179, 255}, {201, 223, 245, 255},
	}
	for x, c := range colors {
		img.SetNRGBA(x, 0, c)
	}
	writePNG(t, filepath.Join(input, "stereo.png"), img)
	output := t.TempDir()
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-format", "apng", "-shift", "1", "-delay", "120", input, output}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(output, "stereo.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	animation, err := apng.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(animation.Frames) != 2 || animation.LoopCount != 0 {
		t.Fatalf("unexpected animation: frames=%d loop=%d", len(animation.Frames), animation.LoopCount)
	}
	for eye, frame := range animation.Frames {
		if frame.Image.Bounds().Dx() != 2 || frame.Image.Bounds().Dy() != 1 {
			t.Fatalf("frame %d has unexpected dimensions: %v", eye, frame.Image.Bounds())
		}
		if frame.DelayNumerator != 12 || frame.DelayDenominator != 100 {
			t.Errorf("frame %d has unexpected delay: %d/%d", eye, frame.DelayNumerator, frame.DelayDenominator)
		}
		for x := 0; x < 2; x++ {
			want := colors[2+eye*2+x]
			got := color.NRGBAModel.Convert(frame.Image.At(x, 0)).(color.NRGBA)
			if got != want {
				t.Errorf("frame %d pixel %d = %v, want %v", eye, x, got, want)
			}
		}
	}
}

func TestShiftGIF(t *testing.T) {
	input, output := t.TempDir(), t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 1))
	colors := []color.NRGBA{
		{255, 0, 0, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}, {0, 255, 0, 255},
		{0, 0, 255, 255}, {0, 0, 255, 255}, {255, 0, 0, 255}, {255, 0, 0, 255},
	}
	for x, c := range colors {
		img.SetNRGBA(x, 0, c)
	}
	writePNG(t, filepath.Join(input, "stereo.png"), img)
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-shift", "1", input, output}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(output, "stereo.gif"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	animation, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if animation.Config.Width != 2 {
		t.Fatalf("width = %d, want 2", animation.Config.Width)
	}
	for eye, want := range []color.NRGBA{colors[2], colors[4]} {
		got := color.NRGBAModel.Convert(animation.Image[eye].At(0, 0)).(color.NRGBA)
		if got != want {
			t.Errorf("frame %d = %v, want %v", eye, got, want)
		}
	}
}

func TestInvalidAlignmentAndFormat(t *testing.T) {
	input, output := t.TempDir(), t.TempDir()
	writePNG(t, filepath.Join(input, "stereo.png"), image.NewNRGBA(image.Rect(0, 0, 4, 1)))
	for _, args := range [][]string{
		{"-shift", "-1"},
		{"-shift", "1"},
		{"-shift", "999999"},
		{"-format", "jpeg"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := run(append(args, input, output), &stdout, &stderr); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid options created output: %v, %v", entries, err)
	}
}
