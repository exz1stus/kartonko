package dav

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxNameBytes leaves room for the ID and the extension in the 255 bytes that
// file systems allow.
const maxNameBytes = 200

// entry is something that needs a name in a folder.
type entry struct {
	name      string
	id        uint
	extension string // With its dot, or empty for folders.
}

// uniqueNames returns the names of everything in a folder. What has no name, or
// one that is not the only one in the folder, gets its ID in it.
func uniqueNames(entries []entry) []string {
	plain := make([]string, len(entries))
	numbered := make([]string, len(entries))
	used := map[string]int{} // In lower case, because Windows and macOS ignore it.
	for i, e := range entries {
		if name := cleanName(e.name); name == "" {
			numbered[i] = fmt.Sprintf("%d%s", e.id, e.extension)
		} else {
			plain[i] = name + e.extension
			numbered[i] = fmt.Sprintf("%s-%d%s", name, e.id, e.extension)
			used[strings.ToLower(plain[i])]++
		}
	}
	// Somebody can call something like another one with its ID.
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

// cleanName makes a name work on every system.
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
	if strings.Trim(name, ". ") == "" {
		return "" // Dots alone lead to other folders.
	}
	return strings.TrimSpace(name)
}

// imageExtensions are those that image.ToSupportedFormat reads.
var imageExtensions = []string{".jpg", ".jpeg", ".jfif", ".png", ".gif", ".webp", ".avif", ".heic", ".heif", ".jxl", ".bmp", ".tif", ".tiff", ".ico", ".psd"}

func isImage(name string) bool {
	return !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "~") && slices.Contains(imageExtensions, strings.ToLower(path.Ext(name)))
}

// isTemporary tells if a name looks like that of a file that a program or system
// makes for itself, such as ".DS_Store" or "cat.jpg.Xy12Zq". Others are refused,
// because they would disappear.
func isTemporary(name string) bool {
	extension := strings.ToLower(path.Ext(name))
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~") || strings.HasSuffix(name, "~") ||
		extension == ".tmp" || extension == ".part" ||
		extension != ".bak" && !isImage(name) && isImage(strings.TrimSuffix(name, path.Ext(name)))
}
