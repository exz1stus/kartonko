package repository_integration_tests

import (
	"context"
	"fmt"
	"server/internal/board"
	"server/internal/image"
	"server/internal/ranking"
	"server/internal/tag"
	"server/internal/user"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func seedImages(t *testing.T, db *gorm.DB, userID uint, filenames ...string) {
	t.Helper()
	for _, filename := range filenames {
		require.NoError(t, db.Create(&image.ImageMetadata{
			Filename: filename,
			Hash:     fmt.Sprintf("hash of %s", filename),
			Format:   image.FormatPNG.String(),
			UserID:   userID,
		}).Error)
	}
}

func TestSearchUploaders(t *testing.T) {
	ctx, cleanup := setupPostgreContext(t)
	defer cleanup()
	users := []user.User{{Username: "Alice"}, {Username: "al_bert"}, {Username: "bob"}, {Username: "alone"}}
	for i := range users {
		providerID := users[i].Username
		users[i].ProviderID = &providerID
		require.NoError(t, ctx.Db.Create(&users[i]).Error)
	}
	seedImages(t, ctx.Db, users[0].ID, "a.png")
	seedImages(t, ctx.Db, users[1].ID, "b.png", "c.png")
	seedImages(t, ctx.Db, users[2].ID, "d.png")

	repo := user.NewUserRepository(ctx.Db)
	names := func(prefix string) []string {
		uploaders, err := repo.SearchUploaders(context.Background(), prefix, 0, 10)
		require.NoError(t, err)
		found := make([]string, 0, len(uploaders))
		for _, uploader := range uploaders {
			found = append(found, fmt.Sprintf("%s:%d", uploader.Username, uploader.ImageCount))
		}
		return found
	}

	require.Equal(t, []string{"al_bert:2", "Alice:1", "bob:1"}, names(""))
	require.Equal(t, []string{"al_bert:2", "Alice:1"}, names("AL"))
	require.Equal(t, []string{"al_bert:2"}, names("al_"))
}

func TestMatchCandidates(t *testing.T) {
	ctx, cleanup := setupPostgreContext(t)
	defer cleanup()
	owner := user.User{Username: "owner"}
	require.NoError(t, ctx.Db.Create(&owner).Error)
	seedImages(t, ctx.Db, owner.ID, "skeleton.png", "old_man.png", "babusya_1.png", "monkey.png", "horse_1.png", "untitled.png", "deleted_monkey.png")
	require.NoError(t, ctx.Db.Create(&tag.Tag{Name: "kitchen", UserID: owner.ID}).Error)

	repo := image.NewImageRepository(ctx.Db)
	untitled, err := repo.GetByName(context.Background(), "untitled.png")
	require.NoError(t, err)
	require.NoError(t, repo.AttachTags(context.Background(), untitled.ID, []tag.Tag{{Name: "kitchen"}}))
	require.NoError(t, ctx.Db.Where("filename = ?", "deleted_monkey.png").Delete(&image.ImageMetadata{}).Error)

	for text, expected := range map[string]string{
		"skeletn":      "skeleton.png",
		"скелет":       "skeleton.png",
		"skeleton.png": "skeleton.png",
		"oldman":       "old_man.png",
		"old mna man":  "old_man.png",
		"babusia":      "babusya_1.png",
		"бабуся":       "babusya_1.png",
		"mnokey":       "monkey.png",
		"hrose":        "horse_1.png",
		"monk":         "monkey.png",
		"kichen":       "untitled.png",
		"кітчен":       "untitled.png",
	} {
		words := ranking.QueryWords(text)
		candidates, err := repo.MatchCandidates(context.Background(), words)
		require.NoError(t, err, text)
		ranked := ranking.Rank(words, candidates, nil)
		require.NotEmpty(t, ranked, text)
		found, err := repo.Get(context.Background(), ranked[0])
		require.NoError(t, err)
		require.Equal(t, expected, found.Filename, text)
	}
}

func TestSearchFilters(t *testing.T) {
	ctx, cleanup := setupPostgreContext(t)
	defer cleanup()
	users := []user.User{{Username: "alice"}, {Username: "bob"}}
	for i := range users {
		providerID := users[i].Username
		users[i].ProviderID = &providerID
		require.NoError(t, ctx.Db.Create(&users[i]).Error)
	}
	seedImages(t, ctx.Db, users[0].ID, "a_1", "a_2", "axb")
	seedImages(t, ctx.Db, users[1].ID, "b_1", "b_2")
	require.NoError(t, ctx.Db.Create(&[]tag.Tag{{Name: "cat", UserID: 1}, {Name: "dog", UserID: 1}, {Name: "sad", UserID: 1}}).Error)
	repo := image.NewImageRepository(ctx.Db)
	for name, tags := range map[string][]string{"a_1": {"cat"}, "a_2": {"cat", "sad"}, "b_1": {"dog"}} {
		img, err := repo.GetByName(context.Background(), name)
		require.NoError(t, err)
		require.NoError(t, repo.AttachTags(context.Background(), img.ID, tag.TagsByNames(tags)))
	}
	for slug, names := range map[string][]string{"my-cats": {"a_1", "a_2"}, "mixed": {"a_2", "b_1"}, "deleted": {"b_2"}} {
		created := board.Board{Name: slug, Slug: slug, UserID: 1}
		require.NoError(t, ctx.Db.Create(&created).Error)
		for _, name := range names {
			img, err := repo.GetByName(context.Background(), name)
			require.NoError(t, err)
			require.NoError(t, ctx.Db.Create(&board.BoardItem{BoardID: created.ID, ImageID: img.ID}).Error)
		}
	}
	require.NoError(t, ctx.Db.Where("slug = ?", "deleted").Delete(&board.Board{}).Error)
	for name, size := range map[string]map[string]any{
		"a_1": {"width": 1920, "height": 1080, "format": "jpg"},
		"a_2": {"width": 720, "height": 1280},
	} {
		require.NoError(t, ctx.Db.Model(&image.ImageMetadata{}).Where("filename = ?", name).Updates(size).Error)
	}
	search := func(query image.Query, input string) []string {
		filters, err := image.ParseFilters(input)
		require.NoError(t, err, input)
		query.Filters = filters
		images, err := repo.Search(context.Background(), &query)
		require.NoError(t, err, input)
		names := make([]string, 0, len(images))
		for _, img := range images {
			names = append(names, img.Filename)
		}
		return names
	}

	for input, expected := range map[string][]string{
		"!user:alice":                      {"b_1", "b_2"},
		"user:alice|bob":                   {"a_1", "a_2", "axb", "b_1", "b_2"},
		"user:nobody":                      {},
		"!user:nobody":                     {"a_1", "a_2", "axb", "b_1", "b_2"},
		"!prefix:a_":                       {"axb", "b_1", "b_2"},
		"prefix:a_1|b_":                    {"a_1", "b_1", "b_2"},
		"tag:cat|dog":                      {"a_1", "a_2", "b_1"},
		"tag:cat,sad":                      {"a_2"},
		"tag:cat&!sad|dog":                 {"a_1", "b_1"},
		"!tag:cat|dog":                     {"axb", "b_2"},
		"(tag:sad | user:bob) !prefix:b_2": {"a_2", "b_1"},
		"board:my-cats":                    {"a_1", "a_2"},
		"board:my-cats&mixed":              {"a_2"},
		"board:my-cats|mixed !tag:sad":     {"a_1", "b_1"},
		"!board:my-cats|mixed":             {"axb", "b_2"},
		"board:deleted":                    {},
		"format:JPEG":                      {"a_1"},
		"!format:jpg|gif":                  {"a_2", "axb", "b_1", "b_2"},
		"resolution:hd":                    {"a_1", "a_2"},
		"resolution:hd&<fhd":               {"a_2"},
		"resolution:1920x1080|<hd":         {"a_1", "axb", "b_1", "b_2"},
		"resolution:1080x1920":             {},
		"resolution:2mp":                   {"a_1"},
		"!resolution:>=720x1280":           {"a_1", "axb", "b_1", "b_2"},
		"!(tag:cat | user:bob)":            {"axb"},
		`tag:"cat' OR 1=1 --"`:             {},
	} {
		require.ElementsMatch(t, expected, search(image.Query{}, input), input)
	}
	// Filters also work next to the older parameters, which group by image.
	require.Equal(t, []string{"a_1"}, search(image.Query{Tags: []string{"cat"}, Limit: 5}, "!tag:sad"))
}
