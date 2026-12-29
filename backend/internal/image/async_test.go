package image

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAsync(t *testing.T) {
	value, err := async(func() (int, error) { return 3, nil })()
	require.NoError(t, err)
	require.Equal(t, 3, value)

	failure := errors.New("failed")
	_, err = async(func() (int, error) { return 0, failure })()
	require.ErrorIs(t, err, failure)

	_, err = async(func() (int, error) { panic("broken file") })()
	require.ErrorContains(t, err, "broken file")
}
