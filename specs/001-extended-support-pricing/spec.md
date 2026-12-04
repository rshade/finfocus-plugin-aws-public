# Feature Specification: RDS and ElastiCache Extended Support Pricing

**Feature Branch**: `001-extended-support-pricing`
**Created**: 2026-12-03
**Status**: Draft
**Input**: GitHub issue #510 (epic rshade/finfocus#2384): "Price RDS and
ElastiCache extended support from an explicit support tag, the same way EKS
already does with `support_type`."

## Background

AWS charges an extra fee when a database or cache engine version runs past the
end of standard support and is enrolled in extended support:

- **RDS** (MySQL, PostgreSQL, and the Aurora engines): a fee per vCPU per hour
  of the instance, by engine, engine major version, and pricing year
  (Year 1-2 or Year 3).
- **ElastiCache** (Redis OSS): a fee per node per hour, by node type and
  pricing year. The fee does not vary with the engine version.

The plugin already prices EKS extended support when the resource says
`support_type=extended`. It does not price the RDS or ElastiCache fee. The
embedded price lists hold the rates, but the parsers drop them: RDS
extended-support rows have no `productFamily`, and the ElastiCache parser
keeps only standard node usage types.

The support phase is never inferred. AWS publishes extended-support prices
before standard support ends, so a published price for a version does not
mean that version is on extended support today. Choosing the phase from the
version and support dates is issue #512.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - RDS instance on extended support (Priority: P1)

A platform engineer runs FinFocus against a stack with an RDS PostgreSQL 11
instance that their team knows is on extended support. They tag it
`support_type=extended`. The projected monthly cost includes the extended
support fee, and the cost breakdown shows the fee on its own line, so they can
see what staying on the old version costs.

**Why this priority**: RDS extended support is the larger and more common
fee. A db.m5.large on PostgreSQL 11 pays about $146 a month in Year 1-2 on
top of about $130 of instance hours. Leaving it out understates the bill by
more than half.

**Independent Test**: Send `GetProjectedCost` for an RDS PostgreSQL instance
with `engine_version` and `support_type=extended`, and check that
`cost_per_month` equals instance + storage + (fee per vCPU-hour x vCPU x 730),
and that `cost_breakdown.extended_support` holds the fee.

**Acceptance Scenarios**:

1. **Given** an RDS descriptor with SKU `db.m5.large`, `engine=postgres`,
   `engine_version=11.22`, 100 GB gp2 storage, and `support_type=extended`,
   **When** `GetProjectedCost` is called in us-east-1, **Then**
   `cost_per_month` is 129.94 + 11.50 + 146.00 = 287.44 (Year 1-2 rate
   $0.10 per vCPU-hour, 2 vCPU), `cost_breakdown` is
   `{compute: 129.94, storage: 11.50, extended_support: 146.00}`, and
   `defaults_applied` records `extended_support_year=1-2`.
2. **Given** the same descriptor with `extended_support_year=3`, **When**
   `GetProjectedCost` is called, **Then** `extended_support` is 292.00
   ($0.20 per vCPU-hour) and `cost_per_month` is 433.44, with no
   `extended_support_year` default recorded.
3. **Given** the same descriptor without `support_type`, **When**
   `GetProjectedCost` is called, **Then** the response is identical to the
   response before this feature: same `cost_per_month`, `unit_price`,
   `billing_detail`, and metadata, and an empty `cost_breakdown`.
4. **Given** `support_type=standard`, **When** `GetProjectedCost` is called,
   **Then** the response is the same as with no tag.

---

### User Story 2 - ElastiCache cluster on extended support (Priority: P2)

The same engineer has an ElastiCache Redis OSS 5 cluster on extended support.
They tag it `support_type=extended`, and the projected cost adds the
per-node extended support fee for every node.

**Why this priority**: ElastiCache extended support is about 80% (Year 1-2)
or 160% (Year 3) of the node rate, so it is a large error when missing. It is
second because fewer stacks run ElastiCache than RDS.

