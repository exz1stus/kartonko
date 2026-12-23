package ranking

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWords(t *testing.T) {
	for text, expected := range map[string][]string{
		"Old man, smiling!": {"old", "man", "smiling"},
		"pinterest_cat-1":   {"pinterest", "cat", "1"},
		"Чорний кіт":        {"chorniy", "kit"},
		"п'ять, сім’я":      {"pyat", "simya"},
		"Café Übung":        {"cafe", "ubung"},
		"Јаболко рыба":      {"jabolko", "ryba"},
		" ... ":             {},
	} {
		require.ElementsMatch(t, expected, Words(text), text)
	}
	require.Equal(t, []string{"cat", "1"}, QueryWords("cat_1.JPG"))
}

func TestMatchWord(t *testing.T) {
	matching := [][2]string{
		{"pintrest", "pinterest"}, // Missing letter.
		{"mnokey", "monkey"},      // Swapped letters.
		{"skeletn", "skeleton"},
		{"skelet", "skeleton"},  // Unfinished, also Ukrainian "скелет".
		{"pintre", "pinterest"}, // Unfinished with a typo.
		{"babusia", "babusya"},  // Other transliteration.
		{"khorosho", "horosho"},
		{"cats", "cat"},
		{"d8763e", "d8763ec86f2fde73"},
	}
	for _, words := range matching {
		require.Greater(t, matchWord(words[0], words[1]), 0.6, words)
	}
	different := [][2]string{
		{"cat", "car"},
		{"house", "mouse"},
		{"dad", "dad8763ec86f2fde"}, // Accident in a hash.
		{"dog", "god"},
		{"2023", "2024"},
	}
	for _, words := range different {
		require.Zero(t, matchWord(words[0], words[1]), words)
	}
}

func TestRank(t *testing.T) {
	candidates := []Candidate{
		{ID: 1, Filename: "cat.png"},
		{ID: 2, Filename: "x_1.png", Tags: []string{"cat"}},
		{ID: 3, Filename: "cathedral.png"},
		{ID: 4, Filename: "old_man.png"},
		{ID: 5, Filename: "grandpa.png", Tags: []string{"old_man"}},
		{ID: 6, Filename: "old_car.png"},
		{ID: 7, Filename: "pinterest_d8763ec86f2fde73.png"},
	}
	var similar []uint
	for id := uint(20); id < 520; id++ {
		similar = append(similar, id)
	}
	similar = append(similar, 7, 6, 5, 4, 3, 2, 1)
	rank := func(text string) []uint { return Rank(QueryWords(text), candidates, similar) }

	require.Equal(t, []uint{1, 2, 20}, rank("cat")[:3], "exact name, then tag, then similar images")
	require.Equal(t, []uint{4, 5, 20}, rank("old man")[:3])
	require.Equal(t, uint(4), rank("oldman.png")[0])
	require.Equal(t, uint(7), rank("d8763e")[0], "start of a generated name")
	require.Equal(t, similar, rank("something else entirely"), "no match keeps the similarity order")
	require.Equal(t, similar, Rank(nil, nil, similar))
	require.Len(t, Rank(QueryWords("cat"), candidates, nil), 3, "matches are found without similarity")
}

func TestLookupWords(t *testing.T) {
	require.Equal(t, []string{"dgos", "dgso", "dogs"}, LookupWords([]string{"dgos"}))
	require.Equal(t, []string{"a", "acat", "cat"}, LookupWords([]string{"a", "cat"}))
}

func TestRankIgnoresWordsSharedByEveryName(t *testing.T) {
	candidates := []Candidate{{ID: 1, Filename: "pinterest_a.png"}, {ID: 2, Filename: "pinterest_b.png"}, {ID: 3, Filename: "pinterest_c.png"}}
	require.Equal(t, []uint{2, 3, 1}, Rank(QueryWords("pinterest"), candidates, []uint{2, 3, 1}))
}
