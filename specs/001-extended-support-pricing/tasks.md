# Tasks: RDS and ElastiCache Extended Support Pricing

**Input**: Design documents from `specs/001-extended-support-pricing/`
**Prerequisites**: plan.md, spec.md, research.md, data-model.md,
contracts/extended-support-rpc.md, quickstart.md

## Format: `[ID] [P?] [Story] [BUILD?] Description`

- **[P]**: Can run in parallel (different files, no dependency on an
  unfinished task)
- **[Story]**: User story from spec.md (US1 to US4)
- **[BUILD]**: Runs the Go toolchain (`go build`, `go test`, `make`,
  `golangci-lint`). Run these only while holding the shared build lock, and
  batch adjacent ones. Tasks without the marker only edit files or run
  markdownlint, git, or jq.
- TDD: each story writes its failing tests first, then the code.

---

## Phase 1: Setup

**Purpose**: Generated data in the worktree and a recorded baseline.

- [x] T001 Copy `internal/carbon/data/*.csv` and the us-east-1 price lists
  (`internal/pricing/data/*_us-east-1.json`) into the worktree. Done during
  planning; both are gitignored.
- [x] T002 [BUILD] Record the baseline on unchanged code:
  `go build ./...` and
  `go test ./internal/pricing/... ./internal/plugin/...` (fallback embed).
  Note any failure that exists before this feature; do not fix it here.

---

## Phase 2: Foundational

**Purpose**: Pin today's behavior, reproduce the pricing-spec defect, and add
the pricing indexes every story needs. No story work starts before T014.

- [x] T003 Write golden snapshot tests in
  `internal/plugin/extended_support_golden_test.go` with the
  `mockPricingClient`. One table, `proto.Equal` on the whole
  `GetProjectedCostResponse` (`cost_per_month`, `unit_price`,
  `billing_detail`, `metadata`, `growth_type`, `impact_metrics`, empty
  `cost_breakdown`). Cases: RDS with no engine tag (MySQL default); RDS
  `postgres` + `engine_version` + `allocatedStorage` + `storageType` tags;
  the same inputs on `attributes`; RDS with `support_type=standard`; RDS
  with `extended_support_year=4` and no `support_type`; ElastiCache Redis 1
  node; ElastiCache `numCacheNodes=3`; ElastiCache Valkey with
  `support_type=standard`. Add one `GetActualCost` snapshot for the untagged
  RDS case. Expected values are literals, not recomputed in the test.
  The `postgres` + `engine_version` case without `support_type` also covers
  FR-014: a version with a published fee adds nothing unless the user
  states the phase.
- [x] T004 Write `TestGetPricingSpec_RDS_UsesPriceListEngine` in
  `internal/plugin/pricingspec_test.go`: seed the mock with
  `db.t3.medium/PostgreSQL` only (the key the real client uses), request
  engine `postgres`, expect that rate. It must fail on unchanged code
  (research R9).
- [x] T005 [BUILD] Run T003 and T004 on unchanged code. T003 must pass and
  T004 must fail; record the T004 failure output for the fix commit. Commit
  T003 alone (`test(plugin): pin untagged RDS and ElastiCache responses`).
  Do not commit T004 while it fails.
- [x] T006 Extract `resolveRDSEngine(tags)` from `estimateRDS` in
  `internal/plugin/projected.go` (returns the price-list engine, whether it
  was defaulted, and whether it was recognized) without changing
  `estimateRDS` output, and use it in `rdsPricingSpec` in
  `internal/plugin/pricingspec.go`. Update `TestGetPricingSpec_RDS` in
  `internal/plugin/pricingspec_test.go` to seed `db.t3.medium/MySQL`, the key
  the real client uses; the old `mysql` key matched the defect, not the
  price list.
- [x] T007 [BUILD] `go test ./internal/plugin/...`: T003, T004, and
  `TestGetPricingSpec_RDS` pass. Commit T004 with T006
  (`fix(plugin): resolve the RDS engine in GetPricingSpec like GetProjectedCost`),
  quoting the T005 failure in the body.
- [x] T008 [P] Add `VCPU int` to `rdsInstancePrice`, the
  `ExtendedSupportYear` type with `ExtendedSupportYears1To2` and
  `ExtendedSupportYear3`, and `RDSExtendedSupportRate` in
  `internal/pricing/types.go`.
