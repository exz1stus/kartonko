package image

import (
	"context"
	"fmt"
	"slices"
)

// Search returns the images that match a query, best match first if it ranks
// images, and newest first otherwise.
func Search(ctx context.Context, images ImageRepository, ranker Ranker, query *Query) ([]ImageMetadata, error) {
	query, err := ranker.Resolve(ctx, query)
	if err != nil {
		return nil, err
	}
	if !query.IsRanked() {
		return images.Search(ctx, query)
	}

	limit := query.Limit
	if limit <= 0 {
		limit = 20
	}
	ranked, err := ranker.Rank(ctx, query)
	if err != nil {
		return nil, err
	}
	if len(ranked) == 0 {
		return []ImageMetadata{}, nil
	}

	// Filter every candidate before paging, so a page is only short when the
	// results really end.
	matching, err := images.FilterIDs(ctx, query, ranked)
	if err != nil {
		return nil, fmt.Errorf("failed to filter search results: %w", err)
	}
	page := PageRanked(ranked, matching, query.Cursor, limit)
	if len(page) == 0 {
		return []ImageMetadata{}, nil
	}

	found, err := images.Search(ctx, &Query{IDs: page})
	if err != nil {
		return nil, err
	}
	rank := make(map[uint]int, len(page))
	for i, id := range page {
		rank[id] = i
	}
	slices.SortFunc(found, func(a, b ImageMetadata) int { return rank[a.ID] - rank[b.ID] })
	return found, nil
}
