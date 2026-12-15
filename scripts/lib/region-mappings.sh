# shellcheck shell=bash
# Region names and Go build tags for the shell scripts (#287).
#
# internal/pricing/regions.yaml is the only list of regions. This library reads
# it through tools/parse-regions, so a region added there is known to every
# script without another edit. Source it; do not run it:
#
#   source "$(dirname "${BASH_SOURCE[0]}")/lib/region-mappings.sh"
#   region_mappings_load || exit 1
#   tag="$(region_build_tag us-east-1)"   # region_use1
#   region_names                          # one region name per line
#
# REGIONS_YAML overrides the file read (tests use it for fixtures).
#
# Call region_mappings_load in the calling shell first: it reports a broken or
# missing regions.yaml as such, instead of every region looking unknown, and
# the lookups below then reuse its result instead of running the parser again.
# It uses no associative arrays, so it also runs under the bash 3.2 on macOS.

_RM_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
_RM_CSV=""

region_mappings_load() {
	[ -n "$_RM_CSV" ] && return 0

	local config="${REGIONS_YAML:-$_RM_ROOT/internal/pricing/regions.yaml}"
	case "$config" in
	/*) ;;
	*) config="$PWD/$config" ;;
	esac

	local csv
	if ! csv="$(cd "$_RM_ROOT/tools/parse-regions" && go run . -config "$config" -format csv)"; then
		echo "ERROR: cannot read regions from $config" >&2
		return 1
	fi

	if [ -z "$csv" ]; then
		echo "ERROR: no regions in $config" >&2
		return 1
	fi

	local id name tag extra
	while IFS=, read -r id name tag extra; do
		if [ -z "$id" ] || [ -z "$name" ] || [ -z "$tag" ] || [ -n "$extra" ]; then
			echo "ERROR: $config: malformed region entry: $id,$name,$tag${extra:+,$extra}" >&2
			return 1
		fi
		if [ "$tag" != "region_$id" ]; then
			echo "ERROR: $config: region $name has tag $tag, want region_$id" >&2
			return 1
		fi
	done <<<"$csv"

	_RM_CSV="$csv"
}

# region_build_tag prints the Go build tag for region name $1 (region_use1 for
# us-east-1). It prints nothing and returns 1 for a region not in regions.yaml.
region_build_tag() {
	region_mappings_load || return 1
	local id name tag
	while IFS=, read -r id name tag; do
		if [ "$name" = "$1" ]; then
			echo "$tag"
			return 0
		fi
	done <<<"$_RM_CSV"
	return 1
}

# region_names prints every region name in regions.yaml, one per line, in file
# order.
region_names() {
	region_mappings_load || return 1
	local id name tag
	while IFS=, read -r id name tag; do
		echo "$name"
	done <<<"$_RM_CSV"
}
