//go:build unix

package cfnparse_test

import (
	"path/filepath"
	"syscall"
	"testing"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// TestPathMode_RejectsFIFO verifies that a named pipe under the root path is
// rejected as InvalidArgument without blocking on a read.
func TestPathMode_RejectsFIFO(t *testing.T) {
	fifoRoot := t.TempDir()
	require.NoError(t, syscall.Mkfifo(filepath.Join(fifoRoot, "pipe.yaml"), 0o600))
	_, err := cfnparse.Parse(t.Context(), &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input:  &pbc.ParseRequest_RootPath{RootPath: fifoRoot},
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}
