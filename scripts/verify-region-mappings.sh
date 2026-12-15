#!/usr/bin/env bash
# Fails when a script or the Makefile carries its own region table (#287).
#
# internal/pricing/regions.yaml is the only list of regions; scripts read it
# through scripts/lib/region-mappings.sh. This check rejects an associative
# array entry or a case arm keyed by a region name, and loads regions.yaml to
# apply the region_<id> tag rule.
#
# Usage: verify-region-mappings.sh [FILE...]
#   With no FILE, checks scripts/*.sh (not lib/, not *_test.sh) and the
#   Makefile. A FILE named on the command line is always checked.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=lib/region-mappings.sh
source "$ROOT/scripts/lib/region-mappings.sh"

region_mappings_load || exit 1

files=("$@")
if [ "${#files[@]}" -eq 0 ]; then
	for f in "$ROOT"/scripts/*.sh; do
		case "$f" in
		*_test.sh) ;;
		*) files+=("$f") ;;
		esac
	done
	files+=("$ROOT/Makefile")
fi

region='[a-z]{2}(-gov)?-[a-z]+-[0-9]+'
quoted="[\"']?${region}[\"']?"
sp='[[:space:]]*'
pattern="\\[${sp}${quoted}${sp}\\]${sp}=|^${sp}${quoted}(${sp}[|]${sp}${quoted})*${sp}\\)"
status=0
for f in "${files[@]}"; do
	shown="${f#"$ROOT"/}"
	if [ ! -f "$f" ] || [ ! -r "$f" ]; then
		echo "ERROR: $shown: cannot read file" >&2
		status=1
		continue
	fi
	rc=0
	hits="$(grep -nE "$pattern" "$f")" || rc=$?
	if [ "$rc" -gt 1 ]; then
		echo "ERROR: $shown: grep failed (exit $rc)" >&2
		status=1
	elif [ "$rc" -eq 0 ]; then
		while IFS= read -r hit; do
			echo "ERROR: $shown:${hit%%:*}: region table entry (read internal/pricing/regions.yaml through scripts/lib/region-mappings.sh): ${hit#*:}" >&2
		done <<<"$hits"
		status=1
	fi
done

if [ "$status" -ne 0 ]; then
	exit 1
fi
echo "OK: no script carries its own region table"
