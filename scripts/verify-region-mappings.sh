#!/usr/bin/env bash
# Fails when a script or the Makefile carries its own region table (#287).
#
# internal/pricing/regions.yaml is the only list of regions; scripts read it
# through scripts/lib/region-mappings.sh. This check rejects an associative
# array entry or a case arm keyed by a region name, and loads regions.yaml to
# apply the region_<id> tag rule.
#
# It also checks that the Docker image serves exactly the regions in
# regions.yaml: the entrypoint regions, the Dockerfile REGIONS and verification
# loop must each equal that set, the entrypoint ports must be unique and as many
# as its regions, and the healthcheck ports and EXPOSE must cover every
# entrypoint port. The lists are read with grep and sed, because this check, not
# the image, parses them.
#
# Usage: verify-region-mappings.sh [FILE...]
#   With no FILE, checks scripts/*.sh (not lib/, not *_test.sh) and the
#   Makefile. A FILE named on the command line is always checked.
#   DOCKER_DIR overrides the directory holding the Dockerfile, entrypoint.sh and
#   healthcheck.sh (tests use it for fixtures).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=lib/region-mappings.sh
source "$ROOT/scripts/lib/region-mappings.sh"

region_mappings_load || exit 1

DOCKER_DIR="${DOCKER_DIR:-$ROOT/docker}"

shown_path() {
	echo "${1#"$ROOT"/}"
}

# check_script_tables reports every file in "$@" that carries its own region
# table, and prints nothing on success. It returns 1 on any finding.
check_script_tables() {
	local region='[a-z]{2}(-gov)?-[a-z]+-[0-9]+'
	local quoted="[\"']?${region}[\"']?"
	local sp='[[:space:]]*'
	local pattern="\\[${sp}${quoted}${sp}\\]${sp}=|^${sp}${quoted}(${sp}[|]${sp}${quoted})*${sp}\\)"
	local status=0 f shown rc hits hit
	for f in "$@"; do
		shown="$(shown_path "$f")"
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
	return "$status"
}

# sorted_words prints each whitespace-separated word of stdin on its own line,
# without quotes, in sorted order.
sorted_words() {
	tr -d '"' | tr -s '[:space:]' '\n' | grep -v '^$' | sort || true
}

