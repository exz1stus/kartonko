package image

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolutionCondition(t *testing.T) {
	const shorter = "(LEAST(image_metadata.width, image_metadata.height) "
	for value, expected := range map[string]struct {
		condition string
		args      []any
	}{
		"HD":          {shorter + ">= ?)", []any{720}},
		"Full HD":     {shorter + ">= ?)", []any{1080}},
		"1080p":       {shorter + ">= ?)", []any{1080}},
		"1080":        {shorter + ">= ?)", []any{1080}},
		"2K":          {shorter + ">= ?)", []any{1440}},
		"QHD":         {shorter + ">= ?)", []any{1440}},
		"4К":          {shorter + ">= ?)", []any{2160}}, // Cyrillic.
		"<hd":         {shorter + "< ?)", []any{720}},
		"=1080p":      {shorter + "= ?)", []any{1080}},
		"1.5mp":       {"(image_metadata.width * image_metadata.height >= ?)", []any{int64(1_500_000)}},
		"1920×1080":   {"(image_metadata.width = ? AND image_metadata.height = ?)", []any{1920, 1080}},
		"1920 x 1080": {"(image_metadata.width = ? AND image_metadata.height = ?)", []any{1920, 1080}},
		"1920x":       {"(image_metadata.width = ?)", []any{1920}},
		">=x1080":     {"(image_metadata.height >= ?)", []any{1080}},
		"<800x600": {"((image_metadata.width <= ? AND image_metadata.height <= ?) AND NOT (image_metadata.width = ? AND image_metadata.height = ?))",
			[]any{800, 600, 800, 600}},
	} {
		condition, args, err := resolutionCondition(value)
		require.NoError(t, err, value)
		require.Equal(t, expected.condition, condition, value)
		require.Equal(t, expected.args, args, value)
	}

	for _, value := range []string{"x", "big", ">", "12", "1920x1080x3", "1920x1080p", "9999999x1", "hd; drop"} {
		_, err := ParseFilters(`resolution:"` + value + `"`)
		require.Error(t, err, value)
	}
}

func TestNormalizeFormat(t *testing.T) {
	for value, expected := range map[string]string{"JPEG": "jpg", ".png": "png", "image/gif": "gif", "WebP": "webp"} {
		require.Equal(t, expected, normalizeFormat(value))
	}
}
