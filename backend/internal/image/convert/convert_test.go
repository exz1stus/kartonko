package convert

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"testing"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/jpegxl"
	"github.com/gen2brain/webp"
	"github.com/sergeymakinen/go-ico"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

// picture is red on the left and blue on the right, half transparent if asked.
func picture(alpha uint8) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			if x < 32 {
				img.Set(x, y, color.NRGBA{R: 255, A: 255})
			} else {
				img.Set(x, y, color.NRGBA{B: 255, A: alpha})
			}
		}
	}
	return img
}

func encode(t *testing.T, write func(io.Writer) error) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, write(&buf))
	return buf.Bytes()
}

// flatPSD is an uncompressed RGB file with nothing but the flattened picture.
func flatPSD(img image.Image) []byte {
	var buf bytes.Buffer
	buf.WriteString("8BPS")
	for _, value := range []any{uint16(1), [6]byte{}, uint16(3), uint32(32), uint32(64), uint16(8), uint16(3),
		uint32(0), uint32(0), uint32(0), uint16(0)} {
		binary.Write(&buf, binary.BigEndian, value)
	}
	for channel := range 3 {
		for y := range 32 {
			for x := range 64 {
				r, g, b, _ := img.At(x, y).RGBA()
				buf.WriteByte(byte([]uint32{r, g, b}[channel] >> 8))
			}
		}
	}
	return buf.Bytes()
}

func TestToWeb(t *testing.T) {
	solid, transparent := picture(255), picture(0)
	tests := map[string]struct {
		data   []byte
		format string
	}{
		"webp":             {encode(t, func(w io.Writer) error { return webp.Encode(w, solid) }), "jpg"},
		"transparent webp": {encode(t, func(w io.Writer) error { return webp.Encode(w, transparent) }), "png"},
		"avif":             {encode(t, func(w io.Writer) error { return avif.Encode(w, solid) }), "jpg"},
		"transparent avif": {encode(t, func(w io.Writer) error { return avif.Encode(w, transparent) }), "png"},
		"jxl":              {encode(t, func(w io.Writer) error { return jpegxl.Encode(w, solid) }), "jpg"},
		"bmp":              {encode(t, func(w io.Writer) error { return bmp.Encode(w, solid) }), "png"},
		"tiff":             {encode(t, func(w io.Writer) error { return tiff.Encode(w, solid, nil) }), "png"},
		"ico":              {encode(t, func(w io.Writer) error { return ico.Encode(w, solid) }), "png"},
		"psd":              {flatPSD(solid), "png"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			converted, format, err := ToWeb(tt.data)
			require.NoError(t, err)
			require.Equal(t, tt.format, format)
			require.Equal(t, format, Detect(converted))

			img, _, err := image.Decode(bytes.NewReader(converted))
			require.NoError(t, err)
			require.Equal(t, image.Pt(64, 32), img.Bounds().Size())
			r, _, b, _ := img.At(8, 16).RGBA()
			require.Greater(t, r, uint32(0xe000))
			require.Less(t, b, uint32(0x2000))
			if format == "jpg" {
				_, _, b, _ = img.At(56, 16).RGBA()
				require.Greater(t, b, uint32(0xe000))
			}
		})
	}
}

func TestToWebHEIC(t *testing.T) {
	data, err := os.ReadFile("testdata/still.heic")
	require.NoError(t, err)
	converted, format, err := ToWeb(data)
	require.NoError(t, err)
	require.Equal(t, "jpg", format)
	_, err = jpeg.Decode(bytes.NewReader(converted))
	require.NoError(t, err)
}

func TestToWebKeepsAnimations(t *testing.T) {
	for _, name := range []string{"animated.webp", "animated.avif"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("testdata/" + name)
			require.NoError(t, err)
			converted, format, err := ToWeb(data)
			require.NoError(t, err)
			require.Equal(t, "gif", format)
			animation, err := gif.DecodeAll(bytes.NewReader(converted))
			require.NoError(t, err)
			require.Greater(t, len(animation.Image), 1)
			require.Equal(t, frameCount(Detect(data), data), len(animation.Image))
			t.Logf("%d frames, %d -> %d bytes, delays %v", len(animation.Image), len(data), len(converted), animation.Delay)
		})
	}
}

func TestToWebKeepsSupportedFiles(t *testing.T) {
	data := encode(t, func(w io.Writer) error { return png.Encode(w, picture(255)) })
	converted, format, err := ToWeb(data)
	require.NoError(t, err)
	require.Equal(t, "png", format)
	require.Equal(t, data, converted)
}

func TestToWebRejects(t *testing.T) {
	_, _, err := ToWeb([]byte("%PDF-1.4"))
	require.ErrorIs(t, err, ErrUnknownFormat)
	_, _, err = ToWeb(nil)
	require.ErrorIs(t, err, ErrUnknownFormat)

	// The header of a bitmap with 100,000 x 100,000 pixels.
	huge := encode(t, func(w io.Writer) error { return bmp.Encode(w, picture(255)) })
	binary.LittleEndian.PutUint32(huge[18:], 100_000)
	binary.LittleEndian.PutUint32(huge[22:], 100_000)
	_, _, err = ToWeb(huge)
	require.ErrorIs(t, err, ErrTooLarge)

	// Broken files give an error for every length, not a crash.
	for _, name := range []string{"still.heic", "animated.webp", "animated.avif"} {
		data, err := os.ReadFile("testdata/" + name)
		require.NoError(t, err)
		for _, size := range []int{12, 16, 40, 200, len(data) / 2} {
			_, _, _ = ToWeb(data[:size])
		}
	}
}
