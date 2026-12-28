package dav

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"server/internal/image"
)

// maxNameBytes leaves room for the ID and the extension in the 255 bytes that
// file systems allow.
const maxNameBytes = 200

// fileNames returns the names of the images in a folder. Images without a name,
// or whose name is not the only one in the folder, get their ID in it.
func fileNames(images []*image.ImageMetadata) []string {
	plain := make([]string, len(images))
	numbered := make([]string, len(images))
	used := map[string]int{} // In lower case, because Windows and macOS ignore it.
	for i, img := range images {
		name, extension := cleanName(img.Filename), img.ParseFormat().String()
		if name == "" {
			numbered[i] = fmt.Sprintf("%d.%s", img.ID, extension)
		} else {
			plain[i] = name + "." + extension
			numbered[i] = fmt.Sprintf("%s-%d.%s", name, img.ID, extension)
			used[strings.ToLower(plain[i])]++
		}
	}
	// Somebody can call an image like another one with its ID.
	for _, name := range numbered {
		used[strings.ToLower(name)]++
	}
	for i := range plain {
		if plain[i] == "" || used[strings.ToLower(plain[i])] > 1 {
			plain[i] = numbered[i]
		}
	}
	return plain
}

// cleanName makes the name of an image work on every system.
func cleanName(name string) string {
	name = strings.Map(func(char rune) rune {
		// Windows allows none of these.
		if unicode.IsControl(char) || strings.ContainsRune(`/\:*?"<>|`, char) {
			return '_'
		}
		return char
	}, strings.ToValidUTF8(name, "_"))
	if len(name) > maxNameBytes {
		end := maxNameBytes
		for !utf8.RuneStart(name[end]) {
			end--
		}
		name = name[:end]
	}
	return strings.TrimSpace(name)
}
