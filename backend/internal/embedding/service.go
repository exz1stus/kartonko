package embeddings

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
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

	ids := make([]uint, 0, len(results))
	for _, result := range results {
		id, err := parseSearchResultID(result)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids, nil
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
