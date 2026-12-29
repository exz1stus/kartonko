package embeddings

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
)

// maxTextCandidates bounds how many images one text query can rank.
const maxTextCandidates = 10000

type ObjectService interface {
	GetRawImageData(ctx context.Context, id uint) (io.ReadCloser, error)
}

type EmbeddingsService interface {
	Search(ctx context.Context, query string, limit uint) ([]SearchResult, error)
	// SearchIDs returns the IDs of images similar to text, best match first.
	SearchIDs(ctx context.Context, text string) ([]uint, error)
	// SearchScores returns the similarity of images to text by image ID.
	SearchScores(ctx context.Context, text string) (map[uint]float64, error)
	// SearchScoresByVector is SearchScores for the vector of an image.
	SearchScoresByVector(ctx context.Context, vector []float32) (map[uint]float64, error)
	// EmbedImage returns the vector of an image file.
	EmbedImage(ctx context.Context, data []byte) ([]float32, error)
	// StoredVector returns the vector of an uploaded image. It fails with
	// errors.ErrNotFound while the image is still being processed.
	StoredVector(ctx context.Context, id uint) ([]float32, error)
	// NearestImages returns the IDs of the uploaded images most similar to a file.
	NearestImages(ctx context.Context, data []byte, limit int) ([]uint, error)
	// CompareImages returns for each candidate how much of the image it shares.
	CompareImages(ctx context.Context, image []byte, candidates []CompareCandidate) ([]float64, error)
	SearchByImage(ctx context.Context, id uint, limit uint) ([]SearchResult, error)
	SearchByBytes(ctx context.Context, data []byte, limit uint) ([]SearchResult, error)
	Upsert(ctx context.Context, id uint, data []byte) error
	UpsertBatch(ctx context.Context, id uint, data [][]byte) []error
	Delete(ctx context.Context, id uint) error
}

type embeddingsService struct {
	objects ObjectService
	client  EmbeddingsClient
}

func NewEmbeddingsService(objects ObjectService, client EmbeddingsClient) EmbeddingsService {
	return &embeddingsService{
		objects,
		client,
	}
}

func (e *embeddingsService) Delete(ctx context.Context, id uint) error {
	return e.client.Delete(ctx, int(id))
}

func (e *embeddingsService) Search(ctx context.Context, query string, limit uint) ([]SearchResult, error) {
	res, err := e.client.EmbedText(ctx, query)
	if err != nil {
		return nil, err
	}

	return e.client.SearchVector(ctx, res.Embedding, int(limit))
}

func (e *embeddingsService) SearchIDs(ctx context.Context, text string) ([]uint, error) {
	results, err := e.Search(ctx, text, maxTextCandidates)
	if err != nil {
		return nil, err
	}
	return resultIDs(results), nil
}

func (e *embeddingsService) NearestImages(ctx context.Context, data []byte, limit int) ([]uint, error) {
	// The found images are compared next. Asking about the image itself lets the
	// service prepare that while the model runs. It is only a head start.
	var ready sync.WaitGroup
	ready.Go(func() {
		_, _ = e.client.Compare(ctx, data, []CompareCandidate{{
			Hash: fmt.Sprintf("%x", sha256.Sum256(data)),
			Load: func(context.Context) ([]byte, error) { return nil, errors.New("only prepared") },
		}})
	})
	defer ready.Wait()

	vector, err := e.EmbedImage(ctx, data)
	if err != nil {
		return nil, err
	}
	results, err := e.client.SearchVector(ctx, vector, limit)
	if err != nil {
		return nil, err
	}
	return resultIDs(results), nil
}

func (e *embeddingsService) CompareImages(ctx context.Context, image []byte, candidates []CompareCandidate) ([]float64, error) {
	return e.client.Compare(ctx, image, candidates)
}

func resultIDs(results []SearchResult) []uint {
	ids := make([]uint, 0, len(results))
	for _, result := range results {
		id, err := parseSearchResultID(result)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

func (e *embeddingsService) SearchScores(ctx context.Context, text string) (map[uint]float64, error) {
	res, err := e.client.EmbedText(ctx, text)
	if err != nil {
		return nil, err
	}
	return e.SearchScoresByVector(ctx, res.Embedding)
}

func (e *embeddingsService) EmbedImage(ctx context.Context, data []byte) ([]float32, error) {
	res, err := e.client.Embed(ctx, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return res.Embedding, nil
}

func (e *embeddingsService) StoredVector(ctx context.Context, id uint) ([]float32, error) {
	res, err := e.client.GetVector(ctx, int(id))
	if err != nil {
		return nil, err
	}
	return res.Embedding, nil
}

func (e *embeddingsService) SearchScoresByVector(ctx context.Context, vector []float32) (map[uint]float64, error) {
	results, err := e.client.SearchVector(ctx, vector, maxTextCandidates)
	if err != nil {
		return nil, err
	}

	scores := make(map[uint]float64, len(results))
	for _, result := range results {
		if id, err := parseSearchResultID(result); err == nil {
			scores[id] = float64(result.Score)
		}
	}
	return scores, nil
}

func (e *embeddingsService) SearchByBytes(ctx context.Context, data []byte, limit uint) ([]SearchResult, error) {
	return e.client.SearchImage(ctx, bytes.NewReader(data), int(limit))
}

func (e *embeddingsService) SearchByImage(ctx context.Context, id uint, limit uint) ([]SearchResult, error) {
	data, err := e.objects.GetRawImageData(ctx, id)
	if err != nil {
		return nil, err
	}

	return e.client.SearchImage(ctx, data, int(limit))
}

func (e *embeddingsService) Upsert(ctx context.Context, id uint, data []byte) error {
	res, err := e.client.Embed(ctx, bytes.NewReader(data))
	if err != nil {
		return err
	}

	return e.client.Upsert(ctx, int(id), res.Embedding)
}

func (e *embeddingsService) UpsertBatch(ctx context.Context, id uint, data [][]byte) []error {
	panic("unimplemented")
}

func parseSearchResultID(result SearchResult) (uint, error) {
	if id, ok := result.Payload["image_id"]; ok {
		return parseImageID(id)
	}
	return parseImageID(result.ID)
}

func parseImageID(value any) (uint, error) {
	switch id := value.(type) {
	case float64:
		if id < 0 || id != float64(uint(id)) {
			return 0, fmt.Errorf("invalid image ID %v", value)
		}
		return uint(id), nil
	case float32:
		if id < 0 || id != float32(uint(id)) {
			return 0, fmt.Errorf("invalid image ID %v", value)
		}
		return uint(id), nil
	case int:
		if id < 0 {
			return 0, fmt.Errorf("invalid image ID %d", id)
		}
		return uint(id), nil
	case uint:
		return id, nil
	case string:
		parsed, err := strconv.ParseUint(id, 10, 0)
		if err != nil {
			return 0, fmt.Errorf("invalid image ID %q: %w", id, err)
		}
		return uint(parsed), nil
	default:
		return 0, fmt.Errorf("invalid image ID type %T", value)
	}
}