- [x] T009 [P] Write failing parser and lookup tests in
  `internal/pricing/extended_support_test.go`, built with the
  `buildPriceList` fixture helpers from `parser_determinism_test.go`:
  - RDS rows with no `productFamily` are indexed by attributes, with and
    without a region prefix on the usage type (`ExtendedSupport:Yr3:MySQL8.0`,
    `SAE1-ExtendedSupport:Yr3:PostgreSQL11`).
  - The `Aurora PostgreSQL / 13 / Year 1, Year 2` collision: the
    `vCPU-hour` row ($0.10) is kept and the `ACU-Hr` row ($0.085) is not.
  - An unknown `extendedSupportPricingYear` (`Year 4`) is skipped.
  - Two rows on one key keep the lower rate, over `parseRepetitions` runs.
  - `RDSInstanceVCPU` returns the vCPU of the chosen row: a MySQL row with 8
    and a SQL Server row with 4 for the same class.
  - `RDSExtendedSupportRate` prefix matching: `8.0.35` to `8.0`, `13.7` to
    `13`, `11` to `11`; `8.4.3`, `9.6.24`, `1`, and empty find nothing.
  - ElastiCache rows (`USE1-ExtendedSupportYr1_Yr2-NodeUsage:...`,
    `UGW1-ExtendedSupportYr3-NodeUsage:...`) are indexed by node type,
    engine, and year; `redis` resolves to `Redis`; Valkey finds nothing;
    `TestParseElastiCachePricing_IgnoresNodeVariants` still holds.
- [x] T010 Allocate `rdsExtendedSupportIndex` and
  `elasticacheExtendedSupportIndex` in `newParserTestClient` in
  `internal/pricing/parser_determinism_test.go`.
- [x] T011 Implement `internal/pricing/extended_support.go`: year mapping for
  both price-list spellings, `isExtendedSupportCacheNodeUsage`,
  `indexRDSExtendedSupport`, `indexElastiCacheExtendedSupport`, and the
  lookups `RDSInstanceVCPU`, `RDSExtendedSupportRate`,
  `ElastiCacheExtendedSupportPricePerHour` (each calls `c.init()` and keeps
  the slow-lookup warning pattern).
- [x] T012 Wire it into `internal/pricing/client.go`: the two index fields on
  `Client`, their allocation in `init()`, the vCPU on the chosen RDS instance
  row in `parseRDSPricing`, the extended-support branch in
  `parseRDSPricing` (empty `productFamily`) and in
  `parseElastiCachePricing`, and the three methods on `PricingClient`. Do not
  change `isStandardCacheNodeUsage`, `rdsInstanceVariantRank`, or the RDS
  instance key.
- [x] T013 Add the three methods to `mockPricingClient` in
  `internal/plugin/plugin_test.go` (maps keyed like the real indexes, plus
  call counters) and to `mockPricingClientActual` in
  `internal/plugin/actual_test.go`.
- [x] T014 [BUILD] `go build ./...`, `go vet ./internal/...`,
  `go test ./internal/pricing/... ./internal/plugin/...`. T009 passes; T003
  and T004 still pass.
- [x] T015 Write the region-data test
  `internal/pricing/extended_support_embed_test.go` with the same build tags
  as `fargate_embed_test.go`: after `NewClient`, the RDS index has at least
  one `MySQL` and one `PostgreSQL` key for each year, and the ElastiCache
  index has at least one `Redis` key for each year. No fixed prices or counts.
- [x] T016 [BUILD] `go test -tags=region_use1 -run 'TestEmbeddedData_' ./internal/pricing/...`
  (heavy: embeds the 210 MB EC2 file). Commit T008 to T016
  (`feat(pricing): index RDS and ElastiCache extended support rates`).

**Checkpoint**: rates are indexed and testable; plugin behavior is unchanged.

---

## Phase 3: User Story 1 - RDS instance on extended support (P1) MVP

**Goal**: `support_type=extended` on RDS adds the per-vCPU fee and the
breakdown.

**Independent Test**: db.m5.large PostgreSQL 11 with 100 GB gp2 gives
287.44 (Year 1-2) and 433.44 (Year 3) with the breakdown from the spec.

- [x] T017 [US1] Write failing tests in
  `internal/plugin/extended_support_test.go` (mock rates equal to the
  us-east-1 values in research R2/R3): spec US1 scenarios 1, 2, 4; inputs on
  `attributes` (`engineVersion`, `supportType: Extended`,
  `extendedSupportYear: "3"`); `support_type` in upper case. Each case also
  asserts `unit_price` is the instance hourly rate (FR-009). Every response
  with a breakdown goes through `pluginsdk.ValidateGetProjectedCostResponse`.
