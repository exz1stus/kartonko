// Package convert turns image files of many formats into the ones that every
// browser can show: JPEG, PNG and GIF.
package convert

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/heic"
	"github.com/gen2brain/jpegxl"
	"github.com/gen2brain/webp"
	"github.com/oov/psd"
	"github.com/sergeymakinen/go-ico"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

const (
	// maxPixels limits the memory for a small file that unpacks to a huge
	// image. It counts all frames of an animation.
	maxPixels   = 100_000_000
	jpegQuality = 92
)

var (
	ErrUnknownFormat = errors.New("the file is not a known image format")
	ErrTooLarge      = errors.New("the image has too many pixels to be converted")
)

type decoder struct {
	config func(io.Reader) (image.Config, error)
	decode func(io.Reader) (image.Image, error)
	// animation is nil for formats that are only read as still images.
	animation func(data []byte) (*animation, error)
	// lossless formats become PNG, the others JPEG unless they are transparent.
	lossless bool
}

var decoders = map[string]decoder{
	"webp": {
		config:    webp.DecodeConfig,
		decode:    func(r io.Reader) (image.Image, error) { return webp.Decode(r, webp.Options{AutoRotate: true}) },
		animation: animatedWebP,
	},
	"avif": {
		config:    avif.DecodeConfig,
		decode:    func(r io.Reader) (image.Image, error) { return avif.Decode(r, avif.Options{AutoRotate: true}) },
		animation: animatedAVIF,
	},
	"heic": {config: heic.DecodeConfig, decode: heic.Decode},
	"jxl":  {config: jpegxl.DecodeConfig, decode: jpegxl.Decode},
	"bmp":  {config: bmp.DecodeConfig, decode: bmp.Decode, lossless: true},
	"tiff": {config: tiff.DecodeConfig, decode: tiff.Decode, lossless: true},
	"ico":  {config: ico.DecodeConfig, decode: ico.Decode, lossless: true},
	"psd":  {config: psdConfig, decode: decodePSD, lossless: true},
}

// ToWeb returns the file as "jpg", "png" or "gif". Files that already have one
// of these formats are returned unchanged. The format is read from the content,
// because names and MIME types are often wrong.
func ToWeb(data []byte) (converted []byte, format string, err error) {
	source := Detect(data)
	switch source {
	case "":
		return nil, "", ErrUnknownFormat
	case "jpg", "png", "gif":
		return data, source, nil
	}
	// The decoders are complex and the files are not trusted.
	defer func() {
		if cause := recover(); cause != nil {
			converted, format, err = nil, "", fmt.Errorf("read %s: %v", source, cause)
		}
	}()

	decoder := decoders[source]
	config, err := decoder.config(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", source, err)
	}
	if err := checkSize(config, 1); err != nil {
		return nil, "", err
	}

	if decoder.animation != nil {
		frames := frameCount(source, data)
		if frames > 1 {
			if err := checkSize(config, frames); err != nil {
				return nil, "", err
			}
			animation, err := decoder.animation(data)
			if err != nil {
				return nil, "", fmt.Errorf("read %s: %w", source, err)
			}
			converted, err = animation.encodeGIF()
			return converted, "gif", err
		}
	}

	picture, err := decoder.decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", source, err)
	}
	var buf bytes.Buffer
	if decoder.lossless || !isOpaque(picture) {
		err = png.Encode(&buf, picture)
		return buf.Bytes(), "png", err
	}
	err = jpeg.Encode(&buf, picture, &jpeg.Options{Quality: jpegQuality})
	return buf.Bytes(), "jpg", err
}

func checkSize(config image.Config, frames int) error {
	if config.Width <= 0 || config.Height <= 0 {
		return errors.New("the image is empty")
	}
	if int64(config.Width)*int64(config.Height) > maxPixels/int64(frames) {
		return ErrTooLarge
	}
	return nil
}

func isOpaque(picture image.Image) bool {
	if picture, ok := picture.(interface{ Opaque() bool }); ok {
		return picture.Opaque()
	}
	bounds := picture.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, alpha := picture.At(x, y).RGBA(); alpha != 0xffff {
				return false
			}
		}
	}
	return true
}

func psdConfig(r io.Reader) (image.Config, error) {
	config, _, err := psd.DecodeConfig(r)
	return image.Config{Width: config.Rect.Dx(), Height: config.Rect.Dy()}, err
}

// decodePSD reads the flattened picture that Photoshop saves next to the layers.
func decodePSD(r io.Reader) (image.Image, error) {
	file, _, err := psd.Decode(r, &psd.DecodeOptions{SkipLayerImage: true})
	if err != nil {
		return nil, err
	}
	if file.Picker == nil {
		return nil, errors.New("the file was saved without a flattened picture")
	}
	return file.Picker, nil
}

// frameCount reads the number of frames without decoding them.
func frameCount(format string, data []byte) int {
	switch format {
	case "webp":
		frames := 0
		for offset := 12; offset+8 <= len(data); {
			if string(data[offset:offset+4]) == "ANMF" {
				frames++
			}
			size := int64(binary.LittleEndian.Uint32(data[offset+4:]))
			next := int64(offset) + 8 + size + size%2
			if next > int64(len(data)) {
				break
			}
			offset = int(next)
		}
		return frames
	case "avif":
		if string(data[8:12]) != "avis" {
			return 1
		}
		// The sample size box of a track holds its number of frames. The color
		// and transparency tracks have the same number.
		frames := 1
		for rest := data; ; {
			at := bytes.Index(rest, []byte("stsz"))
			if at < 0 || at+16 > len(rest) {
				return frames
			}
			frames = max(frames, int(binary.BigEndian.Uint32(rest[at+12:])))
			rest = rest[at+4:]
		}
	}
	return 1
}
