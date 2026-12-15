package router

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

const (
	// defaultBaseURL is the GitHub Releases base URL for downloading region binaries.
	defaultBaseURL = "https://github.com/rshade/finfocus-plugin-aws-public/releases/download"

	// checksumFieldCount is the expected number of fields in a checksums.txt line (hash + filename).
	checksumFieldCount = 2

	// maxBinarySize is the maximum allowed size for extracted binaries (500 MB).
	// This prevents decompression bomb attacks.
	maxBinarySize = 500 * 1024 * 1024

	// downloadTimeout is the HTTP client timeout for downloading release artifacts.
	downloadTimeout = 5 * time.Minute

	// renameAttempts is how many times installAtomic tries the rename. On Windows,
	// replacing a file that antivirus or the indexer holds open fails briefly with
	// a sharing violation or access denied.
	renameAttempts = 5

	// renameFirstRetryDelay is the wait before the second rename attempt. It
	// doubles for each later attempt, so all retries wait 150 ms in total.
	renameFirstRetryDelay = 10 * time.Millisecond
)

// errKeptExistingBinary marks an installAtomic result where the rename failed but
// a complete binary was already installed at the destination and is kept.
var errKeptExistingBinary = errors.New("kept the existing binary")

// Downloader handles binary download, SHA256 verification, and extraction.
type Downloader struct {
	version    string
	baseURL    string
	targetDir  string
	checksums  map[string]string
	goos       string
	rename     func(oldpath, newpath string) error
	httpClient *http.Client
	mu         sync.Mutex
	logger     zerolog.Logger
}

// NewDownloader creates a new Downloader for the given version.
func NewDownloader(version, targetDir string, logger zerolog.Logger) *Downloader {
	return &Downloader{
		version:   version,
		baseURL:   defaultBaseURL,
		targetDir: targetDir,
		goos:      runtime.GOOS,
		rename:    os.Rename,
		httpClient: &http.Client{
			Timeout: downloadTimeout,
		},
		logger: logger.With().Str("component", "downloader").Logger(),
	}
}

// Download downloads, verifies, and extracts a region binary.
// It returns the absolute path to the extracted binary.
//
// The archive is downloaded to a private temp file in the target directory, and
// the binary is extracted to another and renamed into place, so several router
// processes that share one directory never write to the same file. d.mu only
// serializes downloads within one process.
func (d *Downloader) Download(ctx context.Context, region string) (string, error) {
	if err := validateRegion(region); err != nil {
		return "", err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	// Ensure checksums are loaded (best-effort — warn on failure).
	// We retry on each Download call until a fetch succeeds, so a transient
	// error during the first region download doesn't permanently disable
	// verification for all subsequent regions.
	if d.checksums == nil {
		if err := d.fetchChecksums(ctx); err != nil {
			d.logger.Warn().Err(err).Msg("failed to fetch checksums, skipping verification")
		}
	}

	// Construct tarball filename
	archiveName := d.archiveName(region)

	// Download the release archive.
	tarballURL := fmt.Sprintf("%s/v%s/%s", d.baseURL, d.version, archiveName)
	d.logger.Info().
		Str("url", tarballURL).
		Str("region", region).
		Msg("downloading region binary")

	archivePath, err := d.downloadFile(ctx, tarballURL, archiveName)
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}
	defer func() { _ = os.Remove(archivePath) }()

	// Verify SHA256 — a confirmed mismatch is always fatal, but a missing
	// entry only warns.  This matches finfocus-core's lenient policy and
	// avoids hard failures when checksums.txt is incomplete or was generated
	// with path prefixes.  See: https://github.com/rshade/finfocus-plugin-aws-public/issues/351
	expectedHash, ok := d.checksums[archiveName]
	if !ok {
		d.logger.Warn().
			Str("file", archiveName).
			Msg("no checksum entry found, skipping verification")
	} else if verifyErr := d.verify(archivePath, expectedHash); verifyErr != nil {
		return "", verifyErr
	} else {
		d.logger.Debug().Str("file", archiveName).Msg("SHA256 verification passed")
	}

	binaryPath, err := d.extractBinary(archivePath, archiveName, region)
	if err != nil {
		return "", fmt.Errorf("extraction failed: %w", err)
	}

	d.logger.Info().
		Str("region", region).
		Str("path", binaryPath).
		Msg("region binary installed")

	return binaryPath, nil
}

func (d *Downloader) archiveName(region string) string {
	goos := d.goos
	goarch := runtime.GOARCH
	extension := ".tar.gz"
	if goos == "windows" {
		extension = ".zip"
	}
	releaseArch := goarch
	switch goarch {
	case "amd64":
		releaseArch = "x86_64"
	case "386":
		releaseArch = "i386"
	}
	return fmt.Sprintf(
		"finfocus-plugin-aws-public_%s_%s_%s_%s%s",
		d.version,
		titleCase(goos),
		releaseArch,
		region,
		extension,
	)
}

