package ranking

import (
	"strings"
	"unicode"
)

// matchWord tells how well a query word matches a word of a name or tag, from 0
// for unrelated words to 1 for equal ones.
func matchWord(query, word string) float64 {
	if query == word {
		return 1
	}
	if isIdentifier(word) {
		// Hexadecimal names contain words like "dad" or "bee" by accident.
		if strings.HasPrefix(word, query) && len(query) >= 5 && hasDigit(query) {
			return 0.95 // Nobody types the start of a hash by chance.
		}
		if strings.HasPrefix(word, query) && (hasDigit(query) || len(query) >= 6) {
			return prefixQuality(len(query), len(word))
		}
		return 0
	}

	q, w := []rune(fold(query)), []rune(fold(word))
	if len(q) == 0 || len(w) == 0 || q[0] != w[0] {
		return 0
	}
	if string(q) == string(w) {
		return 0.95
	}
	if len(q) >= 2 && strings.HasPrefix(string(w), string(q)) {
		return prefixQuality(len(q), len(w))
	}

	typos := allowedTypos(query)
	if typos == 0 {
		return 0
	}
	whole, start := distance(q, w)
	best := 0.0
	if whole <= typos {
		best = 1 - float64(whole)/float64(max(len(q), len(w)))
	}
	if start <= typos && len(q) >= 5 && len(w) > len(q) {
		best = max(best, (1-float64(start)/float64(len(q)))*prefixQuality(len(q), len(w)))
	}
	return best
}

// prefixQuality rates an unfinished word: the more of it is typed, the better.
func prefixQuality(typed, full int) float64 {
	return 0.5 + 0.5*float64(typed)/float64(full)
}

// allowedTypos follows the usual search engine rule: short words have to be
// right, because most of their neighbors are other words.
func allowedTypos(word string) int {
	switch length := len([]rune(word)); {
	case length < 4 || hasDigit(word):
		return 0
	case length < 8:
		return 1
	default:
		return 2
	}
}

func hasDigit(word string) bool { return strings.ContainsFunc(word, unicode.IsDigit) }

// isIdentifier recognizes generated names such as hashes.
func isIdentifier(word string) bool { return len(word) >= 8 && hasDigit(word) }

// distance counts the insertions, deletions, substitutions and swaps of
// neighboring letters between query and all of word, and between query and the
// closest start of word.
func distance(query, word []rune) (whole, start int) {
	previous, current := make([]int, len(word)+1), make([]int, len(word)+1)
	var beforePrevious []int
	for j := range current {
		current[j] = j
	}
	for i := 1; i <= len(query); i++ {
		beforePrevious, previous, current = previous, current, make([]int, len(word)+1)
		current[0] = i
		for j := 1; j <= len(word); j++ {
			cost := 1
			if query[i-1] == word[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
			if i > 1 && j > 1 && query[i-1] == word[j-2] && query[i-2] == word[j-1] {
				current[j] = min(current[j], beforePrevious[j-2]+1)
			}
		}
	}
	start = current[0]
	for _, value := range current {
		start = min(start, value)
	}
	return current[len(word)], start
}
