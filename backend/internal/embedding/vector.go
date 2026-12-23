package embeddings

import (
	"encoding/base64"
	"fmt"
	"math"
)

const maxVectorLength = 4096

// EncodeVector writes a vector as short text that fits into a URL. One byte per
// dimension is precise enough for ranking, where only the direction matters.
func EncodeVector(vector []float32) string {
	largest := 0.0
	for _, value := range vector {
		largest = max(largest, math.Abs(float64(value)))
	}
	encoded := make([]byte, len(vector))
	if largest > 0 {
		for i, value := range vector {
			encoded[i] = byte(int8(math.Round(float64(value) / largest * math.MaxInt8)))
		}
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

// DecodeVector reads the direction of a vector written by EncodeVector.
func DecodeVector(text string) ([]float32, error) {
	if base64.RawURLEncoding.DecodedLen(len(text)) > maxVectorLength {
		return nil, fmt.Errorf("image vector is too long")
	}
	encoded, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return nil, fmt.Errorf("invalid image vector: %w", err)
	}
	vector := make([]float32, len(encoded))
	empty := true
	for i, value := range encoded {
		vector[i] = float32(int8(value))
		empty = empty && value == 0
	}
	if empty {
		return nil, fmt.Errorf("image vector is empty")
	}
	return vector, nil
}
