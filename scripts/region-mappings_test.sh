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

# docker_fixture copies docker/ to $TEST_DIR/$1 and prints the path.
docker_fixture() {
	mkdir -p "$TEST_DIR/$1"
	cp docker/Dockerfile docker/entrypoint.sh docker/healthcheck.sh "$TEST_DIR/$1/"
	echo "$TEST_DIR/$1"
}

# expect_docker_rejected runs the verifier on the docker fixture $1 and wants a
# failure whose output contains $2.
expect_docker_rejected() {
	local name="$1" want="$2" out
	if out="$(DOCKER_DIR="$TEST_DIR/$name" bash ./scripts/verify-region-mappings.sh 2>&1)"; then
		fail "verify-region-mappings.sh accepted docker fixture $name"
	elif grep -qF -- "$want" <<<"$out"; then
		pass "verify-region-mappings.sh rejects docker fixture $name"
	else
		fail "verify-region-mappings.sh failed docker fixture $name without \"$want\": $out"
	fi
}

if out="$(DOCKER_DIR="$(docker_fixture docker-ok)" bash ./scripts/verify-region-mappings.sh 2>&1)"; then
	pass "verify-region-mappings.sh accepts an unmodified docker fixture"
else
	fail "verify-region-mappings.sh rejected an unmodified docker fixture: $out"
fi

d="$(docker_fixture docker-entrypoint-missing-region)"
sed -i 's/ "sa-east-1"//' "$d/entrypoint.sh"
expect_docker_rejected docker-entrypoint-missing-region "sa-east-1"

d="$(docker_fixture docker-entrypoint-extra-region)"
sed -i 's/^declare -a regions=(/&"xx-nowhere-1" /' "$d/entrypoint.sh"
expect_docker_rejected docker-entrypoint-extra-region "xx-nowhere-1"

d="$(docker_fixture docker-entrypoint-duplicate-port)"
sed -i '/^declare -a ports=/s/8002/8001/' "$d/entrypoint.sh"
expect_docker_rejected docker-entrypoint-duplicate-port "8001"

d="$(docker_fixture docker-entrypoint-port-count)"
sed -i '/^declare -a ports=/s/ 8009//' "$d/entrypoint.sh"
expect_docker_rejected docker-entrypoint-port-count "ports"

d="$(docker_fixture docker-dockerfile-regions)"
sed -i '/^ENV REGIONS=/s/ ca-central-1//' "$d/Dockerfile"
expect_docker_rejected docker-dockerfile-regions "ca-central-1"

d="$(docker_fixture docker-dockerfile-loop)"
sed -i '/for region in us-east-1/s/ eu-west-1//' "$d/Dockerfile"
expect_docker_rejected docker-dockerfile-loop "eu-west-1"

d="$(docker_fixture docker-healthcheck-port)"
sed -i '/^declare -a ports=/s/ 8003//' "$d/healthcheck.sh"
expect_docker_rejected docker-healthcheck-port "8003"

d="$(docker_fixture docker-expose-port)"
sed -i '/^EXPOSE/s/ 8004//' "$d/Dockerfile"
expect_docker_rejected docker-expose-port "8004"

if [ "$failures" -gt 0 ]; then
	echo "$failures check(s) failed" >&2
	exit 1
fi
echo "All region mapping checks passed"
