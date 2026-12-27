package discover

import (
	"testing"

	"server/internal/image"

	"github.com/stretchr/testify/require"
)

func TestRejectsCaption(t *testing.T) {
	settings := Settings{Include: "cat, Blue Sky", Exclude: "ad,реклама"}
	for caption, reason := range map[string]string{
		"Two Cats":              "",
		"a blue sky":            "",
		"concatenate":           ReasonInclude,
		"":                      ReasonInclude,
		"cat #ad":               ReasonExclude,
		"cat in the shade":      "",
		"cat РЕКЛАМА":           ReasonExclude,
		"concatenate, then cat": "",
	} {
		require.Equal(t, reason, settings.rejectsCaption(caption), caption)
	}
	require.Empty(t, (&Settings{Include: " , "}).rejectsCaption("anything"), "blank words do not count")
}

func TestRejectsFile(t *testing.T) {
	settings := Settings{MinSide: 100, Formats: []string{image.FormatPNG.String()}}
	require.Empty(t, settings.rejectsFile(image.FormatPNG, 100, 200))
	require.Equal(t, ReasonSize, settings.rejectsFile(image.FormatPNG, 99, 200))
	require.Equal(t, ReasonFormat, settings.rejectsFile(image.FormatJPEG, 100, 200))
}
