# AWS Region Management

This document provides information about managing AWS regions in the finfocus-plugin-aws-public project.

## Overview

The plugin supports multiple AWS regions through a centralized configuration system. Each region has its own binary with embedded pricing data.

## Architecture

### Region Configuration

All region information is centralized in `internal/pricing/regions.yaml`:

```yaml
regions:
  - id: use1
    name: us-east-1
    tag: region_use1
  - id: usw2
    name: us-west-2
    tag: region_usw2
  # ... more regions
```

### Generated Files

For each region, the following files are automatically generated:

#### Embed Files (`internal/pricing/embed_{id}.go`)

```go
//go:build region_{id}

package pricing

import _ "embed"

//go:embed data/aws_pricing_{name}.json
var rawPricingJSON []byte
```

#### GoReleaser Configuration (`.goreleaser.yaml`)

Contains build blocks for all regions with appropriate build tags and settings.

## Adding New Regions

### Step-by-Step Process

1. **Update regions.yaml**

   ```bash
   # Edit internal/pricing/regions.yaml
   vim internal/pricing/regions.yaml
   ```

   Add the new region:

   ```yaml
   regions:
     - id: euw3      # Short identifier (must be unique)
       name: eu-west-3  # Full AWS region name
       tag: region_euw3 # Build tag (must follow pattern)
   ```

   The build scripts read this file, so no script needs the new region.

2. **Generate Configuration Files**

   ```bash
   # Generate embed files
   make generate-embeds

   # Generate GoReleaser configuration
   make generate-goreleaser

   # Verify all configurations
   make verify-regions
   ```

3. **Test the New Region**

   ```bash
   # Build the specific region
   make build-region REGION=eu-west-3

   # Test with sample requests
   ./finfocus-plugin-aws-public-eu-west-3
   ```

### Validation Rules

- **ID**: Must be unique, lowercase alphanumeric
- **Name**: Must be valid AWS region identifier
- **Tag**: Must follow `region_{id}` pattern
- **Pricing Data**: Must exist for the region

### GovCloud Regions

`us-gov-west-1` (`region_govw1`) and `us-gov-east-1` (`region_gove1`) are in
`regions.yaml` like any other region. AWS publishes smaller GovCloud price
lists, so the embedded-data size floors differ for these two tags:

- EC2 product count: at least 40,000 for every region
- RDS, EKS and S3 data size: 3MB, 300KB and 120KB in the GovCloud builds,
  against 4MB, 400KB and 200KB elsewhere
  (`internal/pricing/embed_floors_gov_test.go`)

The GovCloud embed files are not generated from the template, so a new
`raw*JSON` variable must be added to `embed_govw1.go` and `embed_gove1.go` by
hand.

## Build System

### Makefile Targets

- `make generate-embeds` - Generate embed files from regions.yaml
- `make generate-goreleaser` - Generate .goreleaser.yaml
- `make verify-regions` - Validate all region configurations
- `make build-region REGION=<name>` - Build specific region binary

### CI/CD Integration

The GitHub Actions workflows automatically run generation scripts:

- **test.yml**: Generates configs before running tests and builds
- **release.yml**: Generates configs before creating releases

### Region Builds in CI

`test.yml` builds each region in its own job, so the regions build in
parallel and each job has a runner's full disk:

1. The `Plan regions` job reads `regions.yaml` with `tools/parse-regions`
2. One `Build (<region>)` job per region generates that region's pricing,
   builds all six targets, and checks that no binary is fallback-sized
3. `Verify regions` runs `make verify-regions` with every region generated
4. The `Build` job passes only when every region job and `Verify regions`
   succeeded

Adding a region to `regions.yaml` adds its build job, with no edit to the
workflow. `scripts/build-region.sh` reads the region-to-tag mapping from
`regions.yaml` through `scripts/lib/region-mappings.sh`, so a new region
needs no script edit. `make verify-region-mappings` (part of `make lint`)
fails when a script or the Makefile carries its own region table.

### Region Builds in Releases

`release.yml` (the `GoReleaser` workflow) builds a release the same way.
Every build job checks out the release tag, so the region list and the
scripts are the ones of the release being built:

1. `Plan regions` reads `regions.yaml` with `tools/parse-regions`
2. One `Region (<region>)` job per region runs
   `scripts/release-region.sh`, checks the binaries with
   `scripts/verify-release-binaries.sh`, and uploads its six archives as
   the artifact `region-<region>`
3. `Router` runs `scripts/release-router.sh` and uploads the artifact
   `router`
4. `Publish` runs only when every region job and the router succeeded. It
   downloads the artifacts, requires `regions x 6 + 6` archives, writes
   `checksums.txt`, and uploads everything to the release in one step

A release gets all of its assets or none. When a region job fails, use
"Re-run failed jobs": it rebuilds only that region, then reruns `Publish`,
which reuses the other jobs' artifacts. The artifacts are kept for three
days, so rerun within that window, or rerun the whole workflow.

A `dry_run` dispatch builds and checks everything but uploads nothing to
the release. `Publish` keeps the asset list and `checksums.txt` as the
artifact `release-dry-run` instead:

```bash
gh workflow run release.yml -f tag=vX.Y.Z -f dry_run=true
```

## Verification

### Automated Checks

The `verify-regions` script performs comprehensive validation:

- ✅ regions.yaml exists and is valid
- ✅ All embed files exist with correct build tags
- ✅ All pricing data files exist
- ✅ GoReleaser config includes all regions

### Manual Testing

Test each region binary:

```bash
# Start the plugin
./finfocus-plugin-aws-public-us-east-1

# Test with gRPC calls (region should match)
# Requests for wrong regions return UNSUPPORTED_REGION errors
```

## Troubleshooting

### Common Issues

#### Missing embed file

```text
ERROR: Embed file missing: internal/pricing/embed_xyz.go
```

→ Run `make generate-embeds`

#### Build tag mismatch

```text
ERROR: Build tag mismatch in embed_xyz.go: expected 'region_xyz'
```

→ Check regions.yaml tag format

#### Pricing data missing

```text
ERROR: Pricing data missing: internal/pricing/data/aws_pricing_xyz.json
```

→ Run pricing data generation for that region

### Debug Commands

```bash
# Check current regions
cat internal/pricing/regions.yaml

# List generated embed files
ls internal/pricing/embed_*.go

# Check GoReleaser config
head -20 .goreleaser.yaml

# Validate configurations
make verify-regions
```

## File Structure

```text
internal/pricing/
├── regions.yaml           # Central region configuration
├── embed_*.go            # Generated embed files (one per region)
├── data/
│   └── aws_pricing_*.json # Pricing data files
└── types.go              # Shared types

tools/
├── generate-embeds/      # Embed file generator
└── generate-goreleaser/  # GoReleaser config generator

scripts/
├── verify-regions.sh     # Configuration validator
├── build-region.sh       # Single region builder
└── release-region.sh     # Single region releaser
```

## Performance Considerations

- **Binary Size**: Each region binary contains only its pricing data
- **Build Time**: Each region builds on its own runner, in parallel
- **Disk**: One region per runner keeps each build within one runner's disk

## Future Enhancements

- Automatic region detection from AWS APIs
- Region-specific feature flags
- Enhanced validation with AWS region metadata
