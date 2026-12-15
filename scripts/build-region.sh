#!/bin/bash
# Build binaries for a single AWS region
# Usage: ./scripts/build-region.sh <region> [--snapshot]
#
# This script:
# 1. Generates pricing data for the specified region only
# 2. Builds 6 binaries (3 OS × 2 arch) using goreleaser
#
# CI runs it once per region, each region in its own job (.github/workflows/test.yml).

set -euo pipefail

REGION="${1:-}"
SNAPSHOT_FLAG=""

if [[ "$REGION" == "" ]]; then
    echo "Usage: $0 <region> [--snapshot]"
    echo "Example: $0 us-east-1 --snapshot"
    exit 1
fi

# Check for --snapshot flag
if [[ "${2:-}" == "--snapshot" ]]; then
    SNAPSHOT_FLAG="--snapshot"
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
echo "Building binaries for $REGION..."
cat > ".goreleaser.region.yaml" << EOF
version: 2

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
  - formats:
      - tar.gz
    name_template: >-
      {{ .ProjectName }}_
      {{- .Version }}_
      {{- title .Os }}_
      {{- if eq .Arch "amd64" }}x86_64
      {{- else if eq .Arch "386" }}i386
      {{- else }}{{ .Arch }}{{ end }}
      {{- if .Arm }}v{{ .Arm }}{{ end }}
    format_overrides:
      - goos: windows
        formats: [ 'zip' ]

checksum:
  disable: true

snapshot:
  version_template: "{{ incpatch .Version }}-next"

changelog:
  disable: true

source:
  enabled: false
EOF

goreleaser build --config .goreleaser.region.yaml --clean $SNAPSHOT_FLAG

rm -f .goreleaser.region.yaml

echo "=== Completed: $REGION ==="
