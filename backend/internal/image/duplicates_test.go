package image_test

import (
	"bytes"
	"context"
	stderrors "errors"
	stdimage "image"
	"image/jpeg"
	"image/png"
	"math/bits"
	"math/rand/v2"
	"testing"

	"server/internal/errors"
	"server/internal/image"

	embeddingMocks "server/internal/embedding/mocks"
	imageMocks "server/internal/image/mocks"

	"github.com/disintegration/imaging"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// picture draws a few large blurred blocks that depend on seed.
func picture(seed uint64) stdimage.Image {
	random := rand.New(rand.NewPCG(seed, 0))
	blocks := stdimage.NewGray(stdimage.Rect(0, 0, 8, 6))
	for i := range blocks.Pix {
		blocks.Pix[i] = uint8(random.IntN(256))
	}
	return imaging.Resize(blocks, 200, 150, imaging.Linear)
}

func encodePNG(t *testing.T, img stdimage.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func TestPerceptualHash(t *testing.T) {
	original, err := image.PerceptualHash(encodePNG(t, picture(3)))
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, imaging.Resize(picture(3), 120, 0, imaging.Lanczos), &jpeg.Options{Quality: 30}))
	copied, err := image.PerceptualHash(buf.Bytes())
	require.NoError(t, err)
	require.LessOrEqual(t, bits.OnesCount64(uint64(original^copied)), 6)

	other, err := image.PerceptualHash(encodePNG(t, picture(10)))
	require.NoError(t, err)
	require.Greater(t, bits.OnesCount64(uint64(original^other)), 12)

	_, err = image.PerceptualHash([]byte("not an image"))
	require.Error(t, err)
}

func withID(id uint, hash *int64, status string) image.ImageMetadata {
	return image.ImageMetadata{Model: gorm.Model{ID: id}, PerceptualHash: hash, EmbeddingStatus: status}
}

func TestDuplicateFinder(t *testing.T) {
	data := encodePNG(t, picture(3))
	hash, err := image.PerceptualHash(data)
	require.NoError(t, err)
	far := ^hash
	same := hash ^ 1
	outage := stderrors.New("embeddings are down")

	// 1 has the same hash, 2 is not embedded yet and 3 is unrelated.
	stored := []image.ImageMetadata{withID(3, &far, "ready"), withID(2, nil, "pending"), withID(1, &same, "ready")}
	setup := func(t *testing.T, ids []uint) (image.DuplicateFinder, *embeddingMocks.MockEmbeddingsService) {
		repo := imageMocks.NewMockImageRepository(t)
		repo.EXPECT().Fingerprints(mock.Anything).Return(stored, nil).Once()
		found := make([]image.ImageMetadata, len(ids))
		for i, id := range ids {
			found[i] = stored[3-id]
		}
		repo.EXPECT().Search(mock.Anything, &image.Query{IDs: ids}).Return(found, nil).Once()
		embeddings := embeddingMocks.NewMockEmbeddingsService(t)
		return image.NewDuplicateFinder(repo, nil, embeddings), embeddings
	}

	t.Run("ranks matches and drops weak ones", func(t *testing.T) {
		finder, embeddings := setup(t, []uint{1, 2, 3})
		embeddings.EXPECT().NearestImages(mock.Anything, data, mock.Anything).Return([]uint{3, 1}, nil)
		embeddings.EXPECT().CompareImages(mock.Anything, data, mock.Anything).Return([]float64{0.6, 0.95, 0.1}, nil)

		found, err := finder.Find(context.Background(), data)
		require.NoError(t, err)
		require.Len(t, found, 2)
		require.Equal(t, uint(2), found[0].Image.ID)
		require.True(t, found[0].Certain())
		require.Equal(t, uint(1), found[1].Image.ID)
		require.False(t, found[1].Certain())
	})

	t.Run("asks about close hashes during an outage", func(t *testing.T) {
		finder, embeddings := setup(t, []uint{1, 2})
		embeddings.EXPECT().NearestImages(mock.Anything, data, mock.Anything).Return(nil, outage)
		embeddings.EXPECT().CompareImages(mock.Anything, data, mock.Anything).Return(nil, outage)

		found, err := finder.Find(context.Background(), data)
		require.NoError(t, err)
		require.Len(t, found, 1)
		require.Equal(t, uint(1), found[0].Image.ID)
		require.False(t, found[0].Certain())
	})
}

func TestDuplicateError(t *testing.T) {
	require.ErrorIs(t, &image.DuplicateError{Duplicates: []image.Duplicate{{Score: 1}}}, errors.ErrDuplicateImage)
	require.ErrorIs(t, &image.DuplicateError{Duplicates: []image.Duplicate{{Score: 0.5}}}, errors.ErrSimilarImage)
}
