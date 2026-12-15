#!/bin/bash
# Build and release binaries for a single AWS region
# Usage: ./scripts/release-region.sh <region>
#
# This script:
# 1. Generates pricing data for the specified region only
# 2. Builds and archives 6 binaries (3 OS × 2 arch) using goreleaser
# 3. Cleans up Go build cache to free disk space
#
# release.yml runs it once per region job. It leaves the archives in dist/;
# the workflow's publish job uploads them. It does not publish anything.

set -euo pipefail

REGION="${1:-}"

if [[ "$REGION" == "" ]]; then
    echo "Usage: $0 <region>"
    echo "Example: $0 us-east-1"
    exit 1
fi

# Map region to build tag (internal/pricing/regions.yaml is the only region list)
# shellcheck source=lib/region-mappings.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib/region-mappings.sh"
region_mappings_load

if ! TAG="$(region_build_tag "$REGION")"; then
    echo "ERROR: Unknown region '$REGION'"
    echo "Valid regions: $(region_names | tr '\n' ' ')"
    exit 1
fi

echo "=== Building region: $REGION (tag: $TAG) ==="

# Step 1: Generate region configs (embed files and GoReleaser config)
echo "Generating region configs..."
make generate-embeds
make generate-goreleaser

# Step 2: Generate pricing data for this region only
echo "Generating pricing data for $REGION..."
go run ./tools/generate-pricing --regions "$REGION" --out-dir ./internal/pricing/data

# Step 3: Build using goreleaser with region-specific config
# Note: We use --skip=validate,announce,publish to just build archives
# The main workflow handles the final release upload
echo "Building binaries for $REGION..."
cat > ".goreleaser.region.yaml" << EOF
version: 2

dist: _build/$REGION

builds:
  - id: $REGION
    main: ./cmd/finfocus-plugin-aws-public
    binary: finfocus-plugin-aws-public-$REGION
    env:
      - CGO_ENABLED=0
    goos:
      - linux
      - darwin
      - windows
    goarch:
      - amd64
      - arm64
    tags:
      - $TAG
    ldflags:
      - -s -w -X main.version={{.Version}}

archives:
  - id: $REGION
    format: tar.gz
    name_template: >-
      {{ .ProjectName }}_
      {{- .Version }}_
      {{- title .Os }}_
      {{- if eq .Arch "amd64" }}x86_64
      {{- else if eq .Arch "386" }}i386
      {{- else }}{{ .Arch }}{{ end }}
      {{- if .Arm }}v{{ .Arm }}{{ end }}_$REGION
    format_overrides:
      - goos: windows
        format: zip

# Disable checksum per-region - we'll generate combined checksums at the end
checksum:
  disable: true

changelog:
  disable: true

source:
  enabled: false

# Skip everything except build+archive - we just want the artifacts
release:
  disable: true
EOF

goreleaser release --config .goreleaser.region.yaml --skip=validate,announce,publish --clean

# Move artifacts to main dist folder
mkdir -p dist
mv _build/"$REGION"/*.{tar.gz,zip} dist/
rm -rf _build

# Step 4: Clean up to free disk space for next region
echo "Cleaning up build cache..."
rm -f .goreleaser.region.yaml
# Remove the raw binaries but keep archives

go clean -cache

echo "=== Completed: $REGION ==="
