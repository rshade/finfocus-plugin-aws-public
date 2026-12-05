#!/bin/bash
# Checks the binaries scripts/build-region.sh built for one region: the
# expected number of targets is present, and none is small enough to have
# embedded only the fallback pricing (a binary built without its region tag
# is a few MB). The size floor matches scripts/verify-release-binaries.sh.
#
# Usage: scripts/verify-region-binaries.sh <dist-dir> <region>
# Environment:
#   MIN_BINARY_SIZE   smallest acceptable binary, in bytes (default 100000000)
#   EXPECTED_TARGETS  binaries expected for the region (default 6)

set -euo pipefail

DIST_DIR="${1:-}"
REGION="${2:-}"
MIN_BINARY_SIZE="${MIN_BINARY_SIZE:-100000000}"
EXPECTED_TARGETS="${EXPECTED_TARGETS:-6}"

if [ -z "$DIST_DIR" ] || [ -z "$REGION" ]; then
	echo "Usage: $0 <dist-dir> <region>" >&2
	exit 2
fi
if ! [[ "$MIN_BINARY_SIZE" =~ ^[1-9][0-9]*$ ]]; then
	echo "ERROR: MIN_BINARY_SIZE must be a positive integer in bytes, got '$MIN_BINARY_SIZE'" >&2
	exit 2
fi
if ! [[ "$EXPECTED_TARGETS" =~ ^[1-9][0-9]*$ ]]; then
	echo "ERROR: EXPECTED_TARGETS must be a positive integer, got '$EXPECTED_TARGETS'" >&2
	exit 2
fi
if [ ! -d "$DIST_DIR" ]; then
	echo "ERROR: directory not found: $DIST_DIR" >&2
	exit 1
fi

binaries=()
while IFS= read -r -d '' binary; do
	binaries+=("$binary")
done < <(find "$DIST_DIR" -type f \( -name "finfocus-plugin-aws-public-${REGION}" -o -name "finfocus-plugin-aws-public-${REGION}.exe" \) -print0 | sort -z)

if [ "${#binaries[@]}" -ne "$EXPECTED_TARGETS" ]; then
	echo "ERROR: expected $EXPECTED_TARGETS binaries for $REGION, found ${#binaries[@]}" >&2
	if [ "${#binaries[@]}" -gt 0 ]; then
		printf '  %s\n' "${binaries[@]}" >&2
	fi
	exit 1
fi

failed=0
for binary in "${binaries[@]}"; do
	size="$(stat -c%s "$binary" 2>/dev/null || stat -f%z "$binary")"
	if [ "$size" -lt "$MIN_BINARY_SIZE" ]; then
		echo "ERROR: $binary is $((size / 1000000)) MB, below $((MIN_BINARY_SIZE / 1000000)) MB: fallback pricing" >&2
		failed=1
	else
		echo "OK $binary ($((size / 1000000)) MB)"
	fi
done
exit "$failed"
