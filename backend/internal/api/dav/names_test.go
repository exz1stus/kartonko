package dav

import (
	"strings"
	"testing"

	"server/internal/image"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// named returns images with the IDs 1, 2, 3 and so on.
func named(names ...string) []*image.ImageMetadata {
	images := make([]*image.ImageMetadata, len(names))
	for i, name := range names {
		images[i] = &image.ImageMetadata{Model: gorm.Model{ID: uint(i + 1)}, Filename: name, Format: "jpg"}
	}
	return images
}

func TestFileNames(t *testing.T) {
	require.Equal(t, []string{"cat.jpg", "2.jpg", "мачка.jpg", "a_b_c_d_e___.jpg", "dog-5.jpg", "Dog-6.jpg"},
		fileNames(named("cat", "", "мачка", `a/b\c:d*e?"<`, "dog", "Dog")))

	// Different formats have different names already.
	images := named("cat", "cat")
	images[1].Format = "png"
	require.Equal(t, []string{"cat.jpg", "cat.png"}, fileNames(images))

	// Names that look like one with an ID.
	require.Equal(t, []string{"cat-1.jpg", "cat-2.jpg", "cat-1-3.jpg", "4.jpg", "4-5.jpg"},
		fileNames(named("cat", "cat", "cat-1", "", "4")))

	long := strings.Repeat("ж", 300)
	for _, name := range fileNames(named(long, long)) {
		require.LessOrEqual(t, len(name), 255)
		require.Equal(t, strings.ToValidUTF8(name, ""), name)
	}
}
