package embeddings

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompareOnlySendsMissingFiles(t *testing.T) {
	cached := map[string]float64{"a": 0.1}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		require.NoError(t, r.ParseMultipartForm(1<<20))
		for _, file := range r.MultipartForm.File["candidates"] {
			cached[file.Filename] = 0.9
		}
		response := CompareResponse{Scores: map[string]float64{}}
		for _, key := range r.MultipartForm.Value["keys"] {
			if score, ok := cached[key]; ok {
				response.Scores[key] = score
			} else {
				response.Missing = append(response.Missing, key)
			}
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	var loaded []string
	candidate := func(hash string) CompareCandidate {
		return CompareCandidate{Hash: hash, Load: func(context.Context) ([]byte, error) {
			loaded = append(loaded, hash)
			return []byte(hash), nil
		}}
	}
	client := &httpEmbeddingClient{baseURL: server.URL, client: server.Client()}
	for range 2 {
		scores, err := client.Compare(context.Background(), []byte("new"), []CompareCandidate{candidate("b"), candidate("a")})
		require.NoError(t, err)
		require.Equal(t, []float64{0.9, 0.1}, scores)
	}
	require.Equal(t, []string{"b"}, loaded)
	require.Equal(t, 3, requests)
}
