package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"time"
)

type httpEmbeddingClient struct {
	baseURL string
	client  *http.Client
}

func (e *httpEmbeddingClient) do(req *http.Request, out any) error {
	res, err := e.client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer res.Body.Close()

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
	return &httpEmbeddingClient{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: timeout,
		},
	}
}
