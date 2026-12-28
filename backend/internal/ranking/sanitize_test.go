package ranking

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSanitizeName(t *testing.T) {
	for name, want := range map[string]string{
		"My Cat":         "my_cat",
		"IMG-2024 (1)":   "img2024_1",
		"  _a__b _c":     "a_b_c",
		"Чорний Кіт":     "chorniy_kit",
		"и\u0306":        "y", // How macOS writes й.
		"日本":             "",
		"trailing name ": "trailing_name_",
	} {
		require.Equal(t, want, SanitizeName(name), name)
	}
}
