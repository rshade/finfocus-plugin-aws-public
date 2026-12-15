package router

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseChecksums verifies parsing of checksums.txt format into a map.
func TestParseChecksums(t *testing.T) {
	content := `abc123def456  file1.tar.gz
789abc000def  file2.tar.gz
deadbeef1234  file3.tar.gz`

	result := parseChecksums(content)

	assert.Len(t, result, 3)
	assert.Equal(t, "abc123def456", result["file1.tar.gz"])
	assert.Equal(t, "789abc000def", result["file2.tar.gz"])
	assert.Equal(t, "deadbeef1234", result["file3.tar.gz"])
}

// TestParseChecksums_EmptyLines verifies that empty lines are skipped.
func TestParseChecksums_EmptyLines(t *testing.T) {
	content := `abc123  file1.tar.gz

def456  file2.tar.gz
`

	result := parseChecksums(content)
	assert.Len(t, result, 2)
}

// TestParseChecksums_EmptyContent verifies that empty content returns empty map.
func TestParseChecksums_EmptyContent(t *testing.T) {
	result := parseChecksums("")
	assert.Empty(t, result)
}

// TestParseChecksums_DotSlashPrefix verifies that "./" prefixes on filenames
// are stripped, matching the output of "sha256sum ./*.tar.gz".
func TestParseChecksums_DotSlashPrefix(t *testing.T) {
	content := "abc123  ./file1.tar.gz\ndef456  ./file2.tar.gz\n"
	result := parseChecksums(content)
	assert.Len(t, result, 2)
	assert.Equal(t, "abc123", result["file1.tar.gz"])
	assert.Equal(t, "def456", result["file2.tar.gz"])
}

// TestParseChecksums_MixedPrefixes verifies that files with and without "./"
// prefixes are both handled correctly.
func TestParseChecksums_MixedPrefixes(t *testing.T) {
	content := "abc123  ./file1.tar.gz\ndef456  file2.tar.gz\n"
	result := parseChecksums(content)
	assert.Len(t, result, 2)
	assert.Equal(t, "abc123", result["file1.tar.gz"])
	assert.Equal(t, "def456", result["file2.tar.gz"])
}

// TestTitleCase verifies OS name title-casing for GitHub release URLs.
func TestTitleCase(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"linux", "Linux"},
		{"darwin", "Darwin"},
		{"windows", "Windows"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, titleCase(tt.input))
		})
	}
}

// TestDownloader_Verify_ValidHash verifies that SHA256 verification passes for a valid hash.
func TestDownloader_Verify_ValidHash(t *testing.T) {
	logger := zerolog.New(zerolog.NewTestWriter(t))
	d := NewDownloader("1.0.0", t.TempDir(), logger)

	// Create a file with known content
	content := []byte("hello world")
	filePath := filepath.Join(t.TempDir(), "testfile")
	require.NoError(t, os.WriteFile(filePath, content, 0644))

	// Compute expected hash
	h := sha256.Sum256(content)
	expectedHash := hex.EncodeToString(h[:])

	err := d.verify(filePath, expectedHash)
	assert.NoError(t, err)
}

// TestDownloader_Verify_InvalidHash verifies that SHA256 verification fails for a mismatched hash.
func TestDownloader_Verify_InvalidHash(t *testing.T) {
	logger := zerolog.New(zerolog.NewTestWriter(t))
	d := NewDownloader("1.0.0", t.TempDir(), logger)

	content := []byte("hello world")
	filePath := filepath.Join(t.TempDir(), "testfile")
	require.NoError(t, os.WriteFile(filePath, content, 0644))

	err := d.verify(filePath, "0000000000000000000000000000000000000000000000000000000000000000")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "SHA256 mismatch")
}

