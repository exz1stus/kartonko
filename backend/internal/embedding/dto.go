package embeddings

import "context"

type UpsertRequest struct {
	ImageID   string    `json:"image_id"`
	Embedding []float32 `json:"embedding"`
}

type SearchRequest struct {
	Embedding      []float32 `json:"embedding"`
	Limit          int       `json:"limit"`
	ScoreThreshold float32   `json:"score_threshold"`
}

type SearchResult struct {
	// Qdrant accepts both integer and UUID point IDs. Use any so the HTTP
	// client can decode the integer IDs used by this application.
	ID      any                    `json:"id"`
	Score   float32                `json:"score"`
	Payload map[string]interface{} `json:"payload"`
}

type EmbedResponse struct {
	Embedding []float32 `json:"embedding"`
	Dimension int       `json:"dimension"`
}
type SearchResponse struct {
	Results []SearchResult `json:"results"`
}

// CompareCandidate is an uploaded image to compare a new one with.
type CompareCandidate struct {
	Hash string // SHA-256 of the file.
	// Load reads the file. It is only called if the embedding service has not
	// seen the image lately.
	Load func(ctx context.Context) ([]byte, error)
}

type CompareResponse struct {
	Scores  map[string]float64 `json:"scores"`  // By hash.
	Missing []string           `json:"missing"` // Hashes whose file is needed.
}
