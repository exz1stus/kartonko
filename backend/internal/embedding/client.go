package embeddings

import (
	"context"
	"io"
)

type EmbeddingsClient interface {
	Embed(ctx context.Context, file io.Reader) (*EmbedResponse, error)
	EmbedBatch(ctx context.Context, files []io.Reader) ([]EmbedResponse, error)
	EmbedText(ctx context.Context, text string) (*EmbedResponse, error)

	// GetVector returns the stored vector of an image, or errors.ErrNotFound.
	GetVector(ctx context.Context, imageID int) (*EmbedResponse, error)
	Upsert(ctx context.Context, imageID int, embedding []float32) error
	Delete(ctx context.Context, imageID int) error

	// Compare returns for each candidate how much of the image it shares, from 0
	// to 1, even if one of them is cropped or edited.
	Compare(ctx context.Context, image []byte, candidates []CompareCandidate) ([]float64, error)

	SearchImage(ctx context.Context, file io.Reader, limit int) ([]SearchResult, error)
	SearchVector(ctx context.Context, embedding []float32, limit int) ([]SearchResult, error)
}