// TestDownloader_FetchChecksums verifies downloading and parsing checksums from a mock server.
func TestDownloader_FetchChecksums(t *testing.T) {
	checksumContent := "abc123  file1.tar.gz\ndef456  file2.tar.gz\n"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1.0.0/checksums.txt", r.URL.Path)
		fmt.Fprint(w, checksumContent)
	}))
	defer server.Close()

	logger := zerolog.New(zerolog.NewTestWriter(t))
	d := NewDownloader("1.0.0", t.TempDir(), logger)
	d.baseURL = server.URL // Override base URL to mock server

	err := d.fetchChecksums(context.Background())
	require.NoError(t, err)
	assert.Len(t, d.checksums, 2)
	assert.Equal(t, "abc123", d.checksums["file1.tar.gz"])
}

// TestDownloader_FetchChecksums_ServerError verifies error handling when checksums download fails.
func TestDownloader_FetchChecksums_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	logger := zerolog.New(zerolog.NewTestWriter(t))
	d := NewDownloader("1.0.0", t.TempDir(), logger)
	d.baseURL = server.URL

	err := d.fetchChecksums(context.Background())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "status 404")
}

// TestDownloader_Download_FullFlow verifies the complete download, verify, and extract flow
// using a mock HTTP server serving a valid tarball with correct checksums.
func TestDownloader_Download_FullFlow(t *testing.T) {
	targetDir := t.TempDir()
	region := "us-east-1"
	binaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)
	binaryContent := []byte("#!/bin/sh\necho 'test binary'")

	logger := zerolog.New(zerolog.NewTestWriter(t))
	d := NewDownloader("1.0.0", targetDir, logger)
	archiveName := d.archiveName(region)

	// Create an archive containing the binary.
	archiveBytes := createTestArchive(t, archiveName, binaryName, binaryContent)

	// Compute checksum of the archive.
	h := sha256.Sum256(archiveBytes)
	archiveHash := hex.EncodeToString(h[:])

	checksumContent := fmt.Sprintf("%s  %s\n", archiveHash, archiveName)

	// Mock HTTP server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0.0/checksums.txt":
			fmt.Fprint(w, checksumContent)
		case "/v1.0.0/" + archiveName:
			w.Write(archiveBytes)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	d.baseURL = server.URL

	path, err := d.Download(context.Background(), region)
	require.NoError(t, err)
	assert.NotEmpty(t, path)

	// Verify the extracted binary exists and has correct content
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, binaryContent, content)

	// Verify executable permission
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.Mode()&0111 != 0, "binary should be executable")
}

// TestDownloader_Download_ChecksumMismatch verifies that download fails when
// the SHA256 checksum doesn't match.
func TestDownloader_Download_ChecksumMismatch(t *testing.T) {
	targetDir := t.TempDir()
	region := "us-east-1"
	binaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)

	logger := zerolog.New(zerolog.NewTestWriter(t))
	d := NewDownloader("1.0.0", targetDir, logger)
	archiveName := d.archiveName(region)
	archiveBytes := createTestArchive(t, archiveName, binaryName, []byte("binary"))

	// Provide wrong checksum
	wrongHash := "0000000000000000000000000000000000000000000000000000000000000000"
	checksumContent := fmt.Sprintf("%s  %s\n", wrongHash, archiveName)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0.0/checksums.txt":
			fmt.Fprint(w, checksumContent)
		case "/v1.0.0/" + archiveName:
			w.Write(archiveBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	d.baseURL = server.URL

	_, err := d.Download(context.Background(), region)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "SHA256 mismatch")

	entries, readErr := os.ReadDir(targetDir)
	require.NoError(t, readErr)
	assert.Empty(t, entries, "a rejected archive should leave no files behind")
}

// TestDownloader_Download_MissingChecksum verifies that download succeeds with a
// warning when no checksum entry exists for the requested tarball. This matches
// finfocus-core's lenient verification policy: only a confirmed hash mismatch is fatal.
func TestDownloader_Download_MissingChecksum(t *testing.T) {
	targetDir := t.TempDir()
	region := "us-east-1"
	binaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)
	binaryContent := []byte("#!/bin/sh\necho 'test binary'")
	logger := zerolog.New(zerolog.NewTestWriter(t))
	d := NewDownloader("1.0.0", targetDir, logger)
	archiveName := d.archiveName(region)

	archiveBytes := createTestArchive(t, archiveName, binaryName, binaryContent)

	// Checksums file has no entry for our archive.
	checksumContent := "abc123  some-other-file.tar.gz\n"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0.0/checksums.txt":
			fmt.Fprint(w, checksumContent)
		case "/v1.0.0/" + archiveName:
			w.Write(archiveBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	d.baseURL = server.URL

	path, err := d.Download(context.Background(), region)
	require.NoError(t, err, "missing checksum entry should warn, not fail")
	assert.NotEmpty(t, path)

	// Verify the extracted binary exists and has correct content
	content, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, binaryContent, content)
}

