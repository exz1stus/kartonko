// Package ranking orders images for a plain text query by combining typo-tolerant
// matching of names and tags with semantic similarity.
package ranking

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Names and tags are stored in Latin letters, so queries are transliterated the
// same way. Keep in sync with frontend/lib/sanitizeName.ts.
var cyrillicToLatin = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "h", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sht", 'ъ': "a",
	'ь': "", 'ю': "yu", 'я': "ya", 'є': "ye", 'ґ': "g", 'і': "i", 'ї': "i",
	'ў': "w", 'ы': "y", 'э': "e", 'ј': "j", 'ѓ': "gj", 'ќ': "kj", 'љ': "lj",
	'њ': "nj", 'џ': "dz", 'ѕ': "dz",
}

// Words splits text into lowercase Latin words.
func Words(text string) []string {
	var latin strings.Builder
	for _, char := range norm.NFC.String(strings.ToLower(text)) {
		if replacement, ok := cyrillicToLatin[char]; ok {
			latin.WriteString(replacement)
			continue
		}
		switch char {
		case '\'', '’', 'ʼ':
			continue
		}
		latin.WriteString(norm.NFD.String(string(char)))
	}
	plain := strings.Map(func(char rune) rune {
		if unicode.Is(unicode.Mn, char) {
			return -1
		}
		return char
	}, latin.String())
	return strings.FieldsFunc(plain, func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})
}

var spellings = strings.NewReplacer(
	"shch", "sh", "sht", "sh", "kh", "h", "zh", "z", "ts", "c", "ck", "k",
	"ph", "f", "y", "i", "j", "i", "w", "v", "q", "k",
)

// fold maps the usual ways to transliterate a word to one spelling, so that
// "babusya", "babusia" and "babusja" are equal.
func fold(word string) string {
	var folded strings.Builder
	var previous rune
	for _, char := range spellings.Replace(word) {
		if char != previous {
			folded.WriteRune(char)
		}
		previous = char
	}
	return folded.String()
}

// SanitizeName is sanitizeName of the frontend, for names that do not come from
// there.
func SanitizeName(name string) string {
	var clean strings.Builder
	for _, char := range norm.NFC.String(strings.ToLower(name)) {
		if replacement, ok := cyrillicToLatin[char]; ok {
			clean.WriteString(replacement)
			continue
		}
		switch {
		case unicode.IsSpace(char) || char == '_':
			if clean.Len() > 0 && !strings.HasSuffix(clean.String(), "_") {
				clean.WriteByte('_')
			}
		case char >= 'a' && char <= 'z' || char >= '0' && char <= '9':
			clean.WriteRune(char)
		}
	}
	return clean.String()
}
