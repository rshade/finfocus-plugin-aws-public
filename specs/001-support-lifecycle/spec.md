# Feature Specification: AWS support lifecycle pricing

- Feature branch is `001-support-lifecycle`.
- Created on 2026-12-06.
- GitHub issue #512 defines the feature. The owner approved embedding AWS support dates.

## User Scenarios & Testing

### Story 1: Price the current phase (P1)

A user sends an RDS, Aurora, ElastiCache, or EKS resource with its version.
Projected and estimate responses report supported dates and the monthly
cost of each priced phase. For a known version, the active support fee
follows the AWS calendar unless the user supplies a pricing override.

**Independent test**: Price the same resource before and after a documented
transition and verify the reported phase, current estimate, and phase costs.

### Story 2: Describe uncertainty (P2)

A user sends an unknown version or a cluster with too little configuration
to price it. The plugin preserves the normal estimate when the calendar
has no matching dates. It reports known dates for a recognized cluster
and leaves unavailable phase prices unset.

**Independent test**: Send an unknown EKS version and an Aurora cluster
without a class. Verify the first keeps legacy pricing and the second
reports dated phases without inventing a price.

## Requirements

- **FR-001**: Read the provider version through the existing attribute and
  tag alias rules and preserve that version in the response.
- **FR-002**: Determine the vendor phase from the embedded AWS major-version
  schedules. Use UTC dates, with inclusive starts and exclusive ends.
- **FR-003**: Report typed support windows and whole-estimate monthly prices
  where the existing Price List rates and resource configuration suffice.
  Keep separate windows for published rate changes within extended support.
- **FR-004**: Preserve explicit support pricing inputs. A rate override affects
  the estimate while the calendar still describes the vendor lifecycle.
- **FR-005**: Use existing component and fee calculations for both RPCs.
  A missing rate, missing Aurora class, or end of life leaves the applicable
  phase price unset. Keep older unversioned estimate behavior.
- **FR-006**: Keep the calendar offline and document its sources in
  `CONTEXT.md`. Core owns cross-phase comparisons.

## Success Criteria

- Each covered service can return a dated lifecycle through both RPCs.
- Tests cover exact date boundaries, rate bands, unknown versions,
  compatibility with overrides, and a lifecycle with missing prices.
- The existing unit suite and lint pass.