- [x] T018 [P] [US1] Add RDS alias pairs `supportType`,
  `extendedSupportYear`, `engineVersion` in
  `internal/plugin/attr_aliases.go`.
- [x] T019 [US1] Create `internal/plugin/extended_support.go`:
  constants (`support_type` value, tag names, breakdown keys
  `compute`/`storage`/`extended_support`), `parseExtendedSupportRequest`,
  `rdsExtendedSupportFee`, and the billing-detail fragment
  (`extended support year 1-2, 2 vCPU x $0.1000/vCPU-hr`).
- [x] T020 [US1] In `estimateRDS` (`internal/plugin/projected.go`), using
  `resolveRDSEngine` from T006, add the fee: compute `compute` and `storage`,
  add the fee when priced, set `cost_per_month` to the sum, set
  `CostBreakdown`, append the fragment, and record
  `extended_support_year=1-2` when defaulted.
- [x] T021 [BUILD] [US1] `go test ./internal/plugin/...`: T017 and T003 pass.
  Commit (`feat(plugin): price RDS extended support from support_type`).

**Checkpoint**: MVP. RDS works end to end on GetProjectedCost.

---

## Phase 4: User Story 2 - ElastiCache cluster on extended support (P2)

**Goal**: the per-node fee for tagged Redis clusters.

**Independent Test**: 2 x cache.r6g.large Redis gives 541.66 (Year 1-2) and
782.56 (Year 3).

- [x] T022 [US2] Add failing ElastiCache tests to
  `internal/plugin/extended_support_test.go`: spec US2 scenarios 1 to 3,
  `numCacheNodes` on attributes, `supportType` alias, validator on every
  breakdown.
- [x] T023 [P] [US2] Add ElastiCache alias pairs `supportType`,
  `extendedSupportYear` in `internal/plugin/attr_aliases.go`.
- [x] T024 [US2] Add `elastiCacheExtendedSupportFee` to
  `internal/plugin/extended_support.go` and call it from
  `estimateElastiCache` in `internal/plugin/projected.go` (same
  sum-of-components rule; breakdown `compute`, `extended_support`).
- [x] T025 [BUILD] [US2] `go test ./internal/plugin/...`. Commit
  (`feat(plugin): price ElastiCache extended support from support_type`).

---

## Phase 5: User Story 3 - Requested but not priceable (P2)

**Goal**: a clear note instead of a silent or guessed fee; a clear error for a
bad year.

**Independent Test**: `support_type=extended` with no `engine_version` returns
the untagged cost, no breakdown, and the documented suffix.

- [x] T026 [US3] Add failing tests to
  `internal/plugin/extended_support_test.go`, one table per service, using
  the suffixes in `contracts/extended-support-rpc.md`: no `engine_version`;
  engine `aurora-postgresql`; MariaDB with a version; MySQL `8.4.3`; vCPU
  lookup false; ElastiCache Valkey; ElastiCache node type with no row. Each
  asserts the cost equals the untagged cost and the breakdown is empty.
  Add the error cases: `extended_support_year` `4` and `year 3` with
  `support_type=extended` return `InvalidArgument` with
  `ERROR_CODE_INVALID_RESOURCE` for both services. An empty
  `extended_support_year` counts as absent and gets the `1-2` default.
- [x] T027 [US3] Implement the skip reasons and the warn log (engine,
  version, year, reason; never attributes) in
  `internal/plugin/extended_support.go`, and the `InvalidArgument` path in
  `parseExtendedSupportRequest`, returned by both estimators.
- [x] T028 [BUILD] [US3] `go test ./internal/plugin/...`. Commit with US1 or
  separately (`feat(plugin): explain unpriced extended support`).

---

## Phase 6: User Story 4 - Other entry points agree (P3)

**Goal**: GetActualCost includes the fee; GetPricingSpec for RDS states the
fee. (The GetPricingSpec engine fix already landed in T006.)

**Independent Test**: tagged RDS through GetActualCost for 365 hours costs
half of the projected month; GetPricingSpec for tagged RDS lists the fee
assumption with `rate_per_unit` unchanged.

- [x] T029 [P] [US4] Add tests to `internal/plugin/extended_support_test.go`:
  GetActualCost for tagged RDS and ElastiCache equals
  `cost_per_month x hours / 730`; GetPricingSpec for tagged RDS keeps
  `rate_per_unit` equal to `unit_price` and lists the fee assumption, and the
  "not priced" assumption when the version is missing; EstimateCost for
  `aws:rds/instance:Instance` with `supportType=extended` still returns $0.
