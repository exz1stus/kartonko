package image

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"log"
	"slices"

	embeddingspkg "server/internal/embedding"
	"server/internal/errors"
)

// Scores say how much of an image is found unchanged in another one, from 0 to
// 1. The limits come from comparing modified copies and lookalikes, see README.
const (
	// DuplicateScore and above is the same image. It cannot be uploaded. Almost
	// any visible difference scores less, so that the user decides about it.
	DuplicateScore = 0.999
	// SimilarScore and above may be the same image, so the user has to decide.
	SimilarScore = 0.4
)

const (
	maxHashCandidates    = 5
	maxVectorCandidates  = 10
	maxPendingCandidates = 5
	// foreignVectors is how many times more vectors are looked up, because those
	// of other users are among them.
	foreignVectors = 10

	// Two unrelated images differ in about 32 bits.
	candidateHashDistance = 12
	// Close enough to ask the user when images cannot be compared.
	similarHashDistance = 6
)

// Duplicate is an uploaded image that looks like a new one.
type Duplicate struct {
	Image *ImageMetadata
	Score float64
}

// Certain tells whether the image is the same beyond doubt.
func (d Duplicate) Certain() bool { return d.Score >= DuplicateScore }

// DuplicateError rejects an image because of the ones it looks like. It is
// errors.ErrDuplicateImage, or errors.ErrSimilarImage if the user can overrule it.
type DuplicateError struct {
	Duplicates []Duplicate // Best match first.
}

func (e *DuplicateError) Error() string { return e.Unwrap().Error() }

func (e *DuplicateError) Unwrap() error {
	if e.Duplicates[0].Certain() {
		return errors.ErrDuplicateImage
	}
	return errors.ErrSimilarImage
}

// DuplicateFinder looks for images that a new one was made from, among those that
// the viewer can find. Private ones of others stay secret.
type DuplicateFinder interface {
	// Find returns the images that data may be a copy of, best match first.
	Find(ctx context.Context, data []byte) ([]Duplicate, error)
}

type duplicateFinder struct {
	images     ImageRepository
	objects    ObjectService
	embeddings embeddingspkg.EmbeddingsService
}

func NewDuplicateFinder(images ImageRepository, objects ObjectService, embeddings embeddingspkg.EmbeddingsService) DuplicateFinder {
	return &duplicateFinder{images: images, objects: objects, embeddings: embeddings}
}

func (f *duplicateFinder) Find(ctx context.Context, data []byte) ([]Duplicate, error) {
	nearest := async(func() ([]uint, error) {
		return f.embeddings.NearestImages(ctx, data, maxVectorCandidates*foreignVectors)
	})
	hash, err := PerceptualHash(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrUnsupportedFormat, err)
	}
	near, pending, listed, err := f.hashCandidates(ctx, hash)
	if err != nil {
		return nil, fmt.Errorf("look up similar hashes: %w", err)
	}

	ids := slices.Concat(near, pending)
	vectorIDs, err := nearest()
	if err != nil {
		// Uploads must not depend on the embedding service being up.
		log.Printf("duplicate check without embeddings: %v", err)
	}
	vectorIDs = slices.DeleteFunc(vectorIDs, func(id uint) bool { return !listed[id] })
	ids = append(ids, vectorIDs[:min(len(vectorIDs), maxVectorCandidates)]...)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) == 0 {
		return nil, nil
	}

	candidates, err := f.images.Search(ctx, &Query{IDs: ids})
	if err != nil {
		return nil, fmt.Errorf("load similar images: %w", err)
	}
	scores, err := f.score(ctx, data, candidates)
	if err != nil {
		log.Printf("duplicate check by perceptual hash only: %v", err)
		scores = scoreByHash(hash, candidates)
	}

	var duplicates []Duplicate
	for i := range candidates {
		if scores[i] >= SimilarScore {
			duplicates = append(duplicates, Duplicate{Image: &candidates[i], Score: scores[i]})
		}
	}
	slices.SortStableFunc(duplicates, func(a, b Duplicate) int { return cmp.Compare(b.Score, a.Score) })
	return duplicates, nil
}

// hashCandidates returns the images with the closest perceptual hashes, and the
// newest images that cannot be found by their embedding yet. listed has all images.
func (f *duplicateFinder) hashCandidates(ctx context.Context, hash int64) (near, pending []uint, listed map[uint]bool, err error) {
	fingerprints, err := f.images.Fingerprints(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	listed = make(map[uint]bool, len(fingerprints))
	type match struct {
		id       uint
		distance int
	}
	var matches []match
	for _, image := range fingerprints {
		listed[image.ID] = true
		if image.PerceptualHash != nil {
			if distance := hashDistance(hash, *image.PerceptualHash); distance <= candidateHashDistance {
				matches = append(matches, match{image.ID, distance})
			}
		}
		if image.EmbeddingStatus != "ready" && len(pending) < maxPendingCandidates {
			pending = append(pending, image.ID)
		}
	}
	slices.SortStableFunc(matches, func(a, b match) int { return cmp.Compare(a.distance, b.distance) })
	for _, match := range matches[:min(len(matches), maxHashCandidates)] {
		near = append(near, match.id)
	}
	return near, pending, listed, nil
}

func (f *duplicateFinder) score(ctx context.Context, data []byte, images []ImageMetadata) ([]float64, error) {
	candidates := make([]embeddingspkg.CompareCandidate, len(images))
	for i, image := range images {
		candidates[i] = embeddingspkg.CompareCandidate{
			Hash: image.Hash,
			Load: func(ctx context.Context) ([]byte, error) {
				reader, _, err := f.objects.GetRawImageByHash(ctx, image.Hash)
				if err != nil {
					return nil, fmt.Errorf("read image %d: %w", image.ID, err)
				}
				defer reader.Close()
				return io.ReadAll(reader)
			},
		}
	}
	return f.embeddings.CompareImages(ctx, data, candidates)
}

// scoreByHash is a rough replacement for score. It never rejects an image,
// because different images can have close hashes.
func scoreByHash(hash int64, candidates []ImageMetadata) []float64 {
	scores := make([]float64, len(candidates))
	for i, candidate := range candidates {
		if candidate.PerceptualHash != nil && hashDistance(hash, *candidate.PerceptualHash) <= similarHashDistance {
			scores[i] = SimilarScore
		}
	}
	return scores
}

// BackfillPerceptualHashes hashes the images that were uploaded before their
// perceptual hash was stored.
func BackfillPerceptualHashes(ctx context.Context, images ImageRepository, objects ObjectService) error {
	fingerprints, err := images.Fingerprints(ctx)
	if err != nil {
		return err
	}
	hashed := 0
	for _, image := range fingerprints {
		if image.PerceptualHash != nil {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := backfillPerceptualHash(ctx, images, objects, image.ID); err != nil {
			log.Printf("perceptual hash of image %d: %v", image.ID, err)
			continue
		}
		hashed++
	}
	if hashed > 0 {
		log.Printf("added perceptual hashes to %d images", hashed)
	}
	return nil
}

func backfillPerceptualHash(ctx context.Context, images ImageRepository, objects ObjectService, id uint) error {
	reader, err := objects.GetRawImageData(ctx, id)
	if err != nil {
		return err
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	hash, err := PerceptualHash(data)
	if err != nil {
		return err
	}
	return images.SetPerceptualHash(ctx, id, hash)
}
