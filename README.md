# SteamVR Screenshot to Stereoscopic "Wigglegram" Converter

Convert side-by-side SteamVR screenshots into looping, two-frame stereoscopic
GIFs or animated PNGs (APNG).
Go 1.20 or newer is required.

Windows and Linux x86-64 binaries are available as artifacts from the GitHub
Actions build for each push. After extracting the Linux artifact, run
`chmod +x steamvrto3d` to make the binary executable.

```powershell
go run . -delay 200 .\intake .\output
```

For full-color animation and an alignment shift:

```powershell
go run . -format apng -shift 5 -delay 200 .\intake .\output
```

The two positional arguments are the intake and output directories. The program
processes JPEG and PNG files directly inside the intake directory (not its
subdirectories), creating an animation with the same base name for each image.
The output directory is created if needed. Existing output files are never
overwritten; errors are reported and other images are still processed. Use
different intake and output directories for PNG inputs and APNG output.

The left half becomes the first frame and the right half the second, and the animation
loops indefinitely. Images must have an even width. Transparent PNG pixels are
flattened against black.

`-shift` moves the left eye left and the right eye right by the given number
of pixels (default 30). Both frames are cropped to their shared area, so the
output is narrower than one eye by twice the shift. The shift must leave at
least one pixel of overlap.

`-format` selects `gif` (default, `.gif`) or `apng` (`.png`). GIF is limited to
256 colors per frame and uses dithering. APNG preserves full color without GIF
quantization at 8 bits per color channel; existing JPEG compression artifacts
remain, and higher-bit-depth PNG inputs are reduced to 8 bits per channel.
APNG playback requires a compatible viewer; other viewers may display only
its first frame.

`-delay` sets the duration of **each** frame in milliseconds; it defaults to
200. Timing has 10 ms precision, so the value must be a multiple of 10
between 10 and 655350. Some viewers may impose their own minimum frame delay.
Place flags before the directory arguments.
