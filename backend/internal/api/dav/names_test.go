package dav

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// named returns entries with the IDs 1, 2, 3 and so on.
func named(extension string, names ...string) []entry {
	entries := make([]entry, len(names))
	for i, name := range names {
		entries[i] = entry{name: name, id: uint(i + 1), extension: extension}
	}
	return entries
}

func TestUniqueNames(t *testing.T) {
	require.Equal(t, []string{"cat.jpg", "2.jpg", "мачка.jpg", "a_b_c_d_e___.jpg", "dog-5.jpg", "Dog-6.jpg"},
		uniqueNames(named(".jpg", "cat", "", "мачка", `a/b\c:d*e?"<`, "dog", "Dog")))

	// Different formats have different names already.
	require.Equal(t, []string{"cat.jpg", "cat.png"}, uniqueNames([]entry{{"cat", 1, ".jpg"}, {"cat", 2, ".png"}}))

	// Names that look like one with an ID.
	require.Equal(t, []string{"cat-1.jpg", "cat-2.jpg", "cat-1-3.jpg", "4.jpg", "4-5.jpg"},
		uniqueNames(named(".jpg", "cat", "cat", "cat-1", "", "4")))

	// Folders.
	require.Equal(t, []string{"cat", "2", "3", "a_b-4", "a_b-5"}, uniqueNames(named("", "cat", "..", ".", "a/b", "a_b")))

	long := strings.Repeat("ж", 300)
	for _, name := range uniqueNames(named(".jpg", long, long)) {
		require.LessOrEqual(t, len(name), 255)
		require.Equal(t, strings.ToValidUTF8(name, ""), name)
	}
}
