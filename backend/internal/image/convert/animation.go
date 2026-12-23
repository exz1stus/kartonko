package convert

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"math"
	"runtime"
	"sync"

	"github.com/ericpauley/go-quantize/quantize"
	"github.com/gen2brain/avif"
	"github.com/gen2brain/webp"
)

type animation struct {
	// frames are complete pictures, not changes to the one before.
	frames []image.Image
	// delays are in milliseconds.
	delays []int
	// loops is how often it plays, 0 for forever.
	loops int
}

func animatedWebP(data []byte) (*animation, error) {
	file, err := webp.DecodeAll(bytes.NewReader(data), webp.Options{AutoRotate: true})
	if err != nil {
		return nil, err
	}
	return &animation{frames: file.Image, delays: file.Delay, loops: file.LoopCount}, nil
}

func animatedAVIF(data []byte) (*animation, error) {
	file, err := avif.DecodeAll(bytes.NewReader(data), avif.Options{AutoRotate: true})
	if err != nil {
		return nil, err
	}
	delays := make([]int, len(file.Delay))
	for i, seconds := range file.Delay {
		delays[i] = int(math.Round(seconds * 1000))
	}
	return &animation{frames: file.Image, delays: delays, loops: file.LoopCount}, nil
}

func (a *animation) encodeGIF() ([]byte, error) {
	if len(a.frames) == 0 || len(a.frames) != len(a.delays) {
		return nil, errors.New("the animation has no frames")
	}
	out := &gif.GIF{
		Image:    make([]*image.Paletted, len(a.frames)),
		Delay:    make([]int, len(a.frames)),
		Disposal: make([]byte, len(a.frames)),
	}
	switch {
	case a.loops == 1:
		out.LoopCount = -1 // Play once.
	case a.loops > 1:
		out.LoopCount = a.loops - 1 // GIF counts repetitions.
	}

	var wait sync.WaitGroup
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	elapsed, shown := 0, 0
	for i, frame := range a.frames {
		// Round the end of each frame, so the errors do not add up. Browsers
		// slow down frames that are shorter than 2 hundredths of a second.
		elapsed += a.delays[i]
		out.Delay[i] = max(2, (elapsed+5)/10-shown)
		shown += out.Delay[i]
		// Clear the frame, or it shows through the transparent parts of the next.
		out.Disposal[i] = gif.DisposalBackground

		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wait.Done() }()
			out.Image[i] = toPaletted(frame)
		}()
	}
	wait.Wait()

	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// bayer spreads the rounding errors of colors, so gradients have no hard steps.
// Unlike error diffusion it does not flicker between frames.
var bayer = [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

func toPaletted(frame image.Image) *image.Paletted {
	bounds := image.Rect(0, 0, frame.Bounds().Dx(), frame.Bounds().Dy())
	pixels := image.NewNRGBA(bounds)
	draw.Draw(pixels, bounds, frame, frame.Bounds().Min, draw.Src)

	// The first color is transparent.
	colors := color.Palette{color.NRGBA{}}
	quantizer := quantize.MedianCutQuantizer{Aggregation: quantize.Mean}
	colors = append(colors, quantizer.Quantize(make(color.Palette, 0, 255), pixels)...)
	paletted := image.NewPaletted(bounds, colors)

	// Finding the closest color is slow, so it is done once per similar color.
	var closest [1 << 15]uint8
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			at := pixels.PixOffset(x, y)
			pixel := pixels.Pix[at : at+4 : at+4]
			if pixel[3] < 128 {
				continue // Index 0 is transparent.
			}
			offset := bayer[y%4][x%4] - 8
			r, g, b := shift(pixel[0], offset), shift(pixel[1], offset), shift(pixel[2], offset)
			key := int(r>>3)<<10 | int(g>>3)<<5 | int(b>>3)
			if closest[key] == 0 {
				// Never the transparent one.
				closest[key] = uint8(1 + colors[1:].Index(color.NRGBA{r&^7 | 4, g&^7 | 4, b&^7 | 4, 255}))
			}
			paletted.Pix[paletted.PixOffset(x, y)] = closest[key]
		}
	}
	return paletted
}

func shift(value uint8, offset int) uint8 {
	return uint8(min(255, max(0, int(value)+offset)))
}