// TestDownloader_Download_ChecksumsFetchError verifies that download succeeds
// with a warning when checksums.txt cannot be fetched (e.g., 404).
func TestDownloader_Download_ChecksumsFetchError(t *testing.T) {
	targetDir := t.TempDir()
	region := "us-east-1"
	binaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)
	binaryContent := []byte("#!/bin/sh\necho 'test binary'")
	logger := zerolog.New(zerolog.NewTestWriter(t))
	d := NewDownloader("1.0.0", targetDir, logger)
	archiveName := d.archiveName(region)

	archiveBytes := createTestArchive(t, archiveName, binaryName, binaryContent)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0.0/checksums.txt":
			w.WriteHeader(http.StatusNotFound)
		case "/v1.0.0/" + archiveName:
			w.Write(archiveBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	d.baseURL = server.URL

	path, err := d.Download(context.Background(), region)
	require.NoError(t, err, "checksums.txt fetch failure should warn, not fail")
	assert.NotEmpty(t, path)

	// Verify the extracted binary exists and has correct content
	content, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, binaryContent, content)
}

func createTestArchive(t *testing.T, archiveName, filename string, content []byte) []byte {
	t.Helper()
	if strings.HasSuffix(strings.ToLower(archiveName), ".zip") {
		return createTestZip(t, filename, content)
	}
	return createTestTarball(t, filename, content)
}

// createTestTarball creates a tar.gz archive containing a single file with the given name and content.
func createTestTarball(t *testing.T, filename string, content []byte) []byte {
	t.Helper()

	tmpFile := filepath.Join(t.TempDir(), "test.tar.gz")
	f, err := os.Create(tmpFile)
	require.NoError(t, err)
	defer f.Close()

	gz := gzip.NewWriter(f)
	defer gz.Close()

	tw := tar.NewWriter(gz)
	defer tw.Close()

	hdr := &tar.Header{
		Name: filename,
		Mode: 0755,
		Size: int64(len(content)),
	}
	require.NoError(t, tw.WriteHeader(hdr))
	_, err = tw.Write(content)
	require.NoError(t, err)

	// Must close writers before reading back
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	require.NoError(t, f.Close())

	data, err := os.ReadFile(tmpFile)
	require.NoError(t, err)
	return data
}

// createTestZip creates a zip archive containing a single file with the given name and content.
func createTestZip(t *testing.T, filename string, content []byte) []byte {
	t.Helper()

	tmpFile := filepath.Join(t.TempDir(), "test.zip")
	f, err := os.Create(tmpFile)
	require.NoError(t, err)
	defer f.Close()

	zw := zip.NewWriter(f)
	header := &zip.FileHeader{
		Name:   filename,
		Method: zip.Deflate,
	}
	header.SetMode(0755)
	w, err := zw.CreateHeader(header)
	require.NoError(t, err)

	_, err = w.Write(content)
	require.NoError(t, err)

	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	data, err := os.ReadFile(tmpFile)
	require.NoError(t, err)
	return data
}

