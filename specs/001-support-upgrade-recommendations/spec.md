# AWS support upgrade recommendations

- Feature branch is `001-support-upgrade-recommendations`.
- GitHub issue #513 defines this feature. The pricing dependency is #512.

## User scenarios

1. An operator reviews an RDS, Aurora, ElastiCache Redis OSS, or EKS
   resource that is paying extended-support fees. They get one version
   upgrade recommendation showing the monthly fee they can avoid.
2. An operator reviews a resource approaching the end of standard support.
   They get the same recommendation when the transition is at most 90
   days away by default. They can configure the lookahead for their team.
3. An operator sees the AWS support deadline and the source of that date.
   The recommendation asks for a version in standard support and leaves
   the exact upgrade path to the operator.

## Requirements

- Use the same dated lifecycle and regional prices as projections. Show
  only the difference between the relevant extended cost and the standard
  cost, with both prices on the same monthly basis.
- Use the current paid rate when in extended support. For an upcoming
  transition or an extended grace period, use the first paid rate and
  identify when it starts.
- Exclude unknown versions, retired versions, unpriced windows, and
  resources that explicitly choose standard-only support. Apply the
  configured horizon to the end of standard support, including its boundary.
- Build one cost recommendation with a modify action of type
  `version_upgrade` per eligible resource. Existing resource correlation,
  visibility, and recommendations still apply.
- Use only embedded data and resource configuration.

## Verification

Tests cover all four service paths, horizon boundaries and overrides,
a change in the current paid rate, and unavailable dates or pricing.
