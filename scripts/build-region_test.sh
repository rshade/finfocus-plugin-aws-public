#!/bin/bash
# Tests that make build-region and make build-all-regions resolve the region
# build tag, and stop instead of building the fallback pricing embed when no
# tag resolves (#515). Nothing is compiled: build-region runs with make -n, and
# build-all-regions runs against a go stub that records any build attempt.

set -euo pipefail

ROOT="$(git rev-parse --show-toplevel)"
cd "$ROOT"

TEST_DIR="$(mktemp -d)"
trap 'rm -rf "$TEST_DIR"' EXIT

failures=0
pass() { echo "PASS: $1"; }
fail() {
	echo "FAIL: $1" >&2
	failures=$((failures + 1))
}

mode="$(git ls-files -s scripts/region-tag.sh | cut -d' ' -f1)"
if [ "$mode" = "100755" ]; then
	pass "scripts/region-tag.sh is committed as executable"
else
	fail "scripts/region-tag.sh has mode $mode, want 100755"
fi

if out="$(make -n build-region REGION=us-east-1 2>&1)" &&
	grep -q -- '-tags region_use1 ' <<<"$out"; then
	pass "build-region REGION=us-east-1 uses -tags region_use1"
else
	fail "build-region REGION=us-east-1 did not use -tags region_use1: $out"
fi

if out="$(make -n build-region REGION=xx-nowhere-1 2>&1)"; then
	fail "build-region REGION=xx-nowhere-1 succeeded: $out"
elif grep -q 'no build tag for region "xx-nowhere-1"' <<<"$out"; then
	pass "build-region REGION=xx-nowhere-1 stops before go build"
else
	fail "build-region REGION=xx-nowhere-1 failed without the guard message: $out"
fi

REAL_GO="$(command -v go)"
mkdir -p "$TEST_DIR/bin"
cat >"$TEST_DIR/bin/go" <<EOF
#!/bin/bash
if [ "\${1:-}" = "build" ]; then
	echo "\$*" >>"$TEST_DIR/go-build.log"
	exit 0
fi
exec "$REAL_GO" "\$@"
EOF
chmod +x "$TEST_DIR/bin/go"

if out="$(PATH="$TEST_DIR/bin:$PATH" make build-all-regions REGIONS="xx-nowhere-1 us-east-1" 2>&1)"; then
	fail "build-all-regions with an unknown region succeeded: $out"
elif [ -s "$TEST_DIR/go-build.log" ]; then
	fail "build-all-regions ran go build before stopping: $(cat "$TEST_DIR/go-build.log")"
elif ! grep -q 'Unknown region: xx-nowhere-1' <<<"$out"; then
	fail "build-all-regions failed without the unknown-region message: $out"
else
	pass "build-all-regions stops at the unknown region before go build"
fi

if [ "$failures" -ne 0 ]; then
	echo "$failures test(s) failed" >&2
	exit 1
fi
echo "All build-region tests passed"
