# Implementation Plan: Multi-AZ RDS Pricing

**Branch**: `039-rds-multi-az-pricing` | **Date**: 2026-12-28 | **Spec**: [spec.md](spec.md)
**Input**: `specs/039-rds-multi-az-pricing/spec.md` (issue #561)

## Summary

Index the price list's Multi-AZ instance and storage rows, make the deployment
option part of the RDS lookup, and pass `multiAz` to it from every RPC.

## Technical Context

**Language/Version**: Go 1.27+
**Primary Dependencies**: finfocus-spec v0.8.3 (`pluginsdk`, `pbc`), zerolog
**Storage**: N/A (in-memory indexes built from `//go:embed` price lists)
**Testing**: `go test`: parser fixtures, table tests with mock pricing clients,
region-tagged embedded-data tests
**Target Platform**: region binaries and the router
**Project Type**: single
**Performance Goals**: GetProjectedCost < 100ms; one key's variants are scanned
**Constraints**: no proto change, no price data filtering, no runtime network
**Scale/Scope**: about 2,000 more index entries in us-east-1

## Constitution Check

| Principle | Check | Result |
| --- | --- | --- |
| I. Simplicity | One boolean on existing types; no new lookup | Pass |
| II. Testing | Failing tests first, at parser, selection, and RPC level | Pass |
| III. Protocol | Existing fields and the existing unavailable path | Pass |
| IV. Performance | Same index, still a map lookup plus a short scan | Pass |
| V. Build | No embed or generator change | Pass |
| ROADMAP guardrails | Static On-Demand price list data only | Pass |

Post-design re-check: pass. No exceptions.

## Project Structure

```text
internal/pricing/
├── types.go                    # MultiAZ on the variant and query
├── client.go                   # parseRDSPricing, storage lookup
├── rds_instance.go             # selection, usage types, deployment and storage key helpers
└── *_test.go                   # parser, selection, embedded rates
internal/plugin/
├── rds_deployment.go           # multiAz parsing, label, billed vCPUs
├── projected.go                # estimateRDS
├── rds_projected_storage.go    # storage rate and billing detail
├── pricingspec.go              # rdsPricingSpec
├── recommendations.go          # rdsLookup
└── rds_multi_az_test.go        # RPC scenarios
README.md, CLAUDE.md, ROADMAP.md
```

**Structure Decision**: extend the RDS path in place. The deployment helpers get
a small file so that `projected.go` does not grow.
