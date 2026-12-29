# Feature Specification: Multi-AZ RDS Pricing

**Feature Branch**: `039-rds-multi-az-pricing`
**Created**: 2026-12-28
**Status**: Ready
**Input**: Issue #561, "price Multi-AZ RDS instances, or say that Multi-AZ
isn't priced"

## User Scenarios & Testing *(mandatory)*

### User Story 1 - A Multi-AZ instance costs what AWS lists (Priority: P1)

A user previews an RDS instance with `multiAz: true` and sees the Multi-AZ
instance and storage prices, and a billing detail that says Multi-AZ. Today
they see the Single-AZ price, about half the bill, with no warning.

**Why this priority**: it is the defect in the issue. A database is often the
largest line in a stack.

**Independent Test**: price a `db.t4g.medium` PostgreSQL instance with 100 GB
of gp3 in `us-east-1`, with `multiAz` true and then false.

**Acceptance Scenarios**:

1. **Given** that instance with `multiAz: true`, **When** it is priced,
   **Then** the cost is $117.17 a month and the detail reads
   `RDS db.t4g.medium PostgreSQL Multi-AZ, ...`.
2. **Given** `multiAz: false` or no `multiAz`, **When** it is priced, **Then**
   the cost is $58.95 and the detail is the same as before this feature.
3. **Given** a class, engine, and edition that AWS does not sell as Multi-AZ
   (SQL Server Express), **When** it is priced with `multiAz: true`, **Then**
   there is no price and the detail names Multi-AZ. The Single-AZ rate is
   never shown instead.
4. **Given** a SQL Server class whose license is billed separately, **When** it
   is priced with `multiAz: true`, **Then** the license uses the Multi-AZ
   row's own Windows multiplier.

---

### User Story 2 - Every other answer agrees (Priority: P2)

A user who asks for the pricing specification, the actual-cost fallback, the
extended support fee, or a recommendation for the same Multi-AZ instance gets
Multi-AZ figures.

**Why this priority**: a corrected estimate next to half-size savings or a
`Single-AZ deployment` assumption is a contradiction the user has to resolve.

**Independent Test**: request each answer for one Multi-AZ instance and compare
it with the Multi-AZ price list rows.

**Acceptance Scenarios**:

1. **Given** a Multi-AZ instance, **When** its pricing specification is
   requested, **Then** the rate is the Multi-AZ rate and the assumptions say
   `Multi-AZ deployment`.
2. **Given** a Multi-AZ instance on an older class, **When** recommendations
   are requested, **Then** current cost and savings use Multi-AZ rates for both
   classes. A target not sold as Multi-AZ gives no recommendation.
3. **Given** a Multi-AZ instance in extended support, **When** it is priced,
   **Then** the fee covers the vCPUs of the primary and the standby.

### Edge Cases

- `multiAz` unknown at preview, empty, or not a boolean: priced as Single-AZ,
  as today.
- `multiAz` on an Aurora cluster member: Aurora sells no Multi-AZ instance
  rows, so the setting does not change its price.
- A Multi-AZ storage rate is missing for the volume type: no price.
- `Multi-AZ (readable standbys)` rows belong to DB clusters and are never used.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The instance rate MUST come from the price list row whose
  deployment option matches the request. It MUST NOT be a multiple of the
  Single-AZ rate.
- **FR-002**: The storage rate MUST come from the row with the same deployment
  option.
- **FR-003**: When a Multi-AZ instance or storage rate is missing, the response
  MUST have no price, and its detail MUST name Multi-AZ.
- **FR-004**: The billing detail MUST name Multi-AZ after the engine and
  edition. Single-AZ details MUST NOT change.
- **FR-005**: License comparisons (the bring-your-own twin and the number of
  models sold) MUST stay within one deployment option.
- **FR-006**: The extended support fee MUST count both nodes' vCPUs.
- **FR-007**: `GetProjectedCost`, `GetActualCost`, `GetPricingSpec`, and
  `GetRecommendations` MUST read the setting the same way.
- **FR-008**: Readable-standby, RDS Custom, and Outposts rows MUST NOT be
  selected.
- **FR-009**: README and project docs MUST describe the new behavior.

### Key Entities

- **Deployment option**: Single-AZ or Multi-AZ, taken from `multiAz`
  (`multi_az`).
- **Instance variant**: one price list row for a class and engine, now also
  identified by deployment option.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The issue's instance prices at $117.17 a month with Multi-AZ and
  $58.95 without.
- **SC-002**: Every existing Single-AZ expected value stays unchanged.
- **SC-003**: No `multiAz: true` request outside Aurora returns a Single-AZ price.

## Assumptions

- AWS bills extended support on standby instances
  ([RDS Extended Support charges][es]) and publishes no Multi-AZ row for it, so
  the published per-vCPU rate is applied to both nodes.
- SQL Server Multi-AZ storage uses the `Multi-AZ` rows. The separate
  `Multi-AZ (SQL Server Mirror)` rows have the same rates in all 12 supported
  regions, except for one $0.001 io2 variant in `ca-central-1`.
- Multi-AZ DB clusters and the carbon estimate are out of scope. Carbon already
  counts both nodes.

[es]: https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/extended-support-charges.html
