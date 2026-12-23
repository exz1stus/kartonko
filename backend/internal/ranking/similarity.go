package ranking

import (
	"cmp"
	"math"
	"slices"
)

const (
	// ClearMatch is the standardized similarity from which an image is taken to
	// show what was described. Matching images stand out as a separate group,
	// so the exact value matters little.
	ClearMatch = 2.5
	// Keeps a handful of nearly equal scores from looking like outliers.
	minSpread = 0.01
)

// Standardize expresses similarities as deviations from the typical image of
// the collection. Raw similarities of different descriptions are not
// comparable. Median-based, so that the matches themselves do not shift it.
func Standardize(similarity map[uint]float64) map[uint]float64 {
	if len(similarity) == 0 {
		return map[uint]float64{}
	}
	values := make([]float64, 0, len(similarity))
	for _, value := range similarity {
		values = append(values, value)
	}
	center := median(values)
	for i, value := range values {
		values[i] = math.Abs(value - center)
	}
	spread := max(1.4826*median(values), minSpread)

	standardized := make(map[uint]float64, len(similarity))
	for id, value := range similarity {
		standardized[id] = (value - center) / spread
	}
	return standardized
}

func median(values []float64) float64 {
	slices.Sort(values)
	return values[len(values)/2]
}

// ByScore returns the IDs ordered from the highest score to the lowest.
func ByScore(scores map[uint]float64) []uint {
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
