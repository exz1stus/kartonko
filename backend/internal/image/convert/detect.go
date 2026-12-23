package convert

import (
	"bytes"
	"slices"
)

var signatures = []struct{ prefix, format string }{
	{"\xff\xd8\xff", "jpg"},
	{"\x89PNG", "png"},
	{"GIF8", "gif"},
	{"BM", "bmp"},
	{"II*\x00", "tiff"},
	{"MM\x00*", "tiff"},
	{"8BPS", "psd"},
	{"\x00\x00\x01\x00", "ico"},
	{"\xff\x0a", "jxl"},
	{"\x00\x00\x00\x0cJXL ", "jxl"},
}

// Detect names the image format of a file by its first bytes, or returns "".
// frontend/lib/image/imageFormats.ts does the same to announce conversions.
func Detect(data []byte) string {
	for _, signature := range signatures {
		if bytes.HasPrefix(data, []byte(signature.prefix)) {
			return signature.format
		}
	}
	if len(data) < 16 {
		return ""
	}
	if string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp"
	}
	if string(data[4:8]) == "ftyp" {
		return detectHEIF(data)
	}
	return ""
}

// detectHEIF tells AVIF and HEIC apart. The main brand may only name the
// container, so the list of compatible brands counts too.
func detectHEIF(data []byte) string {
	size := int(data[2])<<8 | int(data[3])
	brands := []string{string(data[8:12])}
	for offset := 16; offset+4 <= min(size, len(data)); offset += 4 {
		brands = append(brands, string(data[offset:offset+4]))
	}
	has := func(names ...string) bool {
		return slices.ContainsFunc(names, func(name string) bool { return slices.Contains(brands, name) })
	}
	switch {
	case has("avif", "avis"):
		return "avif"
	case has("heic", "heix", "heim", "heis", "hevc", "hevx"):
		return "heic"
	}
	return ""
}
