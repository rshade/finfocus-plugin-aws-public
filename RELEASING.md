# Releasing finfocus-plugin-aws-public

This document describes the release process for the FinFocus AWS Public Plugin.

## Overview

Releases are automated using:

- **release-please** - Manages versions and changelogs
- **GoReleaser** - Builds multi-region binaries
- **GitHub Actions** - Orchestrates the release workflow

## Release Process

### 1. Develop and Merge Features

All development happens on feature branches following conventional commit messages:

- `feat: add new feature` - Minor version bump
- `fix: resolve bug` - Patch version bump
- `feat!: breaking change` or `BREAKING CHANGE:` in footer - Major version bump
- `docs:`, `chore:`, `test:` - No version bump (excluded from changelog)

### 2. Release-Please Creates Release PR

When commits are pushed to `main`, the release-please workflow automatically:

1. Analyzes commits since last release
2. Determines version bump (major/minor/patch)
3. Creates or updates a release PR with:
   - Updated version in relevant files
   - Generated CHANGELOG.md with conventional commit sections
   - Title: `chore: release vX.Y.Z`

**Example Release PR**:

```yaml
Title: chore: release v1.2.0

Changes:
- Updated version to 1.2.0
- Updated CHANGELOG.md with new features

Commits included:
- feat: add support for io2 EBS volumes
- fix: handle missing region tag gracefully
- docs: improve README examples
```

### 3. Review and Merge Release PR

**Pre-Release Checklist**:

- [ ] Review CHANGELOG.md for accuracy
- [ ] Verify version bump is correct (major/minor/patch)
- [ ] Ensure all CI checks pass (tests, lint, build)
- [ ] Confirm no breaking changes without major version bump
- [ ] Review commits included in the release

**To Merge**:

```bash
# Via GitHub UI: Merge the release PR
# Or via CLI:
gh pr merge <PR_NUMBER> --squash
```

### 4. Automated Release Workflow

When the release PR is merged, release-please automatically:

1. **Creates Git Tag**: `vX.Y.Z`
2. **Triggers GoReleaser Workflow**: `.github/workflows/release.yml`

The workflow then:

1. Reads the region list from `internal/pricing/regions.yaml`
2. Builds each region in its own job, in parallel: that region's pricing,
   then `finfocus-plugin-aws-public-<region>` for Linux, Darwin, and
   Windows on amd64 and arm64
3. Builds the multi-region router (`finfocus-plugin-aws-public`) for the
   same six targets
4. Once every region and the router have built, uploads every archive and
   `checksums.txt` to the release in one step

**Total assets**: regions × 6 + 6 router archives, plus `checksums.txt`
(67 for 10 regions)

### 5. Verify Release

After the release workflow completes:

```bash
# Check GitHub Releases page
gh release list

# Download and test a binary
gh release download vX.Y.Z --pattern '*_Linux_x86_64_us-east-1.tar.gz'
tar -xzf finfocus-plugin-aws-public_X.Y.Z_Linux_x86_64_us-east-1.tar.gz
./finfocus-plugin-aws-public-us-east-1
# Should output: PORT=<port>
```

**Post-Release Checklist**:

- [ ] Verify GitHub Release has every archive plus `checksums.txt` (67 for 10 regions)
- [ ] Download and smoke test at least one binary per OS
- [ ] Confirm checksums.txt is present
- [ ] Verify CHANGELOG.md is updated on main branch
- [ ] Test installation instructions in README.md

## Manual Release (Emergency)

If automated release fails, you can create a manual release:

### Option 1: Retry GitHub Actions Workflow

Prefer rerunning the failed jobs. The rerun rebuilds only the failed
region, then publishes, reusing the other jobs' archives, which are kept
for three days. A rerun keeps the `release` event, so `docker-publish.yml`
still publishes the Docker image afterwards:

```bash
gh run rerun <run-id> --failed
```

After three days, or to start over, dispatch the workflow for the tag. A
dispatched run is a `workflow_dispatch` event, which `docker-publish.yml`
skips, so publish the image yourself once the release run succeeds:

```bash
gh workflow run release.yml -f tag=vX.Y.Z
gh workflow run docker-publish.yml -f tag=vX.Y.Z
```

To check a build without uploading anything:

```bash
gh workflow run release.yml -f tag=vX.Y.Z -f dry_run=true
```

### Option 2: Local Release