**Independent Test**: Send `GetProjectedCost` for a Redis cluster with
`num_nodes` and `support_type=extended`, and check that the fee equals
fee per node-hour x nodes x 730 and appears in `cost_breakdown`.

**Acceptance Scenarios**:

1. **Given** an ElastiCache descriptor with SKU `cache.r6g.large`,
   `engine=redis`, `num_nodes=2`, and `support_type=extended`, **When**
   `GetProjectedCost` is called in us-east-1, **Then** `cost_per_month` is
   300.76 + 240.90 = 541.66 (node rate $0.206, Year 1-2 fee $0.165 per node
   hour) and `cost_breakdown` is `{compute: 300.76, extended_support: 240.90}`.
2. **Given** the same descriptor with `extended_support_year=3`, **When**
   `GetProjectedCost` is called, **Then** `extended_support` is 481.80
   ($0.33 per node hour).
3. **Given** the same descriptor without `support_type`, **When**
   `GetProjectedCost` is called, **Then** the response is unchanged from
   before this feature.

---

### User Story 3 - Extended support requested but not priceable (Priority: P2)

A resource is tagged `support_type=extended`, but the plugin cannot find a
fee: the RDS engine version is missing, the engine has no extended support
(MariaDB, Oracle, SQL Server), the version has no published fee, or the
ElastiCache engine is Valkey or Memcached. The user still gets the base
estimate, and the billing detail says plainly why the fee is not included.

**Why this priority**: A silent $0 fee looks like a real price. The note keeps
the estimate honest without failing the whole stack over one tag.

**Independent Test**: Send `support_type=extended` with no engine version,
and check that the cost equals the untagged cost, `cost_breakdown` is empty,
and `billing_detail` ends with the reason.

**Acceptance Scenarios**:

1. **Given** an RDS PostgreSQL descriptor with `support_type=extended` and no
   `engine_version`, **When** `GetProjectedCost` is called, **Then**
   `cost_per_month` equals the untagged estimate, `cost_breakdown` is empty,
   and `billing_detail` ends with
   `(extended support not priced: engine_version is required)`.
2. **Given** RDS MySQL with `engine_version=8.4.3` and
   `support_type=extended`, **When** `GetProjectedCost` is called, **Then**
   no fee is added and `billing_detail` says no extended support price is
   published for MySQL 8.4.3 in the pricing year.
3. **Given** an ElastiCache Valkey cluster with `support_type=extended`,
   **When** `GetProjectedCost` is called, **Then** no fee is added and
   `billing_detail` says no extended support price is published for that node
   type and engine.
4. **Given** `support_type=extended` and `extended_support_year=4`, **When**
   `GetProjectedCost` is called, **Then** the call fails with
   `InvalidArgument` and `ERROR_CODE_INVALID_RESOURCE`, naming the accepted
   values `1-2` and `3`.

---

### User Story 4 - Other entry points agree (Priority: P3)

Every RPC that prices RDS or ElastiCache gives an answer consistent with
`GetProjectedCost`.

**Why this priority**: Users compare projected and actual cost. A fee that
shows in one and not the other erodes trust.

**Independent Test**: Call `GetActualCost` and `GetPricingSpec` with the same
tagged descriptor and compare.

**Acceptance Scenarios**:

1. **Given** a tagged RDS or ElastiCache descriptor, **When** `GetActualCost`
   is called for a period, **Then** the actual cost includes the fee pro-rated
   by runtime hours, the same way it includes the instance hours.
2. **Given** a tagged RDS descriptor, **When** `GetPricingSpec` is called,
   **Then** `rate_per_unit` stays the instance hourly rate (equal to
   `GetProjectedCost.unit_price`) and the assumptions list the extended support
   fee per vCPU-hour, the vCPU count, and the pricing year.
