package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	"log"
	"maps"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"server/internal/errors"
	"slices"
	"sync/atomic"
	"time"
)

const (
	// The service is on the same network, so it answers at once or not at all.
	connectTimeout = 2 * time.Second
	// offlinePause is how long requests fail at once after one that could not connect.
	offlinePause = 10 * time.Second
)

type httpEmbeddingClient struct {
	baseURL string
	client  *http.Client

	offline      atomic.Bool
	offlineUntil atomic.Int64 // Unix time in nanoseconds.
}

// unreachable tells whether a request never got to the service. One that takes
// too long or breaks off did, and may be the fault of the image.
func unreachable(err error) bool {
	var failure *net.OpError
	return stderrors.As(err, &failure) && failure.Op == "dial"
}

func (e *httpEmbeddingClient) do(req *http.Request, out any) error {
	if time.Now().UnixNano() < e.offlineUntil.Load() {
		return errors.ErrEmbeddingsOffline
	}
	res, err := e.client.Do(req)
	if err != nil {
		if unreachable(err) && req.Context().Err() == nil {
			e.offlineUntil.Store(time.Now().Add(offlinePause).UnixNano())
			if !e.offline.Swap(true) {
				log.Printf("embeddings are offline: %v", err)
			}
			return errors.ErrEmbeddingsOffline
		}
		return fmt.Errorf("request failed: %w", err)
	}
	defer res.Body.Close()
	if e.offline.Swap(false) {
		log.Print("embeddings are online again")
	}

	if res.StatusCode == http.StatusNotFound {
		return fmt.Errorf("embedding %w", errors.ErrNotFound)
	}
	if res.StatusCode >= http.StatusBadRequest {
		body, _ := io.ReadAll(res.Body)
		return fmt.Errorf(
			"embedding service returned %d: %s",
			res.StatusCode,
			string(body),
		)
	}

	if out == nil {
		return nil
	}

	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("failed decoding response: %w", err)
	}

	return nil
}

func (h *httpEmbeddingClient) Delete(ctx context.Context, imageID int) error {
	req, err := http.NewRequestWithContext(
		ctx,
		"DELETE",
		fmt.Sprintf("%s/vectors/%d", h.baseURL, imageID),
		nil,
	)
	if err != nil {
		return err
	}

	return h.do(req, nil)
}

func (h *httpEmbeddingClient) Embed(ctx context.Context, file io.Reader) (*EmbedResponse, error) {
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)

	part, err := w.CreateFormFile("file", "file")
	if err != nil {
		return nil, err
	}

	if _, err := io.Copy(part, file); err != nil {
		return nil, err
	}

	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("failed to close multipart writer: %v", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", h.baseURL+"/embeddings", body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	out := &EmbedResponse{}
	err = h.do(req, out)

	return out, err
}

func (h *httpEmbeddingClient) EmbedBatch(ctx context.Context, files []io.Reader) ([]EmbedResponse, error) {
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)

	for _, file := range files {
		part, err := w.CreateFormFile("files", "file")
		if err != nil {
			return nil, err
		}

		if _, err := io.Copy(part, file); err != nil {
			return nil, err
		}
	}

	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("failed to close multipart writer: %v", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", h.baseURL+"/embeddings/batch", body)
	if err != nil {
		return nil, err
	}

	var out []EmbedResponse
	err = h.do(req, &out)

	return out, err
}

func (h *httpEmbeddingClient) Compare(ctx context.Context, image []byte, candidates []CompareCandidate) ([]float64, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	hashes := make([]string, len(candidates))
	for i, candidate := range candidates {
		hashes[i] = candidate.Hash
	}
	compared, err := h.compare(ctx, image, hashes, nil)
	if err != nil {
		return nil, err
	}

	if len(compared.Missing) > 0 {
		files := make(map[string][]byte, len(compared.Missing))
		for _, candidate := range candidates {
			if !slices.Contains(compared.Missing, candidate.Hash) {
				continue
			}
			if files[candidate.Hash], err = candidate.Load(ctx); err != nil {
				return nil, err
			}
		}
		rest, err := h.compare(ctx, image, compared.Missing, files)
		if err != nil {
			return nil, err
		}
		maps.Copy(compared.Scores, rest.Scores)
	}

	scores := make([]float64, len(candidates))
	for i, hash := range hashes {
		score, ok := compared.Scores[hash]
		if !ok {
			return nil, fmt.Errorf("embedding service returned no score for %s", hash)
		}
		scores[i] = score
	}
	return scores, nil
}

