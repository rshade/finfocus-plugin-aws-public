package cfnparse

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func readRootFiles(ctx context.Context, rootPath string, maxBytes int64) ([]*pbc.ParseFile, error) {
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "root_path: %v", err)
	}

	var files []*pbc.ParseFile
	remaining := maxBytes

	walkErr := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, wErr error) error {
		if wErr != nil {
			return status.Errorf(codes.InvalidArgument, "%s: %v", name, wErr)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return status.FromContextError(ctxErr).Err()
		}
		if entry.IsDir() {
			if name != "." && isIgnoredWalkDir(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !isCandidateTemplateExt(name) {
			return nil
		}
		content, readErr := readRegularRootFile(root, name, remaining)
		if readErr != nil {
			return readErr
		}
		remaining -= int64(len(content))
		files = append(files, &pbc.ParseFile{
			Path:    name,
			Content: content,
		})
		return nil
	})

	if closeErr := root.Close(); closeErr != nil && walkErr == nil {
		return nil, status.Errorf(codes.InvalidArgument, "root_path: %v", closeErr)
	}
	if walkErr != nil {
		return nil, walkErr
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].GetPath() < files[j].GetPath()
	})
	return files, nil
}

func isIgnoredWalkDir(baseName string) bool {
	return baseName == ".git" || baseName == "node_modules"
}

func isCandidateTemplateExt(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".yaml", ".yml", ".json", ".template":
		return true
	default:
		return false
	}
}

func readRegularRootFile(root *os.Root, name string, remaining int64) ([]byte, error) {
	file, err := openRootFileReadOnly(root, name)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%s: %v", name, err)
	}
	content, readErr := readOpenedRootFile(file, name, remaining)
	if joined := errors.Join(readErr, file.Close()); joined != nil {
		return nil, joined
	}
	return content, nil
}

func readOpenedRootFile(file *os.File, name string, remaining int64) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%s: %v", name, err)
	}
	if !info.Mode().IsRegular() {
		return nil, status.Errorf(codes.InvalidArgument, "%s: expected regular file", name)
	}
	if info.Size() > remaining {
		return nil, status.Errorf(
			codes.ResourceExhausted,
			"consumed input exceeds parse_max_input_bytes %d",
			DefaultMaxInputBytes,
		)
	}
	// Read to EOF rather than to the Stat size, so a file that grows while it
	// is read is not silently truncated; one byte past the budget is enough to
	// detect that it no longer fits.
	content, err := io.ReadAll(io.LimitReader(file, remaining+1))
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%s: %v", name, err)
	}
	if int64(len(content)) > remaining {
		return nil, status.Errorf(
			codes.ResourceExhausted,
			"consumed input exceeds parse_max_input_bytes %d",
			DefaultMaxInputBytes,
		)
	}
	return content, nil
}
