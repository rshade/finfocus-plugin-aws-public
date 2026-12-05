#!/bin/bash
# Tests scripts/verify-region-binaries.sh against a fake GoReleaser dist
# directory. Binaries are sparse files, so nothing is compiled and the test
# uses almost no disk.

set -euo pipefail

ROOT="$(git rev-parse --show-toplevel)"
SCRIPT="$ROOT/scripts/verify-region-binaries.sh"

TEST_DIR="$(mktemp -d)"
trap 'rm -rf "$TEST_DIR"' EXIT

failures=0
pass() { echo "PASS: $1"; }
fail() {
	echo "FAIL: $1" >&2
	failures=$((failures + 1))
}

TARGETS=(linux_amd64_v1 linux_arm64_v8.0 darwin_amd64_v1 darwin_arm64_v8.0 windows_amd64_v1 windows_arm64_v8.0)

# sparse <file> <bytes> sets a file's size without writing data. dd works on
# Linux and macOS; macOS has no truncate.
sparse() {
	dd if=/dev/null of="$1" bs=1 count=0 seek="$2" 2>/dev/null
}

# make_dist <dir> <region> <bytes> writes one binary per target, named the way
# GoReleaser names them, with .exe on Windows.
make_dist() {
	local dir="$1" region="$2" size="$3" target ext
	for target in "${TARGETS[@]}"; do
		ext=""
		[[ "$target" == windows* ]] && ext=".exe"
		mkdir -p "$dir/${region}_${target}"
		sparse "$dir/${region}_${target}/finfocus-plugin-aws-public-${region}${ext}" "$size"
	done
	echo '{}' >"$dir/artifacts.json"
}

# expect <name> <want-exit> <dir> <region> [VAR=value ...]
# The script runs through bash, so the test does not depend on the file mode
# git records (core.fileMode is false in this repository).
expect() {
	local name="$1" want="$2" dir="$3" region="$4" got=0
	shift 4
	env "$@" bash "$SCRIPT" "$dir" "$region" >/dev/null 2>&1 || got=$?
	if [ "$got" -eq "$want" ]; then
		pass "$name"
	else
		fail "$name: exit $got, want $want"
	fi
}

dist="$TEST_DIR/ok"
make_dist "$dist" us-east-1 250000000
expect "six binaries above the floor pass" 0 "$dist" us-east-1

dist="$TEST_DIR/small"
make_dist "$dist" us-east-1 250000000
sparse "$dist/us-east-1_windows_arm64_v8.0/finfocus-plugin-aws-public-us-east-1.exe" 5000000
expect "a fallback-sized binary fails" 1 "$dist" us-east-1

dist="$TEST_DIR/missing"
make_dist "$dist" us-east-1 250000000
rm "$dist/us-east-1_darwin_arm64_v8.0/finfocus-plugin-aws-public-us-east-1"
expect "a missing target fails" 1 "$dist" us-east-1

dist="$TEST_DIR/other-region"
make_dist "$dist" us-west-2 250000000
expect "another region's binaries do not count" 1 "$dist" us-east-1

dist="$TEST_DIR/extra"
make_dist "$dist" us-east-1 250000000
sparse "$dist/us-east-1_linux_amd64_v1/finfocus-plugin-aws-public-us-east-1-copy" 250000000
expect "a file that only starts with the binary name is not counted" 0 "$dist" us-east-1

dist="$TEST_DIR/floor"
make_dist "$dist" us-east-1 100000000
expect "a binary exactly at the floor passes" 0 "$dist" us-east-1
sparse "$dist/us-east-1_linux_amd64_v1/finfocus-plugin-aws-public-us-east-1" 99999999
expect "a binary one byte under the floor fails" 1 "$dist" us-east-1

dist="$TEST_DIR/overrides"
make_dist "$dist" us-east-1 5000000
expect "MIN_BINARY_SIZE overrides the floor" 0 "$dist" us-east-1 MIN_BINARY_SIZE=1000000
expect "a non-numeric MIN_BINARY_SIZE is a usage error" 2 "$dist" us-east-1 MIN_BINARY_SIZE=100MB
expect "a non-numeric EXPECTED_TARGETS is a usage error" 2 "$dist" us-east-1 EXPECTED_TARGETS=six
expect "EXPECTED_TARGETS=0 is a usage error" 2 "$dist" us-east-1 EXPECTED_TARGETS=0

# A stat that rejects GNU -c, as macOS stat does, so the -f%z fallback runs.
bsd_bin="$TEST_DIR/bsd-bin"
mkdir -p "$bsd_bin"
cat >"$bsd_bin/stat" <<'EOF'
#!/bin/bash
if [ "$1" = "-f%z" ]; then
	wc -c <"$2" | tr -d ' '
	exit 0
fi
echo "stat: illegal option -- ${1#-}" >&2
exit 1
EOF
chmod +x "$bsd_bin/stat"
expect "BSD stat: six binaries above the floor pass" 0 "$TEST_DIR/ok" us-east-1 PATH="$bsd_bin:$PATH"
expect "BSD stat: a fallback-sized binary fails" 1 "$TEST_DIR/small" us-east-1 PATH="$bsd_bin:$PATH"

expect "a missing dist directory fails" 1 "$TEST_DIR/nowhere" us-east-1
expect "missing arguments are a usage error" 2 "" ""

if [ "$failures" -gt 0 ]; then
	echo "$failures verify-region-binaries test(s) failed" >&2
	exit 1
fi
