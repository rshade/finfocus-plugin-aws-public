# Tasks: RDS License Model, Engine Edition, and SQL Server License Pricing

**Input**: Design documents from `specs/001-rds-license-pricing/`
**Prerequisites**: plan.md, spec.md, research.md, data-model.md,
contracts/rds-license-rpc.md, quickstart.md

## Format: `[ID] [P?] [Story] [BUILD?] Description`

- **[P]**: Can run in parallel (different files, no dependency on an
  unfinished task)
- **[Story]**: User story from spec.md (US1 to US4)
- **[BUILD]**: Runs the Go toolchain (`go build`, `go test`, `go run`,
  `make`, `golangci-lint`). Run these only while holding the shared build
  lock, and batch adjacent ones. Tasks without the marker only edit files or
  run markdownlint, git, or jq.
- TDD: each story writes its failing tests first, then the code. A failing
  reproduction is never committed on its own: it lands in the commit that
  fixes it, with the base failure quoted in the commit body.

---

## Phase 1: Setup

**Purpose**: Generated data in the worktree and a recorded baseline.

- [x] T001 Copy `internal/carbon/data/*.csv` and
  `internal/pricing/data/*_us-east-1.json` from the #510 worktree. Done
  during planning; both are gitignored.
- [x] T002 [BUILD] Record the baseline on unchanged code: `go build ./...`
  and `go test ./internal/pricing/... ./internal/plugin/...` (fallback
  embed). Note any failure that exists before this feature; do not fix it
  here.

---

## Phase 2: Foundational (commit 0)

**Purpose**: Pin today's RDS output, so every price change after this is a
deliberate edit of an expected literal.

- [x] T003 Write `internal/plugin/rds_license_golden_test.go` with
  `mockPricingClient`. Use one table and `proto.Equal` on the whole
  `GetProjectedCostResponse`. Cases:
  - `oracle-se2`, `oracle-ee`, `sqlserver-se`, `sqlserver-ex`, and `db2-se`
    on `db.m5.large`;
  - `sqlserver-se` on `db.m7i.xlarge`;
  - `oracle-se2` with `licenseModel=bring-your-own-license`;
  - `mysql` with `licenseModel=general-public-license`;
  - `postgres` with `licenseModel=postgresql-license`.

  Seed the mock with Price List keys only (`db.m5.large/MySQL`,
  `db.m5.large/Oracle`, ...). Expected values are literals.
- [x] T004 [BUILD] `go test ./internal/plugin/... -run RDSLicenseGolden` on
  unchanged code: all cases pass. Then `make test` and `make lint`. Commit
  T003 alone:
  `test(plugin): pin RDS Oracle, SQL Server, and Db2 responses`.

**Checkpoint**: today's behavior is pinned. No production code has changed.

---

## Phase 3: User Story 1 - engines priced as themselves (commit 1, P1)

**Goal**: Every AWS engine value resolves to its Price List engine and
edition on every RPC. Recommendations find real prices.

**Independent Test**: `sqlserver-se` on `db.m6i.xlarge` gives the SQL Server
Standard rate. MySQL `db.m5.large` recommendations include the Graviton
migration.

### Tests for User Story 1

- [x] T005 [US1] Write the recommendations repro in
  `internal/plugin/recommendations_test.go` against today's mock fields:
  seed `db.m5.large/MySQL` 0.171, `db.m6i.large/MySQL` 0.171, and
  `db.m6g.large/MySQL` 0.152, then expect a Graviton recommendation for an
  RDS MySQL `db.m5.large` with savings 13.87.
- [x] T006 [US1] Write `TestEstimateRDS_EngineEdition` in
  `internal/plugin/rds_license_test.go` against today's mock fields: seed
  `db.m6i.xlarge/SQL Server` 1.224 and `db.m6i.xlarge/MySQL` 0.342, request
  `sqlserver-se`, and expect 1.224 with no "engine defaulted" note.
- [x] T007 [BUILD] [US1] Run T005 and T006 on unchanged code. Both must fail.
  Save the output for the commit body.
- [x] T008 [P] [US1] Write `internal/pricing/rds_instance_test.go`:
  - parser fixtures with several variants per key (Oracle EE and SE2 x BYOL
    and LI; SQL Server SE, EE, Web, Express, BYOM, and Developer; Db2 BYOL
    and Marketplace; a Custom row; an `UnusedBox` twin);
  - an empty query returns today's rank pick;
  - edition and model filters;
  - a no-match case;
  - sort order (rank, rate, SKU);
  - `Unbundled` read from `unbundledLicensing`;
  - a 50-run determinism loop in the style of
    `parser_determinism_test.go`.