The same scripts the workflow runs, one region at a time. Each region
needs a few GB of disk; `release-region.sh` clears the Go build cache when
it finishes.

```bash
# Ensure you're on the correct tag
git checkout vX.Y.Z
make generate-carbon-data

# Each region generates its own pricing and adds 6 archives to dist/
for region in $(go -C tools/parse-regions run . -config ../../internal/pricing/regions.yaml -field name); do
  bash ./scripts/release-region.sh "$region"
done
bash ./scripts/release-router.sh
bash ./scripts/verify-release-binaries.sh dist/

# No ./ prefix: the router verifies these names (#351)
(cd dist && sha256sum -- *.tar.gz *.zip > checksums.txt)
gh release upload vX.Y.Z dist/*.tar.gz dist/*.zip dist/checksums.txt --clobber
```

### Option 3: Manual Tag Creation

If release-please fails to create a tag:

```bash
# Manually create and push tag
git tag -a vX.Y.Z -m "Release vX.Y.Z"
git push origin vX.Y.Z

# Creating the release triggers the release workflow (a tag push alone does not)
gh release create vX.Y.Z --generate-notes
```

## Version Strategy

We follow [Semantic Versioning 2.0.0](https://semver.org/):

- **Major (X.0.0)**: Breaking changes (incompatible API changes)
- **Minor (0.X.0)**: New features (backwards-compatible functionality)
- **Patch (0.0.X)**: Bug fixes (backwards-compatible fixes)

**Examples**:

- `feat: add RDS cost estimation` → v1.1.0 (minor)
- `fix: correct EBS gp3 pricing` → v1.0.1 (patch)
- `feat!: change ResourceDescriptor format` → v2.0.0 (major)

## Pre-Release Versions

For testing releases before general availability:

```bash
# Create a pre-release tag manually
git tag -a v1.2.0-rc.1 -m "Release candidate 1 for v1.2.0"
git push origin v1.2.0-rc.1

# GoReleaser will mark it as pre-release in GitHub
```

## Hotfix Process

For critical bugs in production:

1. Create hotfix branch from tag: `git checkout -b hotfix/v1.2.1 v1.2.0`
2. Fix the bug with commit: `fix: resolve critical issue`
3. Open PR to main
4. Merge PR (release-please creates patch release)

## Configuration Files

### `.release-please-manifest.json`

Tracks current version:

```json
{
  ".": "1.2.0"
}
```

### `release-please-config.json`

Configures release-please behavior:

- Release type: `go`
- Changelog sections: Features, Bug Fixes, Documentation
- Hidden sections: Chore, Test commits

### `.goreleaser.yaml`

Configures binary builds:

- 3 build configurations (one per region)
- Build tags for region-specific pricing
- Archive formats: tar.gz (Linux/Darwin), zip (Windows)
- Before hook: Generate pricing data

## Troubleshooting

### Release-Please PR Not Created

**Cause**: No releasable commits since last version

**Solution**: Ensure commits use conventional format (`feat:`, `fix:`, etc.)

```bash
# Check commits since last release
git log v1.2.0..HEAD --oneline

# Must contain at least one feat/fix commit
```

### GoReleaser Build Fails

**Cause**: Missing pricing data or build errors

**Check**:

```bash
# Generate one region's pricing and build its six targets, as CI does
make generate-carbon-data
bash ./scripts/build-region.sh us-east-1 --snapshot
bash ./scripts/verify-region-binaries.sh dist us-east-1
```

### Binary Missing from Release

**Cause**: GoReleaser configuration issue

**Solution**:

```bash
# Validate .goreleaser.yaml
goreleaser check

# Test snapshot build locally
goreleaser build --snapshot --clean
ls -la dist/
```

### Release Workflow Permissions Error

**Cause**: Missing GITHUB_TOKEN permissions

**Solution**: Ensure workflow has `contents: write` permission in `.github/workflows/release.yml`

## Pricing Data

The `tools/generate-pricing` tool fetches real pricing data from the AWS Price List API:

- No AWS credentials required - uses public pricing endpoint
- Data is fetched during build via GoReleaser before hook
- Each region binary embeds its own pricing data

## Support

For issues with releases:

- Check [GitHub Actions workflows](../../actions)
- Review [release-please documentation](https://github.com/google-github-actions/release-please-action)
- See [GoReleaser documentation](https://goreleaser.com/intro/)
- Open issue in repository