// fetchChecksums downloads and parses the checksums.txt file from the release.
func (d *Downloader) fetchChecksums(ctx context.Context) error {
	url := fmt.Sprintf("%s/v%s/checksums.txt", d.baseURL, d.version)
	d.logger.Debug().Str("url", url).Msg("fetching checksums")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to download checksums: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("checksums download returned status %d", resp.StatusCode)
	}

	const maxChecksumsSize = 1 * 1024 * 1024 // 1MB max for checksums.txt
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxChecksumsSize))
	if err != nil {
		return fmt.Errorf("failed to read checksums: %w", err)
	}

	d.checksums = parseChecksums(string(body))
	d.logger.Debug().Int("entries", len(d.checksums)).Msg("checksums loaded")
	return nil
}

// parseChecksums parses a checksums.txt file into a map of filename to SHA256 hash.
// Format: <hash>  <filename> (two spaces between hash and filename).
// Leading "./" prefixes on filenames are stripped for compatibility with
// checksums generated by "sha256sum ./*.tar.gz" (which preserves the "./" path).
func parseChecksums(content string) map[string]string {
	result := make(map[string]string)
	for line := range strings.SplitSeq(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Format: hash  filename (with two spaces)
		parts := strings.Fields(line)
		if len(parts) == checksumFieldCount {
			filename := strings.TrimPrefix(parts[1], "./")
			result[filename] = parts[0]
		}
	}
	return result
}

// verify computes SHA256 of the file and compares against the expected hash.
func (d *Downloader) verify(filePath, expectedHash string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open file for verification: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, copyErr := io.Copy(h, f); copyErr != nil {
		return fmt.Errorf("failed to compute SHA256: %w", copyErr)
	}

	actualHash := hex.EncodeToString(h.Sum(nil))
	if actualHash != expectedHash {
		return fmt.Errorf("SHA256 mismatch: expected %s, got %s", expectedHash, actualHash)
	}

	return nil
}

// downloadFile downloads a URL to a new temp file in the target directory and
// returns the temp file's path. The name starts with a dot and ends in .tmp, so
// Discover never mistakes it for a binary. The caller removes the file.
func (d *Downloader) downloadFile(ctx context.Context, url, archiveName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download returned status %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBinarySize {
		return "", fmt.Errorf("download too large: %d bytes", resp.ContentLength)
	}

	out, createErr := os.CreateTemp(d.targetDir, tempPattern(archiveName))
	if createErr != nil {
		return "", fmt.Errorf("failed to create file: %w", createErr)
	}
	tmpPath := out.Name()

	written, copyErr := io.Copy(out, io.LimitReader(resp.Body, maxBinarySize+1))
	closeErr := out.Close()
	switch {
	case copyErr != nil:
		err = fmt.Errorf("failed to write file: %w", copyErr)
	case written > maxBinarySize:
		err = errors.New("download exceeded maximum allowed size")
	case closeErr != nil:
		err = fmt.Errorf("failed to close file: %w", closeErr)
	}
	if err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}

	return tmpPath, nil
}

// tempPattern returns the os.CreateTemp pattern for a file that will become, or
// was downloaded as, name.
func tempPattern(name string) string {
	return "." + name + ".*.tmp"
}

// extractBinary extracts the region binary from a release archive. The format
// comes from archiveName, because archivePath is a temp name with no extension.
func (d *Downloader) extractBinary(archivePath, archiveName, region string) (string, error) {
	if strings.HasSuffix(strings.ToLower(archiveName), ".zip") {
		return d.extractBinaryFromZip(archivePath, region)
	}
	return d.extractBinaryFromTarGz(archivePath, region)
}

// extractBinaryFromTarGz extracts the region binary from a tar.gz archive.
func (d *Downloader) extractBinaryFromTarGz(tarballPath, region string) (string, error) {
	f, err := os.Open(tarballPath)
	if err != nil {
		return "", fmt.Errorf("failed to open tarball: %w", err)
	}
	defer f.Close()

	gz, gzErr := gzip.NewReader(f)
	if gzErr != nil {
		return "", fmt.Errorf("failed to create gzip reader: %w", gzErr)
	}
	defer gz.Close()

	expectedBinaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)

	tr := tar.NewReader(gz)
	for {
		header, nextErr := tr.Next()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			return "", fmt.Errorf("tar read error: %w", nextErr)
		}

		baseName := filepath.Base(header.Name)
		if baseName != expectedBinaryName && baseName != expectedBinaryName+".exe" {
			continue
		}

		return d.extractTarEntry(tr, region, baseName, header.Size)
	}

	return "", fmt.Errorf("binary %s not found in archive", expectedBinaryName)
}

