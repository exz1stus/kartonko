package ranking

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Results are merged with reciprocal rank fusion. An image found by similarity
// at position n scores 1/(rankOffset+n); a full match of a name or tag scores
// slightly more than the best similarity.
const (
	rankOffset  = 60
	matchWeight = 1.2
	// An image with exactly this name comes before everything else.
	exactNameBonus = 1
)

// Candidate is an image whose name or tags may match the query.
type Candidate struct {
	ID       uint
	Filename string
	Tags     []string
}

var extension = regexp.MustCompile(`(?i)\.(jpe?g|png|gif|webp|avif|bmp|mp4|webm)$`)

// QueryWords returns the words of a query, without an image file extension.
func QueryWords(text string) []string {
	return Words(extension.ReplaceAllString(strings.TrimSpace(text), ""))
}

// LookupWords extends query words with what else to look up to find all
// candidates: the query written as one word, and short words with neighboring
// letters swapped back. Those have too little in common with the right word for
// a trigram index.
func LookupWords(query []string) []string {
	lookup := slices.Clone(query)
	if len(query) > 1 {
		lookup = append(lookup, strings.Join(query, ""))
	}
	for _, word := range query {
		letters := []rune(word)
		if allowedTypos(word) == 0 || len(letters) > 7 {
			continue
		}
		for i := 1; i < len(letters)-1; i++ {
			swapped := slices.Clone(letters)
			swapped[i], swapped[i+1] = swapped[i+1], swapped[i]
			lookup = append(lookup, string(swapped))
		}
	}
	slices.Sort(lookup)
	return slices.Compact(lookup)
}

// Rank orders images by how well they match the query words by name, tags and
// similarity. similar lists image IDs by similarity, best first.
func Rank(query []string, candidates []Candidate, similar []uint) []uint {
	scores := make(map[uint]float64, len(similar)+len(candidates))
	position := make(map[uint]int, len(similar))
	for i, id := range similar {
		position[id] = i
		scores[id] = 1 / float64(rankOffset+i+1)
	}
	for id, score := range matchScores(query, candidates, len(similar)) {
		scores[id] += score
	}

	ids := make([]uint, 0, len(scores))
	for id := range scores {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uint) int {
		if order := cmp.Compare(scores[b], scores[a]); order != 0 {
			return order
		}
		return cmp.Compare(b, a) // Newest first.
	})
	return ids
}

// clearName is how much of a query a name or tag has to match to belong to the
// result, if there is no order that puts weak matches last.
const clearName = 0.75

// ClearNames returns the candidates whose name or tags match most of a query.
func ClearNames(query []string, candidates []Candidate) []uint {
	ids := []uint{}
	scores := matchScores(query, candidates, 0)
	for _, candidate := range candidates {
		if scores[candidate.ID] >= clearName*matchWeight/(rankOffset+1) {
			ids = append(ids, candidate.ID)
		}
	}
	return ids
}

func matchScores(query []string, candidates []Candidate, total int) map[uint]float64 {
	if len(query) == 0 {
		return nil
	}
	joined := strings.Join(query, "")
	total = max(total, len(candidates))

	type match struct {
		words []float64 // Quality for each query word.
		whole float64   // Quality of the query as one word: "old man" and "oldman".
		exact bool
	}
	matches := make([]match, len(candidates))
	frequency := make([]int, len(query))
	for i, candidate := range candidates {
		name := QueryWords(candidate.Filename)
		current := match{words: make([]float64, len(query)), exact: strings.Join(name, "") == joined}
		for _, phrase := range append([][]string{name}, tagWords(candidate.Tags)...) {
			current.whole = max(current.whole, matchWord(joined, strings.Join(phrase, "")))
			for _, word := range phrase {
				for j, queryWord := range query {
					current.words[j] = max(current.words[j], matchWord(queryWord, word))
				}
			}
		}
		for j, quality := range current.words {
			if quality > 0 {
				frequency[j]++
			}
		}
		matches[i] = current
	}

	// Rare words tell more than words that most images have in their name.
	weights := make([]float64, len(query))
	sum := 0.0
	for j, count := range frequency {
		weights[j] = math.Log(1 + float64(total)/float64(max(count, 1)))
		sum += weights[j]
	}

	scores := make(map[uint]float64, len(candidates))
	for i, candidate := range candidates {
		covered := 0.0
		for j, quality := range matches[i].words {
			covered += quality * weights[j] / sum
		}
		score := matchWeight * max(covered, matches[i].whole) / (rankOffset + 1)
		if matches[i].exact {
			score += exactNameBonus
		}
		if score > 0 {
			scores[candidate.ID] = score
		}
	}
	return scores
}

func tagWords(tags []string) [][]string {
	words := make([][]string, 0, len(tags))
	for _, tag := range tags {
		words = append(words, Words(tag))
	}
	return words
}
