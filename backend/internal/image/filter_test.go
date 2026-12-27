package image

import (
	"context"
	embeddings "server/internal/embedding"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// text writes a filter with every operation in parentheses.
func (f Filter) text() string {
	if f.op == filterTerm {
		return f.key + "=" + f.value
	}
	parts := make([]string, 0, len(f.args))
	for _, arg := range f.args {
		parts = append(parts, arg.text())
	}
	return map[filterOp]string{filterNot: "not", filterAll: "all", filterAny: "any"}[f.op] + "(" + strings.Join(parts, " ") + ")"
}

func TestParseFilters(t *testing.T) {
	for input, expected := range map[string]string{
		"":                               "",
		"!user:alice":                    "not(user=alice)",
		" tag:cat  TAG:dog ":             "tag=cat tag=dog",
		"tag:cat|dog&sad":                "any(tag=cat all(tag=dog tag=sad))",
		"tag:cat,dog":                    "all(tag=cat tag=dog)",
		"tag:cat, !dog | sad":            "any(all(tag=cat not(tag=dog)) tag=sad)",
		"user:a,b":                       "user=a,b",
		"!tag:cat|dog":                   "not(any(tag=cat tag=dog))",
		"tag:(cat|dog)&sad":              "all(any(tag=cat tag=dog) tag=sad)",
		"tag:cat|user:bob":               "any(tag=cat user=bob)",
		"!tag:cat|user:bob":              "any(not(tag=cat) user=bob)",
		"tag:a|b&user:c":                 "all(any(tag=a tag=b) user=c)",
		"(tag:cat | user:bob) !prefix:p": "any(tag=cat user=bob) not(prefix=p)",
		"!(tag:cat user:bob)":            "not(all(tag=cat user=bob))",
		"board:my-cats&!старі":           "all(board=my-cats not(board=старі))",
		`semantic:"old | man"|cat`:       "any(semantic=old | man semantic=cat)",
	} {
		filters, err := ParseFilters(input)
		require.NoError(t, err, input)
		texts := make([]string, 0, len(filters))
		for _, filter := range filters {
			texts = append(texts, filter.text())
		}
		require.Equal(t, expected, strings.Join(texts, " "), input)
	}

	for _, input := range []string{
		"cat", "size:1", "tag:", "tag:a|", "tag:&a", "tag:a||b", `tag:"a`, "(tag:a", "tag:a)", "()", "!", "| tag:a",
		"semantic:1|2|3|4|5|6|7|8|9", strings.Repeat("(", 1000) + "tag:a", strings.Repeat("!", 1000) + "tag:a", "tag:" + strings.Repeat("(", 1000) + "a",
	} {
		_, err := ParseFilters(input)
		require.Error(t, err, input)
	}
}

type fakeEmbeddings struct {
	embeddings.EmbeddingsService
	matching map[string][]uint
}

func (f fakeEmbeddings) SearchScores(_ context.Context, text string) (map[uint]float64, error) {
	scores := map[uint]float64{}
	for id := uint(1); id <= 100; id++ {
		scores[id] = 0.5 + float64(id%10)/100
	}
	for i, id := range f.matching[text] {
		scores[id] = 0.9 - float64(i)/100
	}
	return scores, nil
}

func (f fakeEmbeddings) SearchScoresByVector(ctx context.Context, vector []float32) (map[uint]float64, error) {
	return f.SearchScores(ctx, map[float32]string{1: "dog", 2: "cat"}[vector[0]])
}

func TestRankerFilters(t *testing.T) {
	ranker := NewRanker(nil, fakeEmbeddings{matching: map[string][]uint{"dog": {1, 2, 3}, "cat": {3, 4, 5}}})
	resolve := func(input string) *Query {
		filters, err := ParseFilters(input)
		require.NoError(t, err)
		query, err := ranker.Resolve(context.Background(), &Query{Filters: filters})
		require.NoError(t, err)
		return query
	}
	rank := func(input string) []uint {
		query := resolve(input)
		require.True(t, query.IsRanked(), input)
		ids, err := ranker.Rank(context.Background(), query)
		require.NoError(t, err)
		return ids
	}

	require.Equal(t, []uint{1, 2, 3}, rank("semantic:dog")[:3])
	require.ElementsMatch(t, []uint{1, 2, 3, 4, 5}, rank("semantic:dog|cat")[:5])
	require.Equal(t, uint(3), rank("semantic:dog&cat")[0])
	require.Equal(t, uint(3), rank("semantic:dog semantic:cat")[0])
	for _, input := range []string{"semantic:dog&!cat", "!(!semantic:dog|semantic:cat)"} {
		ids := rank(input)
		require.Equal(t, []uint{1, 2}, ids[:2], input)
		require.Len(t, ids, 97, input)
	}

	similar := func(input string) []uint {
		query := resolve(input)
		query.Similar = []float32{1}
		require.True(t, query.IsRanked())
		ids, err := ranker.Rank(context.Background(), query)
		require.NoError(t, err)
		return ids
	}
	require.Equal(t, []uint{1, 2, 3}, similar("")[:3])
	require.Equal(t, uint(3), similar("semantic:cat")[0], "like the image, and a cat")

	// Conditions that do not describe an image only need the clear matches.
	for _, input := range []string{"!semantic:dog", "semantic:dog|tag:dog", "semantic:!dog"} {
		query := resolve(input)
		require.False(t, query.IsRanked(), input)
		require.ElementsMatch(t, []uint{1, 2, 3}, query.matches[Term{"semantic", "dog"}], input)
	}
}