3. **Given** an RDS PostgreSQL descriptor (engine `postgres`), **When**
   `GetPricingSpec` is called, **Then** it finds the PostgreSQL instance rate,
   using the same engine resolution as `GetProjectedCost`.

### Edge Cases

- `support_type` is case-insensitive (`Extended`, `EXTENDED`). Only
  `extended` adds a fee. Any other value, `standard` included, behaves as if
  the tag were absent and records no default.
- `extended_support_year` is read only when `support_type=extended`. With
  another support type, an invalid year is ignored, so untagged behavior never
  changes.
- `extended_support_year` accepts `1-2`, `1`, `2` (all mean the Year 1-2 rate)
  and `3`. Surrounding spaces are trimmed. An empty value counts as absent.
- RDS engine versions match the published major version by the longest
  leading run of dotted components: `8.0.35` matches MySQL `8.0`, `13.7`
  matches PostgreSQL `13`, `8.4.3` matches nothing, `9.6.24` matches nothing.
  `8.4` never matches `8.0`.
- RDS with no `engine` tag keeps today's MySQL default for both the instance
  rate and the fee lookup. An engine the plugin does not recognize (for
  example `aurora-postgresql`) is priced as MySQL today with a note; the fee
  is not added for it, and the note says the engine is not supported.
- RDS vCPU comes from the same price-list row that supplies the instance
  rate. SQL Server rows report fewer vCPUs for some classes, which is one more
  reason vCPU is never looked up by instance class alone.
- ElastiCache fee rows exist only for Redis OSS. The fee is the same for every
  Redis version, so ElastiCache does not read `engine_version`.
- Aurora Serverless v2 extended support is billed per ACU-hour. The plugin
  does not price Aurora Serverless v2, so those rows are not indexed.
- The RDS `engineLifecycleSupport` property (enrollment in extended support
  after standard support ends) is not read. Enrollment is not the current
  phase.
- Multi-AZ RDS: the base estimate prices one instance today. The fee follows
  the same rule and is charged for one instance; Multi-AZ stays excluded.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The RDS pricing data MUST index every extended-support row that
  is billed per vCPU-hour, keyed by database engine, engine major version, and
  pricing year (Year 1-2 or Year 3). Rows billed per ACU-hour MUST NOT be
  indexed.
- **FR-002**: The RDS instance index MUST keep the vCPU count of the
  price-list row that supplies each instance rate.
- **FR-003**: The ElastiCache pricing data MUST index every extended-support
  node row, keyed by node type, cache engine, and pricing year. The standard
  node index MUST keep its current contents.
- **FR-004**: Rows MUST be recognized by their price-list attributes (pricing
  year, engine, major version, unit), not by a usage-type prefix, because
  usage types carry a region prefix outside us-east-1.
- **FR-005**: When two rows share an index key, the lower rate MUST win, so
  the result does not depend on map order.
- **FR-006**: RDS and ElastiCache MUST read `support_type` (alias
  `supportType`) and `extended_support_year` (alias `extendedSupportYear`)
  from attributes, then tags. RDS MUST also read `engine_version` (alias
  `engineVersion`).
- **FR-007**: When `support_type` is `extended` (case-insensitive) and a fee
  is found, `GetProjectedCost` MUST add the fee to `cost_per_month`:
  RDS = fee per vCPU-hour x instance vCPU x 730; ElastiCache = fee per node
  hour x node count x 730.
- **FR-008**: When the fee is added, `cost_breakdown` MUST list every
  component of `cost_per_month`: RDS `compute`, `storage`,
  `extended_support`; ElastiCache `compute`, `extended_support`. The values
  MUST sum to `cost_per_month` and pass
  `pluginsdk.ValidateGetProjectedCostResponse`.
- **FR-009**: `unit_price` MUST stay the instance (or node) hourly rate.
- **FR-010**: `billing_detail` MUST name the fee, the pricing year, and the
  vCPU or node count when a fee is added, and MUST name the reason when
  `support_type=extended` but no fee is added.
