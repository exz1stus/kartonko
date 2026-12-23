package image

import (
	"bytes"
	stdimage "image"
	"image/color"
	"math"
	"math/bits"
	"slices"

	"github.com/disintegration/imaging"
)

const (
	phashInput = 32 // Side of the shrunken image that is transformed.
	phashSide  = 8  // Side of the block of low frequencies that is kept.
)

// PerceptualHash returns a pHash: 64 bits that hardly change when an image is
// resized, recompressed or recolored. Crops change it completely.
func PerceptualHash(data []byte) (int64, error) {
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return 0, err
	}
	small := imaging.Resize(img, phashInput, phashInput, imaging.Box)
	background := imaging.New(phashInput, phashInput, color.White)
	small = imaging.Overlay(background, small, stdimage.Point{}, 1)

	var pixels [phashInput][phashInput]float64
	for y := range phashInput {
		for x := range phashInput {
			pixels[y][x] = float64(color.GrayModel.Convert(small.At(x, y)).(color.Gray).Y)
		}
	}

	frequencies := make([]float64, 0, phashSide*phashSide)
	for v := range phashSide {
		for u := range phashSide {
			sum := 0.0
			for y := range phashInput {
				for x := range phashInput {
					sum += pixels[y][x] * cosines[u][x] * cosines[v][y]
				}
			}
			frequencies = append(frequencies, sum)
		}
	}

	// The first value is the brightness of the whole image, which is far larger
	// than the others and says nothing about what is in it.
	sorted := slices.Clone(frequencies[1:])
	slices.Sort(sorted)
	median := sorted[len(sorted)/2]
	var hash uint64
	for i, value := range frequencies[1:] {
		if value > median {
			hash |= 1 << i
		}
	}
	return int64(hash), nil
}

// hashDistance counts the bits in which two perceptual hashes differ.
func hashDistance(a, b int64) int {
	return bits.OnesCount64(uint64(a) ^ uint64(b))
}

var cosines = func() (table [phashSide][phashInput]float64) {
	for frequency := range phashSide {
		for position := range phashInput {
			table[frequency][position] = math.Cos(math.Pi * float64(frequency) * (2*float64(position) + 1) / (2 * phashInput))
		}
	}
	return table
}()
