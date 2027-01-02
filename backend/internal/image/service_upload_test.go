package image_test

import (
	"bytes"
	"context"
	stderrors "errors"
	"mime/multipart"
	"net/textproto"
	"server/internal/api/transaction"
	"server/internal/image"
	"server/internal/processing"
	"server/internal/ranking"
	"server/internal/tag"
	"server/internal/testutil"

	embeddingMocks "server/internal/embedding/mocks"
	imageMocks "server/internal/image/mocks"
	logMocks "server/internal/log/mocks"

	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func fileHeader(t *testing.T, filename, contentType string, data []byte) *multipart.FileHeader {
	t.Helper()

	body := new(bytes.Buffer)
	writer := multipart.NewWriter(body)
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
	header.Set("Content-Type", contentType)

	part, err := writer.CreatePart(header)
	require.NoError(t, err)
	_, err = part.Write(data)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	form, err := multipart.NewReader(body, writer.Boundary()).ReadForm(int64(body.Len()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, form.RemoveAll()) })
	return form.File["file"][0]
}

type testQueue struct{ enqueued *uint }

func (q testQueue) Enqueue(_ *gorm.DB, imageID uint) error {
	*q.enqueued = imageID
	return nil
}

func (testQueue) Requeue(_ *gorm.DB, _ uint) error { return nil }

func (testQueue) Remove(_ *gorm.DB, _ []uint) error { return nil }

func TestUpload_Success(t *testing.T) {
	data := testutil.MakeTestPNG(t, 10, 10)
	hash := image.HashBytes(data)
	format := image.FormatPNG
	name := "success.png"
	tags := []string{"animal", "dog"}
	userID := uint(1)

	imageRepo := imageMocks.NewMockImageRepository(t)
	imageRepo.EXPECT().
		ExistsByHash(mock.Anything, uint(1), image.HashBytes(data)).
		Return(false, nil).Once()
	imageRepo.EXPECT().
		ExistsByName(mock.Anything, uint(1), name).
		Return(false, nil).Once()

	imageRepo.EXPECT().GetByHash(mock.Anything, image.HashBytes(data)).Return(nil, gorm.ErrRecordNotFound).Once()
	imageRepo.EXPECT().Fingerprints(mock.Anything).Return(nil, nil).Once()
	embeddingsService := embeddingMocks.NewMockEmbeddingsService(t)
	embeddingsService.EXPECT().NearestImages(mock.Anything, data, mock.Anything).Return(nil, nil).Once()

	txRepo := imageMocks.NewMockImageRepository(t)
	imageRepo.EXPECT().
		WithTx((*gorm.DB)(nil)).
		Return(txRepo).Once()

	txRepo.EXPECT().ExistsByHash(mock.Anything, uint(1), hash).Return(false, nil).Once()
	txRepo.EXPECT().ExistsByName(mock.Anything, uint(1), name).Return(false, nil).Once()
	txRepo.EXPECT().
		Create(mock.Anything, mock.AnythingOfType("*image.ImageMetadata")).
		RunAndReturn(func(ctx context.Context, actual *image.ImageMetadata) error {
			actual.ID = 42
			return nil
		}).Once()

	txRepo.EXPECT().
		AttachTags(mock.Anything, mock.AnythingOfType("uint"), mock.AnythingOfType("[]tag.Tag")).
		Return(nil).Once()

	logService := logMocks.NewMockLogService(t)
	logService.EXPECT().
		Log((*gorm.DB)(nil), "create", "image", uint(1), mock.AnythingOfType("uint"), mock.Anything).
		Return(nil).Once()

	objectsService := imageMocks.NewMockObjectService(t)
	objectsService.EXPECT().
		UploadImage(mock.Anything, hash, format, data, mock.Anything).
		Return(nil).Once()

	enqueued := uint(0)
	service := image.NewImageService(imageRepo, nil, logService, objectsService, embeddingsService, transaction.TestRunner{}, testQueue{enqueued: &enqueued})
	resImg, err := service.Upload(
		context.Background(),
		userID,
		image.UploadRequest{Name: name, Tags: tags},
		format,
		data,
	)

	require.NoError(t, err)
	require.Equal(t, uint(42), resImg.ID)
	require.Equal(t, name, resImg.Filename)
	require.Equal(t, hash, resImg.Hash)
	require.Equal(t, format.String(), resImg.Format)
	require.Equal(t, uint(10), resImg.Width)
	require.Equal(t, uint(10), resImg.Height)
	require.Equal(t, tags, tag.TagsToStrings(resImg.Tags))
	require.Equal(t, processing.Pending, resImg.EmbeddingStatus)
	require.Equal(t, resImg.ID, enqueued)
	require.NotNil(t, resImg.PerceptualHash)
}