- [x] T009 [P] [US1] Extend `internal/plugin/rds_license_test.go`:
  - an engine-table test with one row per data-model.md line, covering
    case and whitespace;
  - projected cases from US1 scenarios 1 to 5;
  - recommendations: the output `engine` stays `mysql` and `sqlserver`; the
    Graviton alternative line stays in a MySQL `db.m5.large` generation
    upgrade; SQL Server `db.m6i.xlarge` to `db.m7i.xlarge` is skipped
    because the `Unbundled` flags differ; Aurora is skipped;
  - `GetPricingSpec` and `GetActualCost` give the same rate as
    `GetProjectedCost` for the same descriptors (US4 scenarios 1 and 2).

### Implementation for User Story 1

- [x] T010 [US1] `internal/pricing/types.go`: replace `rdsInstancePrice` with
  `rdsInstanceVariant` (LicenseModel, Edition, Rank, HourlyRate, Unit,
  Currency, VCPU, SKU, Unbundled), and add `RDSInstanceQuery` and
  `RDSInstanceRate` (HourlyRate, VCPU, Edition, LicenseModel, Unbundled).
- [x] T011 [US1] New `internal/pricing/rds_instance.go`: sort a variant
  slice, match a query, and convert a variant to `RDSInstanceRate`.
- [x] T012 [US1] `internal/pricing/client.go`:
  - `parseRDSPricing` appends variants instead of keeping one and sorts each
    key once parsing finishes; the eligibility rules stay unchanged;
  - add `RDSInstancePrice` to `PricingClient` and the client;
  - remove `RDSOnDemandPricePerHour` and `RDSInstanceVCPU`;
  - update `parser_determinism_test.go` and any other pricing test that uses
    the removed methods.
- [x] T013 [US1] Update the mocks in `internal/plugin/plugin_test.go` and
  `internal/plugin/actual_test.go` to implement `RDSInstancePrice`, keyed by
  class, engine, and edition. Move T005, T006, and the existing RDS tests
  (`pricingspec_test.go`, `recommendations_test.go`,
  `extended_support_test.go`) to the new mock fields.
- [x] T014 [US1] `internal/plugin/projected.go`:
  - an engine table and `resolveRDSEngine` returning `priceList`,
    `edition`, `family`, `input`, and `defaulted`;
  - `estimateRDS` queries `RDSInstancePrice`;
  - the billing detail names the edition for Oracle, SQL Server, and Db2
    only.
- [x] T015 [P] [US1] `internal/plugin/extended_support.go`: read the vCPU from
  `RDSInstanceRate`.
- [x] T016 [P] [US1] `internal/plugin/pricingspec.go`: `rdsPricingSpec` uses
  the same query, and its description and engine assumption name the
  edition.
- [x] T017 [US1] `internal/plugin/recommendations.go`:
  - `extractRDSEngine` and `normalizeRDSEngine` delegate to the resolver;
  - lookups use `priceList` and `edition`, while output fields use
    `family`;
  - `rdsGravitonSupportedEngines` is checked with `family` in both places
    (`:612` and `:664`);
  - Aurora families are skipped;
  - a pair whose `Unbundled` flags differ is skipped.
- [x] T018 [US1] Update the T003 golden literals for `oracle-se2`,
  `oracle-ee`, `sqlserver-se`, `sqlserver-ex`, and `db2-se`, and list each
  change in the commit body. The MySQL and PostgreSQL cases must not change.
- [x] T019 [US1] New `internal/pricing/rds_license_embed_test.go`
  (`//go:build region_use1`) with these checks:
  - `oracle-ee` `db.m5.large` is 0.171;
  - `sqlserver-se` `db.m6i.xlarge` is 1.224;
  - `sqlserver-web` `db.m5.large` is 0.311;
  - MySQL `db.m5.large` is 0.171.
- [x] T020 [US1] README and `CLAUDE.md` "RDS Instances": the engine table and
  edition-aware pricing.
- [x] T021 [BUILD] [US1] `go build ./...`, `go vet ./internal/...`,
  `make test`, `make lint` (constitution: both before every commit), and
  `go test -tags=region_use1 -run 'TestEmbeddedData_RDS' ./internal/pricing/...`.
  T005 to T009, T019, all #510 tests, and the MySQL and PostgreSQL goldens
  pass.
- [x] T022 [US1] Commit
  `fix(plugin): price edition-suffixed RDS engines by engine and edition`,
  quoting the T007 failures and listing the price changes (research R3).

