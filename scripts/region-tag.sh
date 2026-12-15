#!/bin/bash
# Maps an AWS region name to its Go build tag suffix, from regions.yaml
# Usage: ./scripts/region-tag.sh <region>
# Example: ./scripts/region-tag.sh us-east-1 → use1 (build with -tags region_use1)

set -euo pipefail

# shellcheck source=lib/region-mappings.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib/region-mappings.sh"
region_mappings_load

if ! tag="$(region_build_tag "${1:-}")"; then
    echo "Unknown region: ${1:-}" >&2
    echo "Supported regions (internal/pricing/regions.yaml): $(region_names | tr '\n' ' ')" >&2
    exit 1
fi

echo "${tag#region_}"