// extractBinaryFromZip extracts the region binary from a zip archive.
func (d *Downloader) extractBinaryFromZip(archivePath, region string) (string, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", fmt.Errorf("failed to open zip archive: %w", err)
	}
	defer zr.Close()

	expectedBinaryName := fmt.Sprintf("finfocus-plugin-aws-public-%s", region)
	for _, file := range zr.File {
		baseName := filepath.Base(file.Name)
		if baseName != expectedBinaryName && baseName != expectedBinaryName+".exe" {
			continue
		}

		if file.UncompressedSize64 > maxBinarySize {
			return "", fmt.Errorf("binary %s is too large: %d bytes", baseName, file.UncompressedSize64)
		}

		rc, openErr := file.Open()
		if openErr != nil {
			return "", fmt.Errorf("failed to open zip entry %s: %w", baseName, openErr)
		}
		// Safe: UncompressedSize64 is bounded by maxBinarySize (500MB) above,
		// which fits in int64.
		entrySize := int64(file.UncompressedSize64)
		destPath, extractErr := d.extractTarEntry(rc, region, baseName, entrySize)
		closeErr := rc.Close()
		if extractErr != nil {
			return "", extractErr
		}
		if closeErr != nil {
			return "", fmt.Errorf("failed to close zip entry %s: %w", baseName, closeErr)
		}
		return destPath, nil
	}

	return "", fmt.Errorf("binary %s not found in archive", expectedBinaryName)
}

// extractTarEntry writes a single archive entry to a temp file with size limits,
// then installs it in the target directory with installAtomic. When installAtomic
// keeps an existing binary, the failed rename is logged and the binary is used.
func (d *Downloader) extractTarEntry(r io.Reader, region, baseName string, size int64) (string, error) {
	if size > maxBinarySize {
		return "", fmt.Errorf("binary %s is too large: %d bytes", baseName, size)
	}

	out, createErr := os.CreateTemp(d.targetDir, tempPattern(baseName))
	if createErr != nil {
		return "", fmt.Errorf("failed to create binary: %w", createErr)
	}
	tmpPath := out.Name()

	// Copy exactly the expected entry size and fail if the archive stream is truncated.
	written, copyErr := io.Copy(out, io.LimitReader(r, size))
	closeErr := out.Close()
	var err error
	switch {
	case copyErr != nil:
		err = fmt.Errorf("failed to extract binary: %w", copyErr)
	case written != size:
		err = fmt.Errorf(
			"binary %s truncated during extraction: expected %d bytes, got %d",
			baseName, size, written,
		)
	case closeErr != nil:
		err = fmt.Errorf("failed to close extracted binary: %w", closeErr)
	}
	if err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}

	destPath, err := installAtomic(tmpPath, filepath.Join(d.targetDir, baseName), d.rename)
	if errors.Is(err, errKeptExistingBinary) {
		d.logger.Warn().
			Err(err).
			Str("region", region).
			Str("path", destPath).
			Msg("could not replace region binary, using the installed one")
		return destPath, nil
	}
	return destPath, err
}

// installAtomic makes the closed temp file tmpPath executable and renames it to
// destPath, so readers see either the old binary or the complete new one.
//
// A failed rename is retried renameAttempts times with a short doubling delay,
// because on Windows a file briefly held open by antivirus cannot be replaced.
// If the rename still fails while destPath is already a non-empty regular file,
// the existing binary is kept: installAtomic returns destPath with an error that
// wraps errKeptExistingBinary and the rename error, so the caller can log it and
// go on. On Windows a running binary cannot be replaced, and another router
// process may have installed the same binary first. In every other failure it
// returns an empty path and the rename error. tmpPath is always gone when
// installAtomic returns.
func installAtomic(tmpPath, destPath string, rename func(string, string) error) (string, error) {
	//nolint:gosec // G302: Binary must be executable
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("failed to set executable permission: %w", err)
	}

	renameErr := renameWithRetry(tmpPath, destPath, rename)
	if renameErr == nil {
		return destPath, nil
	}
	_ = os.Remove(tmpPath)

	if info, err := os.Lstat(destPath); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		return destPath, fmt.Errorf("%w: %w", errKeptExistingBinary, renameErr)
	}
	return "", fmt.Errorf("failed to install binary: %w", renameErr)
}

// renameWithRetry calls rename up to renameAttempts times, waiting
// renameFirstRetryDelay before the first retry and doubling the wait after
// each one. It returns the last error.
func renameWithRetry(oldPath, newPath string, rename func(string, string) error) error {
	delay := renameFirstRetryDelay
	var err error
	for attempt := 1; ; attempt++ {
		if err = rename(oldPath, newPath); err == nil || attempt == renameAttempts {
			return err
		}
		time.Sleep(delay)
		delay *= 2
	}
}

// titleCase returns the string with the first letter capitalized (for OS naming in GitHub releases).
func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