**Checkpoint**: US1 works alone. SQL Server on unbundled classes still
equals the MySQL rate until US3.

---

## Phase 4: User Story 2 - declared license model (commit 2, P1)

**Goal**: The declared `licenseModel` selects the variant, and the license
share appears in `cost_breakdown`.

**Independent Test**: `oracle-se2` `db.m5.large` costs 0.438 with no
model and 0.171 with `bring-your-own-license`.

### Tests for User Story 2

- [x] T023 [US2] Extend `internal/plugin/rds_license_test.go` with the
  `estimateRDS` table:

  | engine | licenseModel | expect |
  | --- | --- | --- |
  | `oracle-se2` | none | LI rate; `license` key; detail and `defaults_applied` mark the model |
  | `oracle-se2` | `license-included` | same rate; no default mark |
  | `oracle-se2` | `bring-your-own-license` | BYOL rate; no breakdown |
  | `oracle-ee` | none | BYOL Enterprise; no default mark |
  | `oracle-ee` | `license-included` | $0 response whose `billing_detail` names the model; `GetActualCost` empty |
  | `oracle-se2` | sentinel, `""` | same as none |
  | `oracle-se2` | `byol` | same price as none; `billing_detail` gains the not-recognized note; WARN logged |
  | `db2-se` | `bring-your-own-license`, `marketplace-license` | matching rows |
  | `mysql` | `general-public-license` | unchanged |
  | `oracle-se2` + `support_type=extended` | none | breakdown has `compute`, `license`, `storage`, and `extended_support` |

  Also cover:
  - the attribute beats the tag, and the `license_model` tag is read;
  - the SDK validator runs on every breakdown;
  - `GetPricingSpec` returns the not-found spec naming the model;
  - a recommendation for a BYOL instance prices the target as BYOL, and a
    target with no BYOL row is skipped.
- [x] T024 [P] [US2] `internal/pricing/rds_instance_test.go`: `BYOLHourly`
  and `AlternativeModels` on fixtures.

### Implementation for User Story 2

- [x] T025 [US2] `internal/pricing`: `RDSInstanceQuery.LicenseModel` filter.
  `RDSInstanceRate` gains `BYOLHourly` and `AlternativeModels`, filled in
  `rds_instance.go`.
- [x] T026 [US2] `internal/plugin/attr_aliases.go`: the `licenseModel` and
  `license_model` pair.
- [x] T027 [US2] New `internal/plugin/rds_license.go` with these helpers:
  - `parseRDSLicenseModel`, which applies the allow-list and reports an
    unrecognized value (silent for empty and the Pulumi placeholder);
  - `rdsLicenseShare`;
  - the breakdown and the license-model detail helpers.
- [x] T028 [US2] Wire `estimateRDS` and `rdsPricingSpec`:
  - the query includes the declared model;
  - a declared model with no variant returns `PricingUnavailableError` with
    the contract billing detail, and `rdsPricingSpec` returns its not-found
    spec;
  - `cost_per_month` is the sum of the components;
  - the breakdown is set when the license or extended support is present;
  - `license_model` is recorded in `defaults_applied` (FR-008).
- [x] T029 [US2] `internal/plugin/recommendations.go`: pass the declared model
  for both sides.
- [x] T030 [P] [US2] Add `license_model` to
  `internal/plugin/testdata/terraform/aws_db_instance.tfstate`, and update
  its expectation if the fixture test pins a price.
- [x] T031 [US2] Update the golden literals for `oracle-se2` (breakdown and
  default note) and `oracle-se2` with BYOL. Add `oracle-se2` LI 0.438 and
  BYOL 0.171 to `rds_license_embed_test.go`.
- [x] T032 [US2] README and `CLAUDE.md`: `licenseModel`, its values, the
  default, the error, and the `license` breakdown key.
- [x] T033 [BUILD] [US2] Run `make test`, `make lint`, and the region_use1
  RDS tests.
- [x] T034 [US2] Commit `feat(plugin): price RDS by the declared licenseModel`.

**Checkpoint**: US1 and US2 work. SQL Server on unbundled classes still
excludes the license.

---

## Phase 5: User Story 3 - SQL Server license on unbundled classes (commit 3, P1)

**Goal**: Unbundled SQL Server rows include `vCPU x (SQL Server + Windows)`
per hour from the `AmazonRDSOCPULicenseFees` offer.

**Independent Test**: `sqlserver-se` on `db.m7i.2xlarge` costs 1.376 per
hour.

### Data and embeds