func (h *httpEmbeddingClient) compare(ctx context.Context, image []byte, hashes []string, files map[string][]byte) (*CompareResponse, error) {
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	write := func(field, name string, data []byte) error {
		part, err := w.CreateFormFile(field, name)
		if err != nil {
			return err
		}
		_, err = part.Write(data)
		return err
	}
	if err := write("file", "file", image); err != nil {
		return nil, err
	}
	for _, hash := range hashes {
		if err := w.WriteField("keys", hash); err != nil {
			return nil, err
		}
	}
	for hash, data := range files {
		if err := write("candidates", hash, data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("failed to close multipart writer: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.baseURL+"/images/compare", body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	out := &CompareResponse{Scores: map[string]float64{}}
	if err := h.do(req, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (h *httpEmbeddingClient) SearchImage(ctx context.Context, file io.Reader, limit int) ([]SearchResult, error) {
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)

	part, err := w.CreateFormFile("file", "file")
	if err != nil {
		return nil, err
	}

	if _, err := io.Copy(part, file); err != nil {
		return nil, err
	}

	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("failed to close multipart writer: %v", err)
	}

	searchURL := fmt.Sprintf("%s/search/image?limit=%d&score_threshold=0.7", h.baseURL, limit)
	req, err := http.NewRequestWithContext(
		ctx,
		"POST",
		searchURL,
		body,
	)
	if err != nil {
		return nil, err
	}

	out := &SearchResponse{}
	if err := h.do(req, out); err != nil {
		return nil, err
	}

	return out.Results, nil
}

func (h *httpEmbeddingClient) SearchVector(ctx context.Context, embedding []float32, limit int) ([]SearchResult, error) {
	body, err := json.Marshal(embedding)
	if err != nil {
		return nil, err
	}

	// SearchVector ranks images for semantic text search. Text-to-image scores
	// are low even for decent matches, so a cutoff would drop images that other
	// filters asked for. SearchImage looks for
	// near-duplicates and keeps its strict 0.7 threshold.
	scoreThreshold := -1.0

	searchURL := fmt.Sprintf("%s/search/vector?limit=%d&score_threshold=%g", h.baseURL, limit, scoreThreshold)
	req, err := http.NewRequestWithContext(
		ctx,
		"POST",
		searchURL,
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	out := &SearchResponse{}
	if err := h.do(req, out); err != nil {
		return nil, err
	}

	return out.Results, nil
}

func (h *httpEmbeddingClient) GetVector(ctx context.Context, imageID int) (*EmbedResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/vectors/%d", h.baseURL, imageID), nil)
	if err != nil {
		return nil, err
	}

	out := &EmbedResponse{}
	if err := h.do(req, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (h *httpEmbeddingClient) Upsert(ctx context.Context, imageID int, embedding []float32) error {
	body, err := json.Marshal(embedding)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPut,
		fmt.Sprintf("%s/vectors/%d", h.baseURL, imageID),
		bytes.NewReader(body),
	)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")

	return h.do(req, nil)
}

func (h *httpEmbeddingClient) EmbedText(ctx context.Context, text string) (*EmbedResponse, error) {
	encodedText := url.QueryEscape(text)
	req, err := http.NewRequestWithContext(ctx, "POST", h.baseURL+"/embeddings/text?text="+encodedText, nil)
	if err != nil {
		return nil, err
	}

	out := &EmbedResponse{}
	err = h.do(req, out)

	return out, err
}

func NewHTTPEmbeddingClient() EmbeddingsClient {
	return NewHTTPEmbeddingClientWithTimeout(30 * time.Second)
}

func NewHTTPEmbeddingClientWithTimeout(timeout time.Duration) EmbeddingsClient {
	baseURL := os.Getenv("EMBEDDINGS_URL")
	if baseURL == "" {
		baseURL = fmt.Sprintf("http://embeddings:%s/api/v1", os.Getenv("EMBEDDINGS_PORT"))
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: connectTimeout}).DialContext
	return &httpEmbeddingClient{
		baseURL: baseURL,
		client: &http.Client{
			Transport: transport,
			Timeout:   timeout,
		},
	}
}