- **FR-011**: When `extended_support_year` is absent and a fee is added,
  `defaults_applied` MUST record `extended_support_year=1-2`.
- **FR-012**: An `extended_support_year` value outside the accepted set MUST
  fail with `InvalidArgument` and `ERROR_CODE_INVALID_RESOURCE` when
  `support_type=extended`.
- **FR-013**: Without `support_type=extended`, every RDS and ElastiCache
  response MUST be what it was before this feature, including an empty
  `cost_breakdown`. Snapshot tests written before the change MUST pass
  unchanged after it.
- **FR-014**: The plugin MUST NOT infer the support phase from the presence
  of an extended-support price, an engine version, or any lifecycle property.
- **FR-015**: `GetActualCost` MUST include the fee, because it prices from the
  same estimators.
- **FR-016**: `GetPricingSpec` for RDS MUST resolve the engine the same way
  `GetProjectedCost` does, and MUST list the fee in its assumptions when it is
  added. Its `rate_per_unit` MUST stay the instance hourly rate.
- **FR-017**: A region-data test MUST fail when the embedded RDS or
  ElastiCache data has no extended-support rows for either pricing year.
- **FR-018**: README MUST list `support_type`, `extended_support_year`, and
  `engine_version` for RDS and ElastiCache, with their accepted values and
  defaults.

### Out of Scope

- Choosing the support phase from the version and support dates (#512).
- Pricing by license model and a `license` breakdown key (#511). The RDS
  instance index changes here leave that index's key alone for #511.
- `EstimateCost` for RDS and ElastiCache: it returns $0 for both today, and
  `EstimateCostResponse` has no breakdown field in finfocus-spec v0.7.13.
- `GetPricingSpec` for ElastiCache: it is unsupported today and stays so.
- Recommendations that account for the fee (for example Redis to Valkey
  savings on extended support).
- Aurora (provisioned and Serverless v2) extended support, because the plugin
  does not price Aurora instances.

### Key Entities

- **Extended support year**: `1-2` or `3`. Maps to the price list's
  `Year 1, Year 2` / `Year 3` (RDS) and `Yr1_Yr2` / `Yr3` (ElastiCache).
- **RDS extended support rate**: engine, engine major version, pricing year,
  and a rate per vCPU-hour.
- **ElastiCache extended support rate**: node type, cache engine, pricing
  year, and a rate per node hour.
- **RDS instance vCPU**: the vCPU count of the price-list row behind the
  indexed instance rate.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: For a tagged RDS PostgreSQL 11 db.m5.large in us-east-1, the
  projected fee matches the AWS published rates to the cent
  ($146.00 Year 1-2, $292.00 Year 3).
- **SC-002**: For a tagged 2-node cache.r6g.large Redis cluster in us-east-1,
  the fee matches the AWS published rates to the cent ($240.90 Year 1-2,
  $481.80 Year 3).
- **SC-003**: 100% of untagged RDS and ElastiCache snapshot cases return the
  same response as before the feature.
- **SC-004**: Every response that carries a breakdown passes the SDK's
  response validation.
- **SC-005**: The us-east-1 region build indexes RDS extended-support rates
  for at least MySQL and PostgreSQL in both pricing years, and ElastiCache
  rates for Redis in both pricing years.

## Assumptions

- Year 1-2 is the default pricing year. It is the first phase a version
  enters, and it is the lower rate, so an unstated year understates rather
  than overstates. The default is recorded in `defaults_applied`.
- The fee is billed for the same 730 hours a month as the instance or node.
- The pinned finfocus-spec is v0.7.13. `GetProjectedCostResponse` has
  `cost_breakdown` (field 15). The plugin fills no breakdown keys today, so the
  proto's recommended names (`compute`, `storage`) are used for the base
  components, plus the new `extended_support`.
- No new embedded file is needed: the rates are already in the RDS and
  ElastiCache price lists, so the embed template and fallback embeds do not
  change.