- [x] T035 [US3] `tools/generate-pricing/main.go`: add
  `"AmazonRDSOCPULicenseFees": "rdslicense"` to `serviceConfig` and the
  default service list. Do not filter products.
- [x] T036 [BUILD] [US3] Run
  `go run ./tools/generate-pricing --regions us-east-1 --service AmazonRDSOCPULicenseFees --out-dir ./internal/pricing/data`.
  Then compare the products and
  OnDemand terms with the planning copy (13,948 bytes, 10 products,
  2026-11-20).
- [x] T037 [P] [US3] Embeds:
  - add `//go:embed data/rdslicense_{{.Name}}.json` and
    `var rawRDSLicenseJSON []byte` to
    `tools/generate-embeds/embed_template.go.tmpl`, and the expected line to
    `tools/generate-embeds/main_test.go`;
  - edit `internal/pricing/embed_govw1.go` and `embed_gove1.go` by hand;
  - add a minimal offer to `internal/pricing/embed_fallback.go` with the
    Standard (`:0012`) SQL and Windows rows and the Standard BYOM (`:0052`)
    Windows row.
- [x] T038 [P] [US3] `scripts/verify-regions.sh` `SERVICES` gains `rdslicense`.
  If `scripts/verify-regions_test.sh` builds a fixture list, add the file
  there too.
- [x] T039 [BUILD] [US3] `make generate-embeds` (regenerates the 10 region
  files), `make verify-embeds`, then
  `grep -c rawRDSLicenseJSON internal/pricing/embed_*.go`. Expect one match
  in each of the 13 files.

### Tests for User Story 3

- [x] T040 [P] [US3] New `internal/pricing/rds_license_test.go`:
  - parser fixtures with no prefix, `EU-`, and `UGW1-`;
  - an operation with a Windows rate only;
  - a wrong unit, a zero rate, a missing `operation`, and a collision;
  - `RDSInstancePrice` fills `LicenseHourly` (Standard LI, Enterprise LI,
    Web LI, BYOM, Developer) and `WindowsMultiplier`;
  - `LicenseMissing` when the operation is absent;
  - no fee on a bundled row.
- [x] T041 [P] [US3] `internal/pricing/embed_test.go`: add
  `rawRDSLicenseJSON` to `TestEmbeddedData_AllServicesValid`. Add metadata
  tests for `ServiceRDSLicense`.
- [x] T042 [US3] Extend `internal/plugin/rds_license_test.go` with:
  - US3 scenarios 1 to 7;
  - the `GetPricingSpec` assumption lines and
    `rate_per_unit == unit_price`;
  - freshness: `pricing_as_of` is the older of the two dates when the
    license is added, and the RDS date otherwise;
  - `GetPluginInfo` lists `pricing_version.rdslicense`;
  - recommendations: SQL Server `db.m6i.xlarge` to `db.m7i.xlarge` gives
    148.92, and a missing license on either side skips the pair;
  - the SDK validator runs on every breakdown.
- [x] T043 [US3] Add to `rds_license_embed_test.go`:
  - every License included row with `unbundledLicensing` TRUE resolves a
    license rate (FR-019, SC-006);
  - `sqlserver-se` `db.m7i.2xlarge` is 0.712 + 0.664;
  - `db.m7i.large` has 2 vCPUs.

### Implementation for User Story 3

- [x] T044 [US3] `internal/pricing/metadata.go`: `ServiceRDSLicense`,
  `Files()`, both `switch` blocks, and `metaRDSLicense`.
- [x] T045 [US3] New `internal/pricing/rds_license.go`:
  `parseRDSLicensePricing`, which reuses the region-prefix helper from the
  NAT Gateway usage matcher. Do not copy the helper.
- [x] T046 [US3] `internal/pricing/client.go`:
  - the `rdsLicenseFees` index;
  - a non-critical `wg.Go` in `init()`;
  - variants read `operation` and `windowslicensemultiplier`;
  - `RDSInstancePrice` resolves `LicenseHourly` and `LicenseMissing`.
- [x] T047 [US3] `internal/plugin` changes:
  - `estimateRDS`: `unit_price = HourlyRate + LicenseHourly`, the `license`
    component, the license detail, the 4-vCPU note, and the missing-rate
    note;
  - `rdsLicenseShare`: the unbundled share first;
  - `rdsPricingSpec`: the assumption lines;
  - `freshness.go`: the older date when the license is added.
- [x] T048 [US3] `internal/plugin/recommendations.go`: replace the `Unbundled`
  skip with a full-rate comparison. A missing license on either side skips
  the pair.
