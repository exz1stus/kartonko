package embeddings

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVectorKeepsDirection(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	vector := make([]float32, 768)
	for i := range vector {
		vector[i] = float32(random.NormFloat64()) / 28
	}
	text := EncodeVector(vector)
	require.Len(t, text, 1024)
	decoded, err := DecodeVector(text)
	require.NoError(t, err)

	var dot, a, b float64
	for i := range vector {
		x, y := float64(vector[i]), float64(decoded[i])
		dot, a, b = dot+x*y, a+x*x, b+y*y
	}
	require.Greater(t, dot/math.Sqrt(a*b), 0.999)

	for _, invalid := range []string{"", "AAAA", "not base64!", strings.Repeat("B", 100000)} {
		_, err := DecodeVector(invalid)
		require.Error(t, err)
	}
}