func TestUpload_RejectsDuplicateName(t *testing.T) {
	name := "duplicate.png"

	repo := imageMocks.NewMockImageRepository(t)
	repo.EXPECT().ExistsByHash(mock.Anything, uint(1), mock.Anything).Return(false, nil).Once()
	repo.EXPECT().ExistsByName(mock.Anything, uint(1), name).Return(true, nil).Once()

	service := image.NewImageService(repo, nil, nil, nil, nil, nil, nil)
	img, err := service.Upload(
		context.Background(),
		1,
		image.UploadRequest{Name: name},
		image.FormatPNG,
		testutil.MakeTestPNG(t, 10, 10),
	)

	require.Nil(t, img)
	require.ErrorContains(t, err, "duplicate name")
}

func TestUpload_RejectsDuplicateHash(t *testing.T) {
	data := testutil.MakeTestPNG(t, 10, 10)

	repo := imageMocks.NewMockImageRepository(t)
	repo.EXPECT().ExistsByHash(mock.Anything, uint(1), image.HashBytes(data)).Return(true, nil).Once()

	service := image.NewImageService(repo, nil, nil, nil, nil, nil, nil)
	img, err := service.Upload(
		context.Background(),
		1,
		image.UploadRequest{Name: "duplicate.png"},
		image.FormatPNG,
		data,
	)

	require.Nil(t, img)
	require.ErrorContains(t, err, "duplicate hash")
}

func TestSearch_TextFiltersBeforePagingAndKeepsRankOrder(t *testing.T) {
	query := image.NewQueryBuilder().
		Text("a playful pet").
		Prefix("pinterest_").
		Tags([]string{"pet"}).
		Cursor(1).
		Limit(2).
		Build()

	embeddingsService := embeddingMocks.NewMockEmbeddingsService(t)
	embeddingsService.EXPECT().
		SearchIDs(mock.Anything, "a playful pet").
		Return([]uint{5, 42, 6, 7, 3}, nil).
		Once()

	imageRepo := imageMocks.NewMockImageRepository(t)
	imageRepo.EXPECT().
		MatchCandidates(mock.Anything, []string{"a", "playful", "pet"}).
		Return(nil, nil).
		Once()
	imageRepo.EXPECT().
		FilterIDs(mock.Anything, query, []uint{5, 42, 6, 7, 3}).
		Return([]uint{3, 5, 7, 42}, nil).
		Once()
	imageRepo.EXPECT().
		Search(mock.Anything, &image.Query{IDs: []uint{42, 7}}).
		Return([]image.ImageMetadata{{Model: gorm.Model{ID: 7}}, {Model: gorm.Model{ID: 42}}}, nil).
		Once()

	service := image.NewImageService(imageRepo, nil, nil, nil, embeddingsService, nil, nil)
	results, err := service.Search(context.Background(), query)

	require.NoError(t, err)
	require.Len(t, results, 2)
	require.Equal(t, []uint{42, 7}, []uint{results[0].ID, results[1].ID})
}

func TestRanker(t *testing.T) {
	outage := stderrors.New("embeddings are down")
	setup := func(similar []uint, err error) image.Ranker {
		repo := imageMocks.NewMockImageRepository(t)
		repo.EXPECT().MatchCandidates(mock.Anything, []string{"skeletn"}).
			Return([]ranking.Candidate{{ID: 3, Filename: "skeleton.png"}}, nil).Maybe()
		embeddingsService := embeddingMocks.NewMockEmbeddingsService(t)
		embeddingsService.EXPECT().SearchIDs(mock.Anything, mock.Anything).Return(similar, err).Once()
		return image.NewRanker(repo, embeddingsService)
	}

	ids, err := setup([]uint{1, 2, 3}, nil).Rank(context.Background(), &image.Query{Text: "skeletn"})
	require.NoError(t, err)
	require.Equal(t, []uint{3, 1, 2}, ids)

	ids, err = setup([]uint{1, 2, 3}, nil).Rank(context.Background(), &image.Query{Semantic: "skeletn"})
	require.NoError(t, err)
	require.Equal(t, []uint{1, 2, 3}, ids, "semantic queries ignore names")

	ids, err = setup(nil, outage).Rank(context.Background(), &image.Query{Text: "skeletn"})
	require.NoError(t, err)
	require.Equal(t, []uint{3}, ids, "names stay searchable during an outage")

	_, err = setup(nil, outage).Rank(context.Background(), &image.Query{Semantic: "skeletn"})
	require.ErrorIs(t, err, outage)
}

func TestDeleteByQuery_RejectsText(t *testing.T) {
	service := image.NewImageService(imageMocks.NewMockImageRepository(t), nil, nil, nil, nil, nil, nil)
	for _, query := range []*image.Query{{Prefix: "a", Text: "cat"}, {Prefix: "a", Semantic: "cat"}, {Prefix: "a", Filters: make([]image.Filter, 1)}} {
		require.Len(t, service.DeleteByQuery(context.Background(), 1, query), 1)
	}
}
