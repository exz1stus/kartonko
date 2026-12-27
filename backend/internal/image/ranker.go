package image

import (
	"context"
	"fmt"
	"log"
	"math"
	embeddings "server/internal/embedding"
	"server/internal/ranking"
	"slices"
	"strings"
)

// maxMatchedWords bounds how many words of a query are looked up in names and
// tags. Longer texts are descriptions.
const maxMatchedWords = 12

// Ranker resolves the parts of a query that depend on image content.
type Ranker interface {
	// Rank returns image IDs, best match first. Filters other than semantic
	// ones are not applied.
	Rank(ctx context.Context, query *Query) ([]uint, error)
	// Resolve looks up which images clearly show what filters such as
	// `!semantic:dog` mention. It has to run before the filters are applied.
	Resolve(ctx context.Context, query *Query) (*Query, error)
}

type ranker struct {
	images     ImageRepository
	embeddings embeddings.EmbeddingsService
}

func NewRanker(images ImageRepository, embeddings embeddings.EmbeddingsService) Ranker {
	return &ranker{images: images, embeddings: embeddings}
}

func (r *ranker) Rank(ctx context.Context, query *Query) ([]uint, error) {
	words := ranking.QueryWords(query.Text)
	var candidates []ranking.Candidate
	if len(words) > 0 && len(words) <= maxMatchedWords {
		var err error
		candidates, err = r.images.MatchCandidates(ctx, words)
		if err != nil {
			return nil, fmt.Errorf("failed to match names and tags: %w", err)
		}
	}

	description := strings.TrimSpace(query.Semantic + " " + query.Text)
	if query.describes() || len(query.Similar) > 0 {
		similar, err := r.rankDescribed(ctx, query, description)
		if err != nil {
			return nil, err
		}
		// What a filter leaves out stays out, even if its name matches.
		allowed := make(map[uint]struct{}, len(similar))
		for _, id := range similar {
			allowed[id] = struct{}{}
		}
		kept := candidates[:0]
		for _, candidate := range candidates {
			if _, ok := allowed[candidate.ID]; ok {
				kept = append(kept, candidate)
			}
		}
		return ranking.Rank(words, kept, similar), nil
	}

	similar, err := r.embeddings.SearchIDs(ctx, description)
	if err != nil {
		// Names and tags are still searchable without the embeddings service.
		if query.Semantic != "" || ctx.Err() != nil {
			return nil, fmt.Errorf("failed to search embeddings: %w", err)
		}
		log.Printf("semantic search failed, using names and tags only: %v", err)
	}
	return ranking.Rank(words, candidates, similar), nil
}

// rankDescribed orders images by the filters that describe them, and by
// description and the similar image if given. For `a|b` the better match counts, for `a&b` the
// worse one. Images that clearly show a negated value are left out.
func (r *ranker) rankDescribed(ctx context.Context, query *Query, description string) ([]uint, error) {
	var parts []map[uint]float64
	if description != "" {
		scores, err := r.similarity(ctx, description)
		if err != nil {
			return nil, err
		}
		parts = append(parts, scores)
	}
	if len(query.Similar) > 0 {
		scores, err := r.embeddings.SearchScoresByVector(ctx, query.Similar)
		if err != nil {
			return nil, fmt.Errorf("failed to search similar images: %w", err)
		}
		parts = append(parts, ranking.Standardize(scores))
	}
	for _, filter := range query.Filters {
		if !filter.describes() {
			continue
		}
		scores, err := r.describedScores(ctx, filter.normalized())
		if err != nil {
			return nil, err
		}
		parts = append(parts, scores)
	}

	total := map[uint]float64{}
	for id := range parts[0] {
		sum := 0.0
		for _, scores := range parts {
			sum += scores[id]
		}
		if !math.IsInf(sum, -1) {
			total[id] = sum
		}
	}
	return ranking.ByScore(total), nil
}

func (r *ranker) describedScores(ctx context.Context, filter Filter) (map[uint]float64, error) {
	switch filter.op {
	case filterTerm:
		return r.similarity(ctx, filter.value)
	case filterNot:
		scores, err := r.similarity(ctx, filter.args[0].value)
		for id, score := range scores {
			scores[id] = math.Inf(1)
			if score >= ranking.ClearMatch {
				scores[id] = math.Inf(-1)
			}
		}
		return scores, err
	}

	combine := func(a, b float64) float64 { return min(a, b) }
	if filter.op == filterAny {
		combine = func(a, b float64) float64 { return max(a, b) }
	}
	var combined map[uint]float64
	for _, arg := range filter.args {
		scores, err := r.describedScores(ctx, arg)
		if err != nil {
			return nil, err
		}
		if combined == nil {
			combined = scores
			continue
		}
		for id, score := range scores {
			combined[id] = combine(combined[id], score)
		}
	}
	return combined, nil
}

func (r *ranker) Resolve(ctx context.Context, query *Query) (*Query, error) {
	matches := map[Term][]uint{}
	for _, filter := range query.Filters {
		if filter.describes() {
			continue
		}
		var terms []Term
		filter.terms(func(key, value string) {
			if key == filterSemantic || key == filterText {
				terms = append(terms, Term{key, value})
			}
		})
		for _, term := range terms {
			if _, ok := matches[term]; ok {
				continue
			}
			ids, err := r.clearMatches(ctx, term)
			if err != nil {
				return nil, err
			}
			matches[term] = ids
		}
	}
	if len(matches) == 0 {
		return query, nil
	}
	resolved := *query
	resolved.matches = matches
	return &resolved, nil
}

// clearMatches returns the images that clearly show what a term describes. Text
// also matches names and tags.
func (r *ranker) clearMatches(ctx context.Context, term Term) ([]uint, error) {
	ids := []uint{}
	if term.Key == filterText {
		if words := ranking.QueryWords(term.Value); len(words) > 0 && len(words) <= maxMatchedWords {
			candidates, err := r.images.MatchCandidates(ctx, words)
			if err != nil {
				return nil, fmt.Errorf("failed to match names and tags: %w", err)
			}
			ids = ranking.ClearNames(words, candidates)
		}
	}
	scores, err := r.similarity(ctx, term.Value)
	if err != nil {
		if term.Key == filterText && ctx.Err() == nil {
			log.Printf("match by names and tags only: %v", err)
			return ids, nil
		}
		return nil, err
	}
	for id, score := range scores {
		if score >= ranking.ClearMatch && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (r *ranker) similarity(ctx context.Context, description string) (map[uint]float64, error) {
	scores, err := r.embeddings.SearchScores(ctx, description)
	if err != nil {
		return nil, fmt.Errorf("failed to search embeddings: %w", err)
	}
	return ranking.Standardize(scores), nil
}