- [x] T049 [US3] Update the golden literals for `sqlserver-se` on
  `db.m7i.xlarge`.
- [x] T050 [US3] `CLAUDE.md`: an "Embedded Pricing Data" row for
  `rdslicense_{region}.json`, and the formula, notes, and exclusions in
  "RDS Instances" and the "Cost Estimation Scope" table. README: the same
  formula and exclusions.
- [x] T051 [BUILD] [US3] Run `go build ./...`, `make test`, `make lint`,
  `go test ./tools/generate-embeds/...`, `bash scripts/verify-regions_test.sh`,
  and `go test -tags=region_use1 ./internal/pricing/...`. T053 must pass here
  too.
- [x] T052 [US3] Commit
  `fix(pricing): add the SQL Server license fee on unbundled RDS classes`.

**Checkpoint**: All three stories work.

---

## Phase 6: User Story 4 - entry points agree (P2)

US4 is built inside each story: T009 covers commit 1, T023 commit 2, and
T042 commit 3.

- [x] T053 [US4] Add a cross-RPC table test in
  `internal/plugin/rds_license_test.go`. It runs every descriptor from
  US1 to US3 through `GetProjectedCost`, `GetPricingSpec`, and
  `GetActualCost`, and asserts:
  - `rate_per_unit == unit_price`;
  - the actual cost for a 730-hour window equals `cost_per_month`.

  Write it after T047 and before T051, so it lands in the T052 commit. It is
  listed here because it covers all three stories.

---

## Phase 7: Polish and cross-cutting

- [x] T054 [P] `ROADMAP.md`: a 2026-Q4 completed line for #511, in the
  existing format. Do not touch `TASKS.md`.
- [x] T055 Run `mise exec -- markdownlint-cli2` on every changed Markdown
  file and `make lint-prose`, and fix the findings.
- [x] T056 [BUILD] `make lint` (over 5 minutes; includes verify-embeds) and
  `make test`.
- [x] T057 [BUILD] Run `make build-default-region`, then the quickstart
  grpcurl requests against the binary: 1.376, 0.896, 0.438, and 0.171.
- [x] T058 Commit docs (`docs: document RDS license models and the SQL Server
  license fee`) with `Closes #511` in the body. Validate each message with
  `git log -1 --format=%B | npx --no-install commitlint`. No
  `--no-gpg-sign`, no trailers.
- [x] T059 Review locally with the `local-cli-review` skill before the PR.
  Never request a Copilot review. The PR body lists the price changes
  (research R3, R5) and the #510 amendments (spec FR-013 and FR-017).

---

## Dependencies

- T002 before anything that builds. T003 and T004 come before any
  production change.
- T005 to T007 run on unchanged code. T010 is the first production change.
- No commit contains a failing test. T005 and T006 are committed with their
  fix (T022).
- US1 blocks US2 (the query and variants), and US2 blocks US3 (the
  breakdown helper and `rdsLicenseShare`).
- T035 blocks T036. T036 and T037 block T039, and T039 blocks T051.
- T053 is written after T047 and runs in T051. Polish runs after the
  stories it documents.

## Parallel opportunities

- T008 and T009 (different packages).
- T015 and T016, once T013 is done.
- T037, T038, T040, and T041 (different files).
- [BUILD] tasks never run in parallel with each other or with another
  agent's build.

## Implementation strategy

1. Phases 1 and 2, then US1: the MVP that fixes the engine names on every
   RPC.
2. US2, then US3. Each ends with a [BUILD] checkpoint and a commit, so a
   stop at any checkpoint leaves a working branch.
3. US4 and polish last.

## Build batches (for the shared lock)

| Batch | Tasks | Commands |
| --- | --- | --- |
| A | T002, T004 | `go build ./...`; `go test ./internal/pricing/... ./internal/plugin/...`; T004 adds `make test` and `make lint` |
| A2 | T007 | `go test ./internal/plugin/... -run 'RDS'` (expected failures) |
| B | T021 | `go build ./...`; `go vet ./internal/...`; `make test`; `make lint` (over 5 min); region_use1 RDS tests (high memory) |
| C | T033 | `make test`; `make lint`; region_use1 RDS tests |
| D | T036, T039 | `go run ./tools/generate-pricing ...`; `make generate-embeds`; `make verify-embeds` |
| E | T051 | build; `make test`; `make lint`; `tools/generate-embeds` tests; `verify-regions_test.sh`; region_use1 pricing tests |
| F | T056, T057 | `make lint`; `make test`; `make build-default-region`; grpcurl smoke |
