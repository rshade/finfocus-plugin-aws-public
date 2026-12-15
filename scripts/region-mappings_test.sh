#!/bin/bash
# Tests that the region scripts read region names and build tags only from
# internal/pricing/regions.yaml, through scripts/lib/region-mappings.sh (#287).
# REGIONS_YAML points the library at a fixture, so a region added there is
# resolved without editing any script. Nothing is built: the build and release
# scripts are only run with regions they reject before their first make call.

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

if ! expected="$(cd tools/parse-regions && go run . -config ../../internal/pricing/regions.yaml -format csv)"; then
	fail "parse-regions could not read internal/pricing/regions.yaml"
	expected=""
elif [ -z "$expected" ]; then
	fail "parse-regions printed no regions for internal/pricing/regions.yaml"
fi
if [ -n "$expected" ]; then
	while IFS=, read -r id name _; do
		if out="$(bash ./scripts/region-tag.sh "$name" 2>&1 </dev/null)" && [ "$out" = "$id" ]; then
			pass "region-tag.sh $name prints $id"
		else
			fail "region-tag.sh $name printed \"$out\", want $id"
		fi
	done <<<"$expected"
fi

if out="$(bash ./scripts/region-tag.sh xx-nowhere-1 2>&1)"; then
	fail "region-tag.sh xx-nowhere-1 succeeded: $out"
elif grep -q 'Unknown region: xx-nowhere-1' <<<"$out" && grep -q 'us-east-1' <<<"$out"; then
	pass "region-tag.sh xx-nowhere-1 fails and lists the supported regions"
else
	fail "region-tag.sh xx-nowhere-1 failed without the unknown-region message: $out"
fi

cat >"$TEST_DIR/extra.yaml" <<'EOF'
regions:
  - id: use1
    name: us-east-1
    tag: region_use1
  - id: euw3
    name: eu-west-3
    tag: region_euw3
EOF
if out="$(REGIONS_YAML="$TEST_DIR/extra.yaml" bash ./scripts/region-tag.sh eu-west-3 2>&1)" &&
	[ "$out" = "euw3" ]; then
	pass "a region added only to regions.yaml resolves"
else
	fail "region-tag.sh eu-west-3 with the fixture printed \"$out\", want euw3"
fi

cat >"$TEST_DIR/mismatch.yaml" <<'EOF'
regions:
  - id: use1
    name: us-east-1
    tag: region_usw2
EOF
if out="$(REGIONS_YAML="$TEST_DIR/mismatch.yaml" bash ./scripts/region-tag.sh us-east-1 2>&1)"; then
	fail "a tag that is not region_<id> was accepted: $out"
elif grep -q 'region_usw2' <<<"$out" && ! grep -q 'Unknown region' <<<"$out"; then
	pass "a tag that is not region_<id> is reported as a regions.yaml error"
else
	fail "a tag that is not region_<id> failed without naming it: $out"
fi

if out="$(REGIONS_YAML="$TEST_DIR/missing.yaml" bash ./scripts/region-tag.sh us-east-1 2>&1)"; then
	fail "a missing regions.yaml was accepted: $out"
elif grep -q 'missing.yaml' <<<"$out" && ! grep -q 'Unknown region' <<<"$out"; then
	pass "a missing regions.yaml is reported, not shown as an unknown region"
else
	fail "a missing regions.yaml failed without naming the file: $out"
fi

for script in build-region.sh release-region.sh; do
	if out="$(bash "./scripts/$script" xx-nowhere-1 2>&1)"; then
		fail "$script xx-nowhere-1 succeeded: $out"
	elif grep -q "Unknown region 'xx-nowhere-1'" <<<"$out" && ! grep -q 'Generating' <<<"$out"; then
		pass "$script xx-nowhere-1 stops before generating anything"
	else
		fail "$script xx-nowhere-1 failed without the unknown-region message: $out"
	fi
done

if out="$(bash ./scripts/verify-region-mappings.sh 2>&1)"; then
	pass "verify-region-mappings.sh passes on the repository"
else
	fail "verify-region-mappings.sh failed on the repository: $out"
fi

cat >"$TEST_DIR/hardcoded.sh" <<'EOF'
declare -A REGION_TAGS=(
    ["us-east-1"]="region_use1"
)
EOF
cat >"$TEST_DIR/case.sh" <<'EOF'
case "$1" in
    us-east-1)      echo "use1" ;;
esac
EOF
printf '%s\n' "declare -A T=([us-east-1]=x)" >"$TEST_DIR/bare-key.sh"
printf '%s\n' "declare -A T=(['us-east-1']=x)" >"$TEST_DIR/single-quoted.sh"
printf '%s\n' 'case x in' '  us-east-1|us-west-2) echo x ;;' 'esac' >"$TEST_DIR/alternation.sh"
printf '%s\n' 'case x in' '  "us-east-1") echo x ;;' 'esac' >"$TEST_DIR/quoted-arm.sh"
printf '%s\n' 'case x in' '  us-east-1 | us-west-2) echo x ;;' 'esac' >"$TEST_DIR/spaced-alternation.sh"
printf '%s\n' 'case x in' '  us-east-1 ) echo x ;;' 'esac' >"$TEST_DIR/spaced-paren.sh"
printf '%s\n' 'declare -A T=(' '  ["us-east-1"] = "region_use1"' ')' >"$TEST_DIR/spaced-key.sh"
for fixture in spaced-alternation.sh spaced-paren.sh spaced-key.sh hardcoded.sh case.sh bare-key.sh single-quoted.sh alternation.sh quoted-arm.sh; do
	if out="$(bash ./scripts/verify-region-mappings.sh "$TEST_DIR/$fixture" 2>&1)"; then
		fail "verify-region-mappings.sh accepted the mapping in $fixture"
	elif grep -q "$fixture" <<<"$out"; then
		pass "verify-region-mappings.sh rejects the mapping in $fixture"
	else
		fail "verify-region-mappings.sh failed without naming $fixture: $out"
	fi
done

if out="$(bash ./scripts/verify-region-mappings.sh "$TEST_DIR/nonexistent.sh" 2>&1)"; then
	fail "verify-region-mappings.sh accepted a nonexistent file"
elif grep -q "nonexistent.sh" <<<"$out"; then
	pass "verify-region-mappings.sh rejects a nonexistent file, naming it"
else
	fail "verify-region-mappings.sh failed without naming the nonexistent file: $out"
fi

if [ "$failures" -gt 0 ]; then
	echo "$failures check(s) failed" >&2
	exit 1
fi
echo "All region mapping checks passed"
