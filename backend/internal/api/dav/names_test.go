package dav

import (
	"strings"
	"testing"

	"server/internal/image"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestFileNames(t *testing.T) {
	for name, want := range map[string]string{
		"":             "7.jpg",
		"cat":          "cat-7.jpg",
		"cat-12":       "cat-12-7.jpg",
		`a/b\c:d*e?"<`: "a_b_c_d_e___-7.jpg",
		"..":           "..-7.jpg",
		"мачка":        "мачка-7.jpg",
	} {
		img := &image.ImageMetadata{Model: gorm.Model{ID: 7}, Filename: name, Format: "jpg"}
		require.Equal(t, want, fileName(img))
		id, ok := imageID(want)
		require.True(t, ok)
		require.EqualValues(t, 7, id)
	}

	long := fileName(&image.ImageMetadata{Model: gorm.Model{ID: 7}, Filename: strings.Repeat("ж", 300), Format: "png"})
	require.LessOrEqual(t, len(long), 255)
	require.Equal(t, strings.ToValidUTF8(long, ""), long)

	for _, name := range []string{"", "cat", "cat.jpg", "desktop.ini", ".jpg", "-.jpg", "cat-0.jpg", "cat--1x.jpg"} {
		_, ok := imageID(name)
		require.False(t, ok, name)
	}
}