- [x] T030 [US4] Add the fee assumption (or the "not priced" assumption) to
  `rdsPricingSpec` in `internal/plugin/pricingspec.go`, through the helpers
  in `internal/plugin/extended_support.go`. `rate_per_unit` stays the
  instance hourly rate.
- [x] T031 [BUILD] [US4] `go test ./internal/plugin/...`: T029 and all
  earlier tests pass. Commit
  (`feat(plugin): state extended support in the RDS pricing spec`).

---

## Phase 7: Polish and cross-cutting

- [x] T032 [P] README.md: list `support_type`, `extended_support_year`,
  `engine_version` and their aliases under "Accepted names" for RDS and
  ElastiCache, add an extended-support paragraph to "Cost Estimation"
  (formula, defaults, not-priced note, no phase inference, Aurora and
  Multi-AZ excluded), and mention `cost_breakdown`.
- [x] T033 [P] CLAUDE.md: update "RDS Instances", "ElastiCache Clusters",
  "Pricing inputs", and the "Cost Estimation Scope" table; note that
  `cost_breakdown` is filled only when a fee is added and must sum to
  `cost_per_month`.
- [x] T034 [P] ROADMAP.md: add #510 under "Completed Milestones" / 2026-Q4
  in the existing line format. Do not touch TASKS.md.
- [x] T035 [P] `internal/pricing/client.go`: move the orphaned
  `isStandardCacheNodeUsage` doc comment (now above
  `isStandardEBSStorage`) back onto its function. Doc-only.
- [x] T036 Run `mise exec -- markdownlint-cli2` on every changed Markdown file
  and `make lint-prose`; fix findings.
- [x] T037 [BUILD] `make lint` (over 5 minutes; includes verify-embeds) and
  `make test`.
- [x] T038 [BUILD] `go test -tags=region_use1 ./internal/pricing/...` and
  `make build-default-region`; optionally run the quickstart grpcurl request
  against the built binary.
- [x] T039 Commit docs (`docs: document RDS and ElastiCache extended support`),
  with `Closes #510` in the body of the last commit. Validate each message
  with `git log -1 --format=%B | npx --no-install commitlint`. No
  `--no-gpg-sign`, no Co-Authored-By, no session links.
- [x] T040 Report, do not fix: RDS recommendations pass a lowercase engine to
  `RDSOnDemandPricePerHour` (`internal/plugin/recommendations.go`
  `generateRDSRecommendations`; mock key `db.t2.medium/mysql` in
  `recommendations_test.go`). Reproduce with a test against the real client
  before filing.

---

## Dependencies

- T002 before everything that builds. T003 and T004 are written and run
  (T005) before any production change, so the snapshots record the old
  behavior and the defect is reproduced. T006 is the first production change.
- No commit contains a failing test: T004 is committed with its fix (T007).
- T008 to T013 block all stories. T014 gates Phase 3.
- US1 (T017 to T021) before US3 (T026 to T028), because US3 extends the same
  helpers. US2 needs only the foundation and may run after US1 or in its
  place.
- T020 and T030 reuse `resolveRDSEngine` from T006.
- Polish after the stories it documents.

## Parallel opportunities

- T008 and T009 (different files); T018 and T023 touch the same file, so not
  together.
- T032, T033, T034, T035 are independent edits.
- [BUILD] tasks never run in parallel with each other or with another agent's
  build.

## Implementation strategy

1. Phases 1 and 2, then US1: the MVP that answers the main question (RDS).
2. US2 and US3 next; they share the helper file.
3. US4 and polish last. Each phase ends with a [BUILD] checkpoint and a
   commit, so a stop at any checkpoint leaves a working branch.

## Build batches (for the shared lock)

| Batch | Tasks | Commands |
| --- | --- | --- |
| A | T002, T005 | `go build ./...`; `go test ./internal/pricing/... ./internal/plugin/...` |
| A2 | T007 | `go test ./internal/plugin/...` |
| B | T014 | `go build ./...`; `go vet ./internal/...`; same tests |
| C | T016 | region_use1 pricing test (high memory) |
| D | T021, T025, T028, T031 | `go test ./internal/plugin/...` (batch if done together) |
| E | T037, T038 | `make lint`; `make test`; region_use1 tests; `make build-default-region` |