// TestDownloader_Download_ConcurrentSharedTargetDir verifies that two router processes
// sharing one binary directory can install the same region binary at the same time.
//
// Issue #536: two FinFocus cold starts that share one HOME each launch a router, and
// both download the us-east-1 archive into the same directory. When both wrote to the
// fixed archive path, the second os.Create truncated the first download mid-stream and
// the first process's cleanup deleted the file the second was still writing, so one or
// both downloads failed with a SHA256 mismatch or a missing file.
//
// Test workflow:
//  1. Builds a tar.gz archive around an incompressible binary and publishes its checksum
//  2. Serves the archive slowly in flushed chunks; the first request streams half its
//     body before the second request receives its headers, and the second body starts
//     only after the first has finished, so a shared archive path is always truncated
//     under the first download
//  3. Runs Download from two Downloaders that share one target directory, concurrently
//  4. Asserts both succeed, the binary bytes match the archive entry, and the directory
//     holds only the binary (no archive and no temp files)
func TestDownloader_Download_ConcurrentSharedTargetDir(t *testing.T) {
	targetDir := t.TempDir()
	region := "us-east-1"
	binaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)
	binaryContent := make([]byte, 256*1024)
	_, err := rand.Read(binaryContent)
	require.NoError(t, err)

	logger := zerolog.New(zerolog.NewTestWriter(t))
	first := NewDownloader("1.0.0", targetDir, logger)
	second := NewDownloader("1.0.0", targetDir, logger)
	archiveName := first.archiveName(region)
	archiveBytes := createTestArchive(t, archiveName, binaryName, binaryContent)
	sum := sha256.Sum256(archiveBytes)
	checksumContent := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName)

	server := httptest.NewServer(newStaggeredArchiveHandler(t, archiveName, archiveBytes, checksumContent))
	defer server.Close()
	first.baseURL = server.URL
	second.baseURL = server.URL

	paths := make([]string, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, d := range []*Downloader{first, second} {
		wg.Go(func() {
			paths[i], errs[i] = d.Download(context.Background(), region)
		})
	}
	wg.Wait()

	for i := range errs {
		require.NoError(t, errs[i], "downloader %d", i)
		assert.Equal(t, filepath.Join(targetDir, binaryName), paths[i])
	}
	content, err := os.ReadFile(filepath.Join(targetDir, binaryName))
	require.NoError(t, err)
	assert.True(t, bytes.Equal(binaryContent, content), "installed binary differs from the archive entry")

	assertOnlyEntry(t, targetDir, binaryName)
}

// newStaggeredArchiveHandler serves checksums.txt immediately and the archive in chunks,
// ordering two concurrent archive requests so that their writes to a shared path overlap.
//
// The first archive request waits for the second to arrive, then streams half of its
// body. Only then does the second request send its headers (which is when a client
// creates its output file). The second body starts after the first response is complete.
// Every wait is bounded so a broken client cannot hang the test.
func newStaggeredArchiveHandler(t *testing.T, archiveName string, archive []byte, checksums string) http.Handler {
	t.Helper()

	const (
		chunkCount = 64
		chunkDelay = 2 * time.Millisecond
		waitLimit  = 5 * time.Second
	)
	var arrivals atomic.Int32
	bothArrived := make(chan struct{})
	firstHalfSent := make(chan struct{})
	firstDone := make(chan struct{})

	wait := func(ch <-chan struct{}, what string) bool {
		select {
		case <-ch:
			return true
		case <-time.After(waitLimit):
			t.Errorf("timed out waiting for %s", what)
			return false
		}
	}
	stream := func(w http.ResponseWriter, from, to int) {
		flusher := w.(http.Flusher)
		chunk := (len(archive) + chunkCount - 1) / chunkCount
		for off := from; off < to; off += chunk {
			_, _ = w.Write(archive[off:min(off+chunk, to)])
			flusher.Flush()
			time.Sleep(chunkDelay)
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0.0/checksums.txt":
			fmt.Fprint(w, checksums)
			return
		case "/v1.0.0/" + archiveName:
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Length", strconv.Itoa(len(archive)))
		half := len(archive) / 2
		if arrivals.Add(1) == 1 {
			if !wait(bothArrived, "the second archive request") {
				return
			}
			w.WriteHeader(http.StatusOK)
			stream(w, 0, half)
			time.Sleep(20 * time.Millisecond)
			close(firstHalfSent)
			stream(w, half, len(archive))
			close(firstDone)
			return
		}

		close(bothArrived)
		if !wait(firstHalfSent, "the first half of the first archive") {
			return
		}
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		if !wait(firstDone, "the first archive to finish") {
			return
		}
		time.Sleep(20 * time.Millisecond)
		stream(w, 0, len(archive))
	})
}

