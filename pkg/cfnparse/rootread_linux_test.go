//go:build linux

package cfnparse

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TestReadOpenedRootFile_ReadsPastStatSize verifies that a root file is read
// to EOF within the input budget rather than to its Stat size, so a file that
// grows after Stat is neither truncated nor allowed past the budget. A /proc
// file stands in for a growing file: it is a regular file whose Stat size is
// 0 while it has content.
func TestReadOpenedRootFile_ReadsPastStatSize(t *testing.T) {
	read := func(remaining int64) ([]byte, error) {
		f, err := os.Open("/proc/self/status")
		require.NoError(t, err)
		defer f.Close()
		info, err := f.Stat()
		require.NoError(t, err)
		require.True(t, info.Mode().IsRegular())
		require.Zero(t, info.Size())
		return readOpenedRootFile(f, "status", remaining)
	}

	content, err := read(DefaultMaxInputBytes)
	require.NoError(t, err)
	assert.Contains(t, string(content), "Name:", "content past the Stat size is read")

	_, err = read(8)
	require.Error(t, err)
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}
