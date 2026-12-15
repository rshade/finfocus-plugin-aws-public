# Grid Emission Factor Updates

This document describes the process for updating regional grid emission factors
used in carbon footprint estimation.

## Overview

Grid emission factors represent the carbon intensity of electricity generation
in each AWS region, measured in **metric tons CO2e per kWh**. These values are
critical for accurate carbon estimation as they vary significantly by region:

| Region | Grid Factor | Description |
|--------|-------------|-------------|
| eu-north-1 | 0.000008 | Sweden - Very clean (hydroelectric) |
| sa-east-1 | 0.000074 | Brazil - Clean (hydroelectric) |
| us-east-1 | 0.000415755 | Virginia - Mixed grid |
| us-gov-east-1 | 0.000415755 | GovCloud US-East - SERC grid |
| us-gov-west-1 | 0.000350861 | GovCloud US-West - WECC grid |
| ap-south-1 | 0.000708 | Mumbai - Coal-heavy grid |

Regional variation can cause **88× differences** in carbon footprint for the
same workload.

## Update Frequency

**Recommendation: Update annually in Q1**

Grid emission factors should be updated yearly to reflect:

- Changes in power generation mix (more renewables, coal retirement)
- Updated data from authoritative sources
- New AWS regions

### Calendar Reminder

Add these reminders to your calendar:

- **January 15**: Check for CCF repository updates
- **January 31**: Run update tool and verify results
- **February 15**: Release updated plugin binaries

## Data Sources

### Primary: Cloud Carbon Footprint (CCF)

The [Cloud Carbon Footprint](https://www.cloudcarbonfootprint.org/) project
maintains a comprehensive dataset of grid emission factors.

**Repository:** [cloud-carbon-coefficients](https://github.com/cloud-carbon-footprint/cloud-carbon-coefficients)

**Data file:** `data/grid-emissions-factors-aws.csv`

### Secondary: EPA eGRID (US Regions Only)

For US regions, the EPA's [eGRID Power Profiler](https://www.epa.gov/egrid/power-profiler)
provides authoritative regional emission data.

## Update Process

### Step 1: Run the Update Tool

```bash
# Dry run to print the generated file without writing it
go run ./tools/update-grid-factors --dry-run

# Apply updates
go run ./tools/update-grid-factors --output ./internal/carbon/grid_factors.go
```

The tool reads the CSV at the commit pinned in `ccfGridFactorsURL`, so a newer
CCF dataset is taken by changing that SHA deliberately. A region must be in
`AWSRegionMapping` to be written, and every mapped region must have a row.

### Step 2: Validate the Updates

The tool validates the CSV and **fails closed**: on any problem it exits
non-zero and writes nothing. There is no fallback to built-in values, so an
offline or broken run leaves `grid_factors.go` untouched. It rejects:

- A fetch error, non-200 response, or missing or renamed CSV header (the factor
  column must be labeled `metric ton/kWh`)
- A factor that is not a number, or is outside the range above 0 and up to 2.0
  metric tons CO2e/kWh
- A duplicate row for a region, or a region the tool maps that has no row
- Region or NERC region text outside a conservative character set, because it
  is written into the generated file

Additionally, run the validation tests:

```bash
go test ./internal/carbon/... -run "TestGrid"
```

### Step 3: Review Changes

Review the diff to ensure:

1. No regions were accidentally removed
2. Values changed in the expected direction (generally decreasing as grids clean up)
3. New regions were added if AWS launched any

```bash
git diff internal/carbon/grid_factors.go
```

### Step 4: Test Carbon Estimates

Run full tests to ensure carbon estimates are still reasonable:

```bash
make test
```

### Step 5: Update Data Vintage

The tool writes the data vintage comment from the current year:

```go
// Data vintage: 2026 (update annually using: go run ./tools/update-grid-factors)
```

Check that it names the year of the update.

### Step 6: Commit and Release

```bash
git add internal/carbon/grid_factors.go
git commit -m "chore: update grid emission factors for 2025"
```

## Validation Rules

Grid factors are validated against these constraints:

| Constraint | Value | Reason |
|------------|-------|--------|
| Minimum | 0.0 | No grid has negative emissions |
| Maximum | 2.0 | No grid exceeds 2 metric tons CO2e/kWh |
| Sweden (eu-north-1) | < 0.0001 | Historically very clean |
| India (ap-south-1) | > 0.0005 | Historically coal-heavy |

## Manual Updates

If the automatic tool fails, you can manually update `internal/carbon/grid_factors.go`:

```go
var GridEmissionFactors = map[string]float64{
    "us-east-1":      0.000415755, // Virginia (SERC)
    "us-east-2":      0.000440187, // Ohio (RFC)
    // ... other regions
}
```

Ensure you:

1. Use metric tons CO2e per kWh (not kg or grams)
2. Include a comment with the location name
3. Update the data vintage comment

## Troubleshooting

### Tool Cannot Fetch Data

If the CCF repository is unavailable, the tool exits with an error and leaves
the file unchanged. Then:

1. Check the network and that the commit pinned in `ccfGridFactorsURL`
   (`tools/update-grid-factors/main.go`) still exists in
   `https://github.com/cloud-carbon-footprint/cloud-carbon-coefficients`
2. Retry later, or edit the file manually as described above

### Validation Fails

If the tool rejects the CSV, read the error, which names the region or field:

1. Check if a region has an unusually high value (possible data error)
2. Verify units are in metric tons (not kg or grams)
3. Check for typos in region names

### New AWS Region Not Listed

For new AWS regions:

1. Check CCF repository for the new region
2. If not available, use the closest geographic region as a proxy
3. Add a `// estimated` comment for transparency

## References

- [CCF Methodology](https://www.cloudcarbonfootprint.org/docs/methodology)
- [AWS Sustainability](https://aws.amazon.com/sustainability/)
- [EPA eGRID](https://www.epa.gov/egrid)
- [IEA Emission Factors](https://www.iea.org/data-and-statistics/data-tools/emissions-factors)