// TestDownloader_Download_ZipArchive verifies that a .zip release archive downloaded
// through Download is extracted with the zip reader.
//
// The archive is saved under a temp name that has no .zip suffix, so the format must
// come from the release archive name and not from the path on disk. Without that, every
// Windows download would reach the tar.gz reader and fail.
//
// Test workflow:
//  1. Forces the Windows archive name, which ends in .zip
//  2. Serves a zip that holds the .exe binary, with its checksum
//  3. Calls Download and asserts the .exe is installed with the archived bytes
func TestDownloader_Download_ZipArchive(t *testing.T) {
	targetDir := t.TempDir()
	region := "us-east-1"
	binaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s.exe", region)
	binaryContent := []byte("MZ test windows binary")

	logger := zerolog.New(zerolog.NewTestWriter(t))
	d := NewDownloader("1.0.0", targetDir, logger)
	d.goos = "windows"
	archiveName := d.archiveName(region)
	require.True(t, strings.HasSuffix(archiveName, ".zip"), "archive name %s", archiveName)

	archiveBytes := createTestArchive(t, archiveName, binaryName, binaryContent)
	sum := sha256.Sum256(archiveBytes)
	checksumContent := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0.0/checksums.txt":
			fmt.Fprint(w, checksumContent)
		case "/v1.0.0/" + archiveName:
			_, _ = w.Write(archiveBytes)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	d.baseURL = server.URL

	path, err := d.Download(context.Background(), region)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(targetDir, binaryName), path)

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, binaryContent, content)
}

// TestInstallAtomic verifies how installAtomic installs a temp file and handles a
// failed rename.
//
// The rename is tried up to renameAttempts times, so a rename that fails briefly
// still installs the new binary. A rename that keeps failing keeps the destination
// only when it is already a non-empty regular file: on Windows a running binary
// cannot be replaced, and another router may have installed the same binary first.
// That result returns the destination with an error wrapping errKeptExistingBinary
// and the rename error, so the caller can log it. An empty file, a missing file, a
// directory, or a dangling symlink at the destination returns only the rename
// error. In every case the temp file is removed.
//
// Test workflow:
//  1. Writes the temp file and sets up the destination for the row
//  2. Calls installAtomic with a rename that fails the row's number of times first
//  3. Asserts the temp file is gone and the number of rename calls, then checks the
//     returned path or error and the installed bytes and mode
func TestInstallAtomic(t *testing.T) {
	errRename := errors.New("rename refused")
	writeOldBinary := func(t *testing.T, dest string) {
		require.NoError(t, os.WriteFile(dest, []byte("running binary"), 0o755))
	}

	tests := []struct {
		name      string
		setupDest func(t *testing.T, dest string)
		failures  int
		wantCalls int
		wantErr   bool
		wantKept  bool
		wantBytes []byte
	}{
		{
			name:      "rename succeeds",
			setupDest: func(*testing.T, string) {},
			wantCalls: 1,
			wantBytes: []byte("new binary"),
		},
		{
			name:      "rename succeeds on a retry over non-empty regular file",
			setupDest: writeOldBinary,
			failures:  2,
			wantCalls: 3,
			wantBytes: []byte("new binary"),
		},
		{
			name:      "rename fails over non-empty regular file",
			setupDest: writeOldBinary,
			failures:  renameAttempts,
			wantCalls: renameAttempts,
			wantKept:  true,
			wantBytes: []byte("running binary"),
		},
		{
			name: "rename fails over empty file",
			setupDest: func(t *testing.T, dest string) {
				require.NoError(t, os.WriteFile(dest, nil, 0o755))
			},
			failures:  renameAttempts,
			wantCalls: renameAttempts,
			wantErr:   true,
		},
		{
			name:      "rename fails with no destination",
			setupDest: func(*testing.T, string) {},
			failures:  renameAttempts,
			wantCalls: renameAttempts,
			wantErr:   true,
		},
		{
			name: "rename fails over directory",
			setupDest: func(t *testing.T, dest string) {
				require.NoError(t, os.Mkdir(dest, 0o755))
			},
			failures:  renameAttempts,
			wantCalls: renameAttempts,
			wantErr:   true,
		},
		{
			name: "rename fails over dangling symlink",
			setupDest: func(t *testing.T, dest string) {
				if runtime.GOOS == "windows" {
					t.Skip("symlinks need extra privileges on Windows")
				}
				require.NoError(t, os.Symlink(filepath.Join(filepath.Dir(dest), "missing"), dest))
			},
			failures:  renameAttempts,
			wantCalls: renameAttempts,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, "finfocus-plugin-aws-public-us-east-1")
			tmp := filepath.Join(dir, ".finfocus-plugin-aws-public-us-east-1.123.tmp")
			require.NoError(t, os.WriteFile(tmp, []byte("new binary"), 0o600))
			tt.setupDest(t, dest)

			var calls int
			got, err := installAtomic(tmp, dest, failingRename(tt.failures, errRename, &calls))

			assert.NoFileExists(t, tmp, "temp file should be removed")
			assert.Equal(t, tt.wantCalls, calls, "rename calls")
			if tt.wantErr {
				require.ErrorIs(t, err, errRename)
				assert.NotErrorIs(t, err, errKeptExistingBinary)
				assert.Empty(t, got)
				return
			}
			if tt.wantKept {
				require.ErrorIs(t, err, errKeptExistingBinary)
				require.ErrorIs(t, err, errRename)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, dest, got)
			content, readErr := os.ReadFile(dest)
			require.NoError(t, readErr)
			assert.Equal(t, tt.wantBytes, content)
			if runtime.GOOS != "windows" {
				info, statErr := os.Stat(dest)
				require.NoError(t, statErr)
				assert.NotZero(t, info.Mode()&0o111, "installed binary should be executable")
			}
		})
	}
}

