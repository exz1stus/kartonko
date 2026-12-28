package dav

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"server/internal/image"
)

// maxNameBytes leaves room for the ID and the extension in the 255 bytes that
// file systems allow.
const maxNameBytes = 200

// fileName is the name of an image in a folder. It ends with the ID, because
// images can have no name, and several users can use the same one.
func fileName(img *image.ImageMetadata) string {
	name := strings.Map(func(char rune) rune {
		// Windows allows none of these.
		if unicode.IsControl(char) || strings.ContainsRune(`/\:*?"<>|`, char) {
			return '_'
		}
		return char
	}, strings.ToValidUTF8(img.Filename, "_"))
	if len(name) > maxNameBytes {
		end := maxNameBytes
		for !utf8.RuneStart(name[end]) {
			end--
		}
		name = name[:end]
	}
	if name = strings.TrimSpace(name); name != "" {
		name += "-"
	}
	return fmt.Sprintf("%s%d.%s", name, img.ID, img.ParseFormat())
}

// imageID reads the ID from the name of a file.
func imageID(name string) (uint, bool) {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 {
		return 0, false
	}
	id, err := strconv.ParseUint(name[strings.LastIndexByte(name[:dot], '-')+1:dot], 10, 63)
	return uint(id), err == nil && id != 0
}
