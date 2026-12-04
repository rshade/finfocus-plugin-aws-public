# Implementation Plan: RDS and ElastiCache Extended Support Pricing

**Branch**: `001-extended-support-pricing` | **Date**: 2026-12-03 | **Spec**: [spec.md](spec.md)
**Input**: Feature specification from `specs/001-extended-support-pricing/spec.md` (issue #510)

## Summary

Index the RDS and ElastiCache extended-support rows that the parsers drop
today, and add the fee to `GetProjectedCost` when the resource says
`support_type=extended`. RDS bills per vCPU-hour by engine, engine major
version, and pricing year; ElastiCache bills per node hour by node type,
engine, and pricing year. The fee appears as `cost_breakdown.extended_support`
next to `compute` and `storage`. Untagged responses do not change, and the
support phase is never inferred. `GetActualCost` inherits the fee from the
shared estimators; `GetPricingSpec` for RDS gains an assumption line and the
engine resolution `GetProjectedCost` already uses.

## Technical Context

**Language/Version**: Go 1.27+
**Primary Dependencies**: finfocus-spec v0.7.13 (`pluginsdk`, `pbc`), zerolog
**Storage**: N/A (in-memory indexes built from `//go:embed` price lists)
**Testing**: `go test` (table tests, mock pricing clients, parser fixtures, region-tagged embedded-data tests)
**Target Platform**: Linux, macOS, Windows region binaries
**Project Type**: single
**Performance Goals**: GetProjectedCost < 100ms; two extra map lookups per tagged request
**Constraints**: air-gapped; no new embedded files; no proto change; no metadata keys standing in for spec fields
**Scale/Scope**: about 29 RDS and 146 ElastiCache rows per region; 2 services, 3 RPCs

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Check | Result |
| --- | --- | --- |
| I. Simplicity | Two small indexes in the existing parsers, one helper file per package. No new service path, no abstraction layer. | Pass |
| II. Testing | Parser fixtures (incl. the Aurora ACU collision), golden snapshots before the change, table tests for each scenario, SDK validator on every breakdown, one region-data test. No mocks of things we do not own. | Pass |
| III. Protocol | Proto-defined `cost_breakdown` only; `InvalidArgument` + `ERROR_CODE_INVALID_RESOURCE` for a bad year; no stdout; attributes not logged. | Pass |
| IV. Performance | Indexes built once under the existing `sync.Once`; O(1) lookups (at most a few prefix tries per version). Binary size unchanged (no new data). | Pass |
| V. Build | No embed changes, so `verify-embeds` is unaffected. `make lint`, `make test`, and the us-east-1 region tests gate the PR. | Pass |
| Security | No credentials; descriptor attributes stay out of logs; skip reasons log the engine and version only. | Pass |
| CONTEXT.md Hard No's | Data from the AWS Price List embedded at build time; on-demand list prices only; no runtime calls; no state. | Pass |
| ROADMAP guardrails | No comparisons or phase decisions in the plugin; the user states the phase. | Pass |

Post-design re-check: pass. No complexity exceptions.

## Project Structure

### Documentation (this feature)

```text
specs/001-extended-support-pricing/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/extended-support-rpc.md
├── checklists/requirements.md
└── tasks.md
```

### Source Code (repository root)

```text
internal/pricing/
├── types.go                     # rdsInstancePrice.VCPU; ExtendedSupportYear; RDSExtendedSupportRate
├── client.go                    # PricingClient methods; index fields + init; hooks in parseRDSPricing / parseElastiCachePricing
├── extended_support.go          # NEW: year mapping, row recognizers, index helpers, three lookups
├── extended_support_test.go     # NEW: lookup + version-prefix tests on parser fixtures
├── parser_determinism_test.go   # newParserTestClient gains the two indexes; collision fixtures
└── extended_support_embed_test.go  # NEW, region-tagged: rows exist per year

internal/plugin/
├── attr_aliases.go              # RDS + ElastiCache alias pairs
├── extended_support.go          # NEW: request parsing, RDS/ElastiCache fee, breakdown, detail text
├── extended_support_test.go     # NEW: projected, actual, pricing spec scenarios
├── extended_support_golden_test.go  # NEW: untagged snapshots, written and passing before any change
├── projected.go                 # estimateRDS / estimateElastiCache call the helper; shared RDS engine resolver
├── pricingspec.go               # rdsPricingSpec uses the shared resolver + assumption line
├── pricingspec_test.go          # engine-resolution repro; TestGetPricingSpec_RDS mock key
├── plugin_test.go               # mockPricingClient: three methods + maps
└── actual_test.go               # mockPricingClientActual: three methods

README.md, CLAUDE.md, ROADMAP.md  # docs
```

**Structure Decision**: Extend the existing RDS and ElastiCache parsers and
estimators in place. New logic lives in one `extended_support.go` per package
so `client.go` (2,383 lines) and `projected.go` (2,372 lines) grow only by
the call sites.

## Design

### Pricing

1. `rdsInstancePrice` gains `VCPU`, parsed with `strconv.Atoi` from the
   chosen row's `vcpu`. The variant choice (rank, then rate) is unchanged; the
   vCPU rides with the chosen row.
2. `parseRDSPricing`: rows with empty `productFamily` and a known
   `extendedSupportPricingYear` go to `indexRDSExtendedSupport`, which reads
   the on-demand price, keeps only unit `vCPU-hour` with a positive rate, and
   keeps the lower rate per key.
3. `parseElastiCachePricing`: "Cache Instance" rows in an AWS Region whose
   usage type is an extended-support node usage go to
   `indexElastiCacheExtendedSupport`; standard rows keep using
   `isStandardCacheNodeUsage`, which is not modified.
4. Lookups: `RDSInstanceVCPU`, `RDSExtendedSupportRate` (dotted-prefix match,
   longest first), `ElastiCacheExtendedSupportPricePerHour` (engine normalized
   through `elasticacheEngineNormalization`). Each calls `c.init()` like the
   existing lookups.
5. `init()` allocates both indexes; the RDS parse goroutine owns the RDS
   index and the ElastiCache goroutine owns its index, so no lock is added.

### Plugin

1. Aliases: RDS adds `supportType`, `extendedSupportYear`, `engineVersion`;
   ElastiCache adds `supportType`, `extendedSupportYear`.
2. `parseExtendedSupportRequest(tags)` returns the request or an
   `InvalidArgument` error (only when `support_type` is `extended`).
3. `resolveRDSEngine(tags)` returns the price-list engine, whether it was
   defaulted, and whether it was recognized. `estimateRDS` and
   `rdsPricingSpec` both use it.
4. `rdsExtendedSupportFee` / `elastiCacheExtendedSupportFee` return the
   monthly fee and detail, or a skip reason.
5. The estimators compute components first, then `cost_per_month` as their
   sum. When a fee is priced they set `CostBreakdown`, extend the billing
   detail, and record the year default; when skipped they append the note and
   log a warning.
6. The year default is added to the same `DefaultsTracker`, so it merges with
   the existing `defaults_applied` entries.

### Order of work

Golden snapshots first (they must pass on the unchanged code), then the
`GetPricingSpec` engine repro and its fix as a separate commit (no commit
holds a failing test), then the pricing indexes with fixtures, then the interface and mocks, then the plugin
logic, then docs. Compile-and-test tasks are marked `[BUILD]` in
`tasks.md` so the implement phase can batch them under the shared build lock.

## Risks

| Risk | Mitigation |
| --- | --- |
| A breakdown that does not sum fails SDK validation in core | Total computed from components; every test with a breakdown runs the validator |
| Untagged responses drift | Golden snapshots written and passing before the change |
| Aurora Serverless v2 ACU rate lands in the vCPU index | Unit filter plus a collision fixture |
| A future region publishes only some rows | Region-data test asserts rows per year without fixed counts or prices |
| `rdsPricingSpec` engine fix changes its output for existing callers | It was returning "not found" on real data; the existing test's lowercase mock key is updated with a note |

## Complexity Tracking

No constitution violations.