// TestDownloader_Download_ReplacesBinaryByRename verifies that Download installs a
// new binary by renaming a new file over the old one, rather than rewriting the
// installed file in place.
//
// Writing in place would let another router exec or read a half-written binary, and
// would truncate a binary that is running. A rename swaps in a new inode, so a
// process that already opened the old binary keeps reading the old bytes.
//
// Test workflow:
//  1. Installs an old binary at the destination and records its file identity
//  2. On non-Windows, keeps a handle open on the old binary (on Windows an open
//     handle blocks the rename, which would take the keep-existing fallback)
//  3. Runs a normal Download of a new binary
//  4. Asserts the destination is a different file with the new bytes, and that the
//     open handle still reads the old bytes
func TestDownloader_Download_ReplacesBinaryByRename(t *testing.T) {
	targetDir := t.TempDir()
	region := "us-east-1"
	binaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)
	dest := filepath.Join(targetDir, binaryName)
	oldContent := []byte("old binary")
	newContent := []byte("#!/bin/sh\necho 'new binary'")
	require.NoError(t, os.WriteFile(dest, oldContent, 0o755))
	before, err := os.Stat(dest)
	require.NoError(t, err)

	var oldHandle *os.File
	if runtime.GOOS != "windows" {
		oldHandle, err = os.Open(dest)
		require.NoError(t, err)
		defer oldHandle.Close()
	}

	d := newReleaseDownloader(t, targetDir, region, binaryName, newContent)

	path, err := d.Download(context.Background(), region)
	require.NoError(t, err)
	assert.Equal(t, dest, path)

	after, err := os.Stat(dest)
	require.NoError(t, err)
	assert.False(t, os.SameFile(before, after), "the binary should be replaced by rename, not rewritten in place")
	content, err := os.ReadFile(dest)
	require.NoError(t, err)
	assert.Equal(t, newContent, content)

	if oldHandle != nil {
		oldBytes, readErr := io.ReadAll(oldHandle)
		require.NoError(t, readErr)
		assert.Equal(t, oldContent, oldBytes, "an open handle should still read the old binary")
	}
}

