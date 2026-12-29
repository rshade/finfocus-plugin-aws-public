# Tasks: Multi-AZ RDS Pricing

**Input**: Design documents from `specs/039-rds-multi-az-pricing/`

## Phase 1: Setup

- [x] T001 Copy carbon data and generate us-east-1 pricing data in the worktree

## Phase 2: Foundational (pricing index)

- [x] T002 Write failing parser and selection tests in `internal/pricing/rds_multi_az_test.go`: Multi-AZ instance and storage rows, readable standbys excluded, no cross-deployment fallback, BYOL twin and model count per deployment (FR-001, FR-002, FR-005, FR-008)
- [x] T003 Write failing embedded-rate test in `internal/pricing/rds_multi_az_embed_test.go` (SC-001)
- [x] T004 Add `MultiAZ` to the variant and query in `internal/pricing/types.go`, and filter in `internal/pricing/rds_instance.go`
- [x] T005 Index Multi-AZ rows and add the storage parameter in `internal/pricing/client.go`

## Phase 3: User Story 1 - projected cost (P1)

**Independent Test**: the issue's instance prices at $117.17 and $58.95.

- [x] T006 [US1] Write failing `GetProjectedCost` tests in `internal/plugin/rds_multi_az_test.go`: price, detail, missing instance rate, missing storage rate, unbundled license, Aurora (FR-001 to FR-005)
- [x] T007 [US1] Add `internal/plugin/rds_deployment.go` and use it in `internal/plugin/projected.go` and `internal/plugin/rds_projected_storage.go`

## Phase 4: User Story 2 - other answers (P2)

**Independent Test**: each RPC reports Multi-AZ figures for one instance.

- [x] T008 [US2] Write failing tests for `GetPricingSpec`, `GetActualCost`, `GetRecommendations`, and extended support in `internal/plugin/rds_multi_az_test.go` (FR-003, FR-006, FR-007)
- [x] T009 [US2] Pass the deployment in `internal/plugin/pricingspec.go` and `internal/plugin/recommendations.go`, and count both nodes' vCPUs for extended support

## Phase 5: Polish

- [x] T010 Update `README.md`, `CLAUDE.md`, and `ROADMAP.md` (FR-009)
- [x] T011 Run `make lint`, `make test`, the `region_use1` pricing tests, `make build-default-region`, markdownlint, and prose lint

## Dependencies

T002 and T003 precede T004 and T005. Phase 2 blocks Phases 3 and 4. Phase 4
uses the helpers from T007.

## Implementation Strategy

Phase 3 alone fixes the issue's example. Phase 4 ships in the same PR so that no
RPC contradicts another.