# bash_array_values prints the values of "declare -a NAME=(...)" in FILE in file
# order, one per line, and fails when the array is missing.
bash_array_values() {
	local file="$1" name="$2" line
	line="$(grep -E "^declare -a ${name}=\(" "$file")" || return 1
	line="${line#*\(}"
	line="${line%\)*}"
	tr -d '"' <<<"$line" | tr -s '[:space:]' '\n' | grep -v '^$' || true
}

# dockerfile_words prints the words after the first line of FILE that matches
# the extended regex PATTERN (the match itself, up to and including PREFIX_RE, is
# dropped), one per line.
dockerfile_words() {
	local file="$1" pattern="$2" prefix_re="$3" line
	line="$(grep -m1 -E "$pattern" "$file")" || return 1
	sed -E "s/^.*${prefix_re}//; s/[\\;].*$//" <<<"$line" | tr -d '"' | tr -s '[:space:]' '\n' | grep -v '^$' || true
}

# compare_sets reports each element of EXPECTED (one per line) missing from
# ACTUAL, and each element of ACTUAL not in EXPECTED. LABEL names the list.
compare_sets() {
	local label="$1" expected="$2" actual="$3" status=0 item
	while IFS= read -r item; do
		[ -n "$item" ] || continue
		echo "ERROR: $label: missing $item" >&2
		status=1
	done < <(comm -23 <(sorted_words <<<"$expected") <(sorted_words <<<"$actual"))
	while IFS= read -r item; do
		[ -n "$item" ] || continue
		echo "ERROR: $label: unexpected $item (not in internal/pricing/regions.yaml)" >&2
		status=1
	done < <(comm -13 <(sorted_words <<<"$expected") <(sorted_words <<<"$actual"))
	return "$status"
}

# check_docker verifies the Docker files against regions.yaml.
check_docker() {
	local entrypoint="$DOCKER_DIR/entrypoint.sh"
	local dockerfile="$DOCKER_DIR/Dockerfile"
	local healthcheck="$DOCKER_DIR/healthcheck.sh"
	local status=0 f
	for f in "$entrypoint" "$dockerfile" "$healthcheck"; do
		if [ ! -r "$f" ]; then
			echo "ERROR: $(shown_path "$f"): cannot read file" >&2
			return 1
		fi
	done

	local want regions ports
	want="$(region_names)"

	if ! regions="$(bash_array_values "$entrypoint" regions)"; then
		echo "ERROR: $(shown_path "$entrypoint"): no 'declare -a regions=(...)' line" >&2
		status=1
	else
		compare_sets "$(shown_path "$entrypoint") regions" "$want" "$regions" || status=1
	fi

	local list
	if ! list="$(dockerfile_words "$dockerfile" '^ENV REGIONS=' '^ENV REGIONS=')"; then
		echo "ERROR: $(shown_path "$dockerfile"): no 'ENV REGIONS=' line" >&2
		status=1
	else
		compare_sets "$(shown_path "$dockerfile") REGIONS" "$want" "$list" || status=1
	fi
	if ! list="$(dockerfile_words "$dockerfile" 'for region in [a-z]' 'for region in ')"; then
		echo "ERROR: $(shown_path "$dockerfile"): no region verification loop ('for region in <names>')" >&2
		status=1
	else
		compare_sets "$(shown_path "$dockerfile") verification loop" "$want" "$list" || status=1
	fi

	if ! ports="$(bash_array_values "$entrypoint" ports)"; then
		echo "ERROR: $(shown_path "$entrypoint"): no 'declare -a ports=(...)' line" >&2
		return 1
	fi
	local dups
	dups="$(sort <<<"$ports" | uniq -d)"
	if [ -n "$dups" ]; then
		while IFS= read -r item; do
			echo "ERROR: $(shown_path "$entrypoint") ports: duplicate port $item" >&2
		done <<<"$dups"
		status=1
	fi
	local n_regions n_ports
	n_regions="$(grep -c . <<<"$regions" || true)"
	n_ports="$(grep -c . <<<"$ports" || true)"
	if [ "$n_regions" -ne "$n_ports" ]; then
		echo "ERROR: $(shown_path "$entrypoint"): $n_ports ports for $n_regions regions" >&2
		status=1
	fi

	if ! list="$(bash_array_values "$healthcheck" ports)"; then
		echo "ERROR: $(shown_path "$healthcheck"): no 'declare -a ports=(...)' line" >&2
		status=1
	else
		require_ports "$(shown_path "$healthcheck") ports" "$ports" "$list" || status=1
	fi
	if ! list="$(dockerfile_words "$dockerfile" '^EXPOSE ' '^EXPOSE ')"; then
		echo "ERROR: $(shown_path "$dockerfile"): no EXPOSE line" >&2
		status=1
	else
		require_ports "$(shown_path "$dockerfile") EXPOSE" "$ports" "$list" || status=1
	fi
	return "$status"
}

# require_ports reports each port in REQUIRED (one per line) absent from
# ACTUAL. Extra ports in ACTUAL, such as the metrics port, are allowed.
require_ports() {
	local label="$1" required="$2" actual="$3" status=0 port
	while IFS= read -r port; do
		[ -n "$port" ] || continue
		if ! grep -qxF "$port" <<<"$actual"; then
			echo "ERROR: $label: missing port $port" >&2
			status=1
		fi
	done <<<"$required"
	return "$status"
}

main() {
	local files=("$@") f
	if [ "${#files[@]}" -eq 0 ]; then
		for f in "$ROOT"/scripts/*.sh; do
			case "$f" in
			*_test.sh) ;;
			*) files+=("$f") ;;
			esac
		done
		files+=("$ROOT/Makefile")
	fi

	local status=0
	check_script_tables "${files[@]}" || status=1
	check_docker || status=1
	if [ "$status" -ne 0 ]; then
		exit 1
	fi
	echo "OK: no script carries its own region table; Docker files match regions.yaml"
}

main "$@"