// TestDownloader_Download_KeepsInstalledBinaryWhenRenameFails verifies that Download
// uses the installed binary when the new one cannot be renamed over it.
//
// On Windows a running binary cannot be replaced. Download must then return the
// installed binary without an error (installAtomic reports the kept binary through
// errKeptExistingBinary, which the extractor logs and absorbs) and leave no temp file.
//
// Test workflow:
//  1. Installs an old binary at the destination
//  2. Sets a rename that always fails and runs Download
//  3. Asserts the destination path, no error, every rename attempt used, the old
//     bytes kept, and only the binary left in the directory
func TestDownloader_Download_KeepsInstalledBinaryWhenRenameFails(t *testing.T) {
	targetDir := t.TempDir()
	region := "us-east-1"
	binaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)
	dest := filepath.Join(targetDir, binaryName)
	oldContent := []byte("running binary")
	require.NoError(t, os.WriteFile(dest, oldContent, 0o755))

	d := newReleaseDownloader(t, targetDir, region, binaryName, []byte("new binary"))
	var calls int
	d.rename = failingRename(renameAttempts, errors.New("sharing violation"), &calls)

	path, err := d.Download(context.Background(), region)
	require.NoError(t, err)
	assert.Equal(t, dest, path)
	assert.Equal(t, renameAttempts, calls, "rename calls")

	content, err := os.ReadFile(dest)
	require.NoError(t, err)
	assert.Equal(t, oldContent, content)
	assertOnlyEntry(t, targetDir, binaryName)
}

// TestDownloader_Download_RetriesFailedRename verifies that Download installs the new
// binary when the rename fails briefly and then succeeds.
//
// On Windows, antivirus can hold the installed binary open for a moment, so the
// first renames fail with a sharing violation. Keeping the old binary at that point
// would discard a verified download and launch an older version.
//
// Test workflow:
//  1. Installs an old binary at the destination
//  2. Sets a rename that fails twice and then renames, and runs Download
//  3. Asserts three rename calls, the new bytes installed, and only the binary left
func TestDownloader_Download_RetriesFailedRename(t *testing.T) {
	targetDir := t.TempDir()
	region := "us-east-1"
	binaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)
	dest := filepath.Join(targetDir, binaryName)
	newContent := []byte("new binary")
	require.NoError(t, os.WriteFile(dest, []byte("running binary"), 0o755))

	d := newReleaseDownloader(t, targetDir, region, binaryName, newContent)
	var calls int
	d.rename = failingRename(2, errors.New("sharing violation"), &calls)

	path, err := d.Download(context.Background(), region)
	require.NoError(t, err)
	assert.Equal(t, dest, path)
	assert.Equal(t, 3, calls, "rename calls")

	content, err := os.ReadFile(dest)
	require.NoError(t, err)
	assert.Equal(t, newContent, content)
	assertOnlyEntry(t, targetDir, binaryName)
}

// newReleaseDownloader returns a Downloader for version 1.0.0 whose base URL is a test
// server that publishes one archive holding binaryName with content, and its checksum.
func newReleaseDownloader(t *testing.T, targetDir, region, binaryName string, content []byte) *Downloader {
	t.Helper()

	d := NewDownloader("1.0.0", targetDir, zerolog.New(zerolog.NewTestWriter(t)))
	archiveName := d.archiveName(region)
	archiveBytes := createTestArchive(t, archiveName, binaryName, content)
	sum := sha256.Sum256(archiveBytes)
	checksumContent := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.0.0/checksums.txt":
			fmt.Fprint(w, checksumContent)
		case "/v1.0.0/" + archiveName:
			_, _ = w.Write(archiveBytes)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	d.baseURL = server.URL
	return d
}

// failingRename returns a rename function that fails its first failures calls with
// err and then renames with os.Rename. Every call is counted in calls.
func failingRename(failures int, err error, calls *int) func(string, string) error {
	return func(oldPath, newPath string) error {
		*calls++
		if *calls <= failures {
			return err
		}
		return os.Rename(oldPath, newPath)
	}
}

// assertOnlyEntry asserts that dir holds exactly one entry, named name.
func assertOnlyEntry(t *testing.T, dir, name string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	assert.Equal(t, []string{name}, names)
}
