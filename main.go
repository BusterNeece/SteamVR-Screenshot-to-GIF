package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kettek/apng"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("steamvrto3d", flag.ContinueOnError)
	flags.SetOutput(stderr)
	delay := flags.Int("delay", 200, "duration of each frame in milliseconds (10-655350, multiple of 10)")
	shift := flags.Int("shift", 30, "shift each eye outward by this many pixels")
	format := flags.String("format", "gif", "output format: gif or apng")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: steamvrto3d [options] <intake-directory> <output-directory>")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 2 {
		flags.Usage()
		return errors.New("expected an intake directory and an output directory")
	}
	if *delay < 10 || *delay > 655350 || *delay%10 != 0 {
		return errors.New("delay must be a multiple of 10 milliseconds between 10 and 655350")
	}
	if *shift < 0 {
		return errors.New("shift must not be negative")
	}
	if *format != "gif" && *format != "apng" {
		return errors.New("format must be gif or apng")
	}

	inputDir, outputDir := flags.Arg(0), flags.Arg(1)
	entries, err := os.ReadDir(inputDir)
	if err != nil {
		return fmt.Errorf("read intake directory: %w", err)
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	var failures []error
	count := 0
	for _, entry := range entries {
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if !entry.Type().IsRegular() || (ext != ".jpg" && ext != ".jpeg" && ext != ".png") {
			continue
		}
		count++
		input := filepath.Join(inputDir, entry.Name())
		outputExt := ".gif"
		if *format == "apng" {
			outputExt = ".png"
		}
		output := filepath.Join(outputDir, strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))+outputExt)
		if err := convertFile(input, output, *delay/10, *shift, *format); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", input, err))
			continue
		}
		fmt.Fprintf(stdout, "%s -> %s\n", input, output)
	}
	if count == 0 {
		return errors.New("no JPEG or PNG images found in intake directory")
	}
	return errors.Join(failures...)
}

func convertFile(input, output string, delay, shift int, format string) error {
	src, err := os.Open(input)
	if err != nil {
		return fmt.Errorf("open image: %w", err)
	}
	img, _, decodeErr := image.Decode(src)
	closeErr := src.Close()
	if decodeErr != nil {
		return fmt.Errorf("decode image: %w", decodeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close image: %w", closeErr)
	}

	bounds := img.Bounds()
	if bounds.Dx() < 2 || bounds.Dx()%2 != 0 || bounds.Dy() < 1 {
		return errors.New("image must have a positive height and an even width of at least 2 pixels")
	}
	eyeWidth, height := bounds.Dx()/2, bounds.Dy()
	if shift > (eyeWidth-1)/2 {
		return errors.New("shift leaves no overlapping pixels between the eyes")
	}
	width := eyeWidth - 2*shift
	if format == "gif" && (width > 65535 || height > 65535) {
		return errors.New("eye image dimensions exceed the GIF limit of 65535 pixels")
	}

	frameBounds := image.Rect(0, 0, width, height)
	if format == "apng" {
		return writeAPNG(output, img, bounds, frameBounds, eyeWidth, shift, delay)
	}
	return writeGIF(output, img, bounds, frameBounds, eyeWidth, shift, delay)
}

func writeGIF(output string, img image.Image, bounds, frameBounds image.Rectangle, eyeWidth, shift, delay int) error {
	animation := &gif.GIF{LoopCount: 0}
	for eye := 0; eye < 2; eye++ {
		opaque := generateFrame(img, bounds, frameBounds, eyeWidth, shift, eye)
		frame := image.NewPaletted(frameBounds, palette.Plan9)
		draw.FloydSteinberg.Draw(frame, frameBounds, opaque, image.Point{})
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, delay)
	}

	return writeOutput(output, func(dst io.Writer) error {
		return gif.EncodeAll(dst, animation)
	})
}

func writeAPNG(output string, img image.Image, bounds, frameBounds image.Rectangle, eyeWidth, shift, delay int) error {
	animation := apng.APNG{LoopCount: 0}
	for eye := 0; eye < 2; eye++ {
		animation.Frames = append(animation.Frames, apng.Frame{
			Image:            generateFrame(img, bounds, frameBounds, eyeWidth, shift, eye),
			DelayNumerator:   uint16(delay),
			DelayDenominator: 100,
		})
	}

	return writeOutput(output, func(dst io.Writer) error {
		return apng.Encode(dst, animation)
	})
}

func generateFrame(img image.Image, bounds, frameBounds image.Rectangle, eyeWidth, shift, eye int) *image.NRGBA {
	opaque := image.NewNRGBA(frameBounds)
	draw.Draw(opaque, frameBounds, image.NewUniform(color.Black), image.Point{}, draw.Src)
	draw.Draw(opaque, frameBounds, img, bounds.Min.Add(image.Pt(eye*eyeWidth+(1-eye)*2*shift, 0)), draw.Over)
	return opaque
}

func writeOutput(output string, encode func(io.Writer) error) error {
	dst, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return fmt.Errorf("create output (existing files are not overwritten): %w", err)
	}
	encodeErr := encode(dst)
	closeErr := dst.Close()
	if encodeErr != nil || closeErr != nil {
		err := errors.Join(encodeErr, closeErr)
		if removeErr := os.Remove(output); removeErr != nil {
			err = errors.Join(err, fmt.Errorf("remove incomplete output: %w", removeErr))
		}
		return fmt.Errorf("write animation: %w", err)
	}
	return nil
}
