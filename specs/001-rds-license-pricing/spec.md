# Feature Specification: RDS License Model, Engine Edition, and SQL Server License Pricing

**Feature Branch**: `001-rds-license-pricing`
**Created**: 2026-12-03
**Status**: Draft
**Input**: GitHub issue #511 (epic rshade/finfocus#2384), "price RDS and EC2
by the license model the resource declares", with the scope revised in the
issue comment of 2026-12-03: one change stacked on #510
(`001-extended-support-pricing`) that fixes RDS engine names, prices the
declared `licenseModel`, and adds the SQL Server license fee on unbundled
instance classes.

## Background

The plugin prices an RDS instance from one Price List row per instance class
and engine. Three gaps make SQL Server and Oracle estimates wrong:

1. **Engine names.** The engine values sent by AWS and by the Pulumi and
   Terraform providers carry an edition: `oracle-ee`, `oracle-se2-cdb`,
   `sqlserver-se`, `sqlserver-ee`, `sqlserver-web`, `db2-se`. Today the
   plugin recognizes only `oracle`, `oracle-se2`, `sqlserver`,
   `sqlserver-ex`, and `sql-server`, so it prices the rest as MySQL with an
   "engine defaulted" note. Recommendations use a second engine map that
   returns lower-case names, so they never find an RDS price in the embedded
   data (#510 task T040, reproduced on that branch).
2. **License model.** The index keeps one row per class and engine. It prefers
   License included and drops Bring your own license (BYOL), so an Oracle
   instance declared `licenseModel: bring-your-own-license` is priced with
   the license. In us-east-1, 48 Oracle Standard Two classes have both rows,
   and the License included rate is 2 to 2.6 times the BYOL rate
   (`db.m5.large`: 0.438 vs 0.171 USD per hour).
3. **SQL Server on unbundled classes.** From the 7th generation on (m7i, r7i,
   m8i, r8i, m8a, r8a, m8id, r8id, x2m), AWS bills the RDS for SQL Server
   instance and the license separately.
   - **Instance rows:** in the AmazonRDS offer these carry
     `unbundledLicensing: "TRUE"` and an instance-only rate. `db.m7i.xlarge`
     is 0.356 for every edition, the same as MySQL.
   - **License rates:** AWS publishes them per vCPU-hour in a separate Price
     List offer, `AmazonRDSOCPULicenseFees`. Each rate is keyed by the same
     `operation` code as the instance row.
   - **The gap:** the plugin does not read that offer, so these estimates
     leave out the license.

Core already sends `licenseModel`. Pulumi properties and Terraform
attributes (camel-cased by core) reach the plugin as both an attribute and a
tag. EC2 license models are not part of this feature, because no EC2
resource property carries one.

## Clarifications

### Session 2026-12-03

- Q: Is the SQL Server license billed on the row's vCPU count, or on at least
  4 vCPUs (Microsoft's minimum) for the six 2-vCPU unbundled classes? → A: No
  primary source settles it.
  - The AWS pricing page and the Optimize CPU guides say "Microsoft charges
    for a minimum of 4 vCPUs for SQL Server licenses, so you are unable to
    reduce the number of vCPUs for these instances". That sentence explains
    why instances with 4 vCPUs or fewer cannot be reduced. It does not say
    that a 2-vCPU instance is billed for 4.
  - The Price List row and the pricing page data both list `db.m7i.large`
    with 2 vCPUs, and the fee is per vCPU-hour.
  - Bill the row's vCPU count. On classes whose row has fewer than 4 vCPUs,
    `billing_detail` says the Microsoft 4-vCPU minimum may apply.
- Q: When is `cost_breakdown` filled? → A: Whenever a license share is known,
  whether or not a license model was declared, and also when the #510
  extended-support fee is added. This amends #510 FR-013 for those responses
  (FR-017 below).
- Q: Does `unit_price` include the unbundled license? → A: Yes. `unit_price`
  is the instance rate plus the per-vCPU SQL Server and Windows license
  fees, so it compares with bundled classes, whose rate already contains the
  license. The split is in `cost_breakdown` (`compute` and `license`).
- Q: Is Aurora in scope? → A: No. Aurora stays on the MySQL fallback, as #510
  left it.
- Q: Should the parser keep only `InstanceUsage` rows and drop `UnusedBox`
  rows? → A: No filter: it would add region-prefix risk. Selection prefers
  the `InstanceUsage` row instead, because `UnusedBox` twins lack
  `unbundledLicensing` (research R4, amended in commit 3).
  - With RDS Custom rows excluded (the existing rule), every `UnusedBox` row
    has the same rate as its `InstanceUsage` twin (us-east-1, 2026-12-02).
  - Each engine, class, license model, and edition has exactly one
    `InstanceUsage` row.
  - An earlier claim that 10 Oracle keys differed was wrong: it counted
    Custom rows.
- Q: What happens with an unrecognized `licenseModel` value? → A: A
  broken or ambiguous config gets a clear warning, never a silent guess
  (team-lead decision, from the user's rule). The default model is used, and
  `billing_detail` says the value was not recognized. A warning is logged
  with the field name. An empty value or the Pulumi unknown placeholder
  stays silent.
- Q: How is a declared model with no price handled (for example `oracle-ee`
  with `license-included`, which AWS does not sell)? → A: The estimator
  returns its existing `PricingUnavailableError`, as it does today for a
  class with no price. That is not an RPC error: `GetProjectedCost` answers
  $0 with a `billing_detail` naming the model, engine, edition, and class,
  and `GetActualCost` returns empty results so core can fall back. It never
  falls back to another model.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - SQL Server and Oracle engines priced as themselves (Priority: P1)

A platform engineer runs FinFocus against a stack with an RDS
`sqlserver-se` instance and an `oracle-ee` instance. Each is priced from its
own engine and edition, not as MySQL, and the billing detail no longer says
the engine was defaulted.

**Why this priority**: It is a correctness bug that affects every SQL Server
SE/EE/Web, Oracle EE, CDB, and Db2 instance today, with or without a
license model. A `db.m6i.xlarge` SQL Server Standard instance is reported at
249.66 USD a month instead of 893.52.

**Independent Test**: Send `GetProjectedCost` for `sqlserver-se` on
`db.m6i.xlarge` and check the SQL Server Standard rate and an engine-specific
billing detail.

**Acceptance Scenarios**:

1. **Given** SKU `db.m6i.xlarge`, `engine=sqlserver-se`, and no storage
   tags, **When** `GetProjectedCost` is called in us-east-1, **Then**
   `cost_per_month` is 893.52 + 2.30 = 895.82 (1.224 USD per hour, 20 GB
   gp2 default), and `billing_detail` names SQL Server Standard without
   "engine defaulted to MySQL".
2. **Given** SKU `db.r5.large` and `engine=oracle-ee`, **When**
   `GetProjectedCost` is called, **Then** the rate is the Oracle Enterprise
   BYOL rate, 0.233 USD per hour (AWS sells no License included Oracle
   Enterprise), not the MySQL rate of 0.24.
3. **Given** `engine=sqlserver-web` on `db.m5.large`, **When**
   `GetProjectedCost` is called, **Then** the rate is SQL Server Web,
   0.311 USD per hour.
4. **Given** `engine=oracle-se2-cdb`, **When** priced, **Then** it is priced
   exactly as `oracle-se2`.
5. **Given** `engine=mysql`, `postgres`, or no engine, **When** priced,
   **Then** the response is unchanged from before this feature.
6. **Given** an RDS MySQL `db.m5.large` and the us-east-1 embedded data,
   **When** `GetRecommendations` is called, **Then** it finds real prices,
   and its results include the Graviton migration to `db.m6g.large`
   ((0.171 - 0.152) x 730 = 13.87 USD a month). Today it returns nothing,
   because the lookup uses a lower-case engine name.

---

### User Story 2 - Declared license model (Priority: P1)

The engineer's Oracle Standard Two instance runs on licenses the company
already owns, so the Pulumi program sets
`licenseModel: bring-your-own-license`. The estimate uses the BYOL rate.
Without a declared model the estimate keeps today's default, License
included, and the cost breakdown shows how much of it is the license.

**Why this priority**: It is the headline of #511. A BYOL Oracle instance is
overstated by more than half today.

**Independent Test**: Price the same `oracle-se2` descriptor with and without
`licenseModel: bring-your-own-license` and compare rates and breakdowns.

**Acceptance Scenarios**:

1. **Given** `db.m5.large`, `engine=oracle-se2`, and no `licenseModel`,
   **When** `GetProjectedCost` is called in us-east-1, **Then**
   `cost_per_month` is 319.74 + 2.30 = 322.04, `unit_price` is 0.438, and
   `cost_breakdown` is `{compute: 124.83, license: 194.91, storage: 2.30}`.
2. **Given** the same descriptor with `licenseModel=license-included`,
   **When** priced, **Then** the result is the same as scenario 1, except
   that the billing detail does not mark the model as defaulted.
3. **Given** the same descriptor with
   `licenseModel=bring-your-own-license`, **When** priced, **Then**
   `cost_per_month` is 124.83 + 2.30 = 127.13, `unit_price` is 0.171, and
   `cost_breakdown` is empty.
4. **Given** `engine=oracle-ee` and `licenseModel=license-included`,
   **When** `GetProjectedCost` is called, **Then** it returns
   `cost_per_month` 0 and a `billing_detail` that names `license-included`,
   Oracle, Enterprise, and the class, and `GetActualCost` returns empty
   results.
5. **Given** `licenseModel` set to an empty value or the Pulumi unknown
   placeholder `04da6b54-80e4-46f7-96ec-b56ff0331ba9`, **When** priced,
   **Then** the result equals scenario 1. **Given** an unrecognized value
   such as `byol`, **Then** the price equals scenario 1, and
   `billing_detail` adds `licenseModel "byol" not recognized; default
   license model used`.
6. **Given** the model only as the tag `license_model`, or as the attribute
   `licenseModel` with a different tag value, **When** priced, **Then** the
   tag is read in the first case and the attribute wins in the second.

---

### User Story 3 - SQL Server license on unbundled classes (Priority: P1)

The engineer moves SQL Server Standard from `db.m6i.2xlarge` to
`db.m7i.2xlarge`. The estimate includes the SQL Server and Windows license
fees that AWS bills per vCPU-hour on the new class, so the comparison with
the bundled class is fair.

**Why this priority**: Without the license, every 7th-generation-and-later
SQL Server estimate is about 2 to 3 times too low. The engine fix in User
Story 1 does not change those numbers, because the instance-only rate
equals MySQL.

**Independent Test**: Price `sqlserver-se` on `db.m7i.2xlarge` and check
that `unit_price` is the instance rate plus vCPU x (SQL Server license +
Windows license).

**Acceptance Scenarios**:

1. **Given** `db.m7i.2xlarge` and `engine=sqlserver-se`, **When**
   `GetProjectedCost` is called in us-east-1, **Then** `unit_price` is
   0.712 + 4 x (0.12 + 0.046) = 1.376, `cost_per_month` is
   1004.48 + 2.30 = 1006.78, and `cost_breakdown` is
   `{compute: 519.76, license: 484.72, storage: 2.30}`.
2. **Given** the same descriptor with `engine=sqlserver-ee`, **When** priced,
   **Then** `unit_price` is 0.712 + 4 x (0.375 + 0.046) = 2.396.
3. **Given** `sqlserver-se` with `licenseModel=bring-your-own-media`,
   **When** priced, **Then** only the Windows fee is added:
   `unit_price` 0.712 + 4 x 0.046 = 0.896, `license` 134.32.
4. **Given** `engine=sqlserver-dev-ee` on `db.m7i.2xlarge`, **When** priced,
   **Then** the Enterprise Developer row is used and only the Windows fee is
   added.
5. **Given** `db.m7i.large` (2 vCPUs in the row) and `sqlserver-se`,
   **When** priced, **Then** `unit_price` is 0.178 + 2 x 0.166 = 0.510, and
   `billing_detail` says the Microsoft 4-vCPU license minimum may apply.
6. **Given** the license offer is missing from the build, or has no rate for
   the row's `operation`, **When** an unbundled SQL Server row is priced,
   **Then** the instance-only rate is used, `cost_breakdown` has no
   `license`, and `billing_detail` says the SQL Server license is billed
   separately and is not included.
7. **Given** SQL Server on a bundled class (`db.m6i.xlarge`), **When**
   priced, **Then** no fee is added and no `license` key is reported. The
   bundled rate already contains the license, and no license-free twin exists
   for that edition.

---

### User Story 4 - Other entry points agree (Priority: P2)

`GetPricingSpec`, `GetActualCost`, and recommendations price an RDS
instance the same way `GetProjectedCost` does.

**Why this priority**: Users compare these numbers. A disagreement erodes
trust in all of them.

**Independent Test**: Call each RPC with the same descriptors used in User
Stories 1 to 3 and compare.

**Acceptance Scenarios**:

1. **Given** any descriptor from User Stories 1 to 3 that
   `GetProjectedCost` prices, **When** `GetPricingSpec` is called, **Then**
   `rate_per_unit` equals
   `GetProjectedCost.unit_price`, and the assumptions name the engine,
   edition, and license model. On unbundled classes they also name the
   license fee and vCPU count.
2. **Given** the same descriptors, **When** `GetActualCost` is called for a
   period, **Then** it prices from the same rate, including the license fee.
3. **Given** SQL Server Standard on `db.m6i.xlarge`, **When**
   `GetRecommendations` suggests the `db.m7i.xlarge` upgrade, **Then** both
   sides include the license (1.224 vs 1.020 USD per hour). The savings are
   148.92 USD a month, not the 633.64 that a compute-only comparison would
   claim.
4. **Given** a BYOL Oracle instance, **When** a recommendation is priced,
   **Then** the target uses the BYOL rate too. A target class with no BYOL
   row is skipped.

### Edge Cases

- Engine values are case-insensitive and trimmed. `custom-*` engines (RDS
  Custom) are not recognized; RDS Custom rows are never indexed.
- `oracle` and `sqlserver` without an edition keep today's default rank:
  - license model: License included, then Marketplace, then no license
    required, then BYOL;
  - edition: Standard or Standard Two before other editions.
- `general-public-license` and `postgresql-license` are accepted and change
  nothing.
- Db2 BYOL and Marketplace rates are equal in today's data, so a declared Db2
  model selects the matching row but does not change the price.
- A declared model that does not apply to the engine (for example
  `bring-your-own-media` on Oracle) is a declared model with no matching row,
  so it gets the pricing-unavailable response (FR-007).
- `cost_breakdown` never contains `license: 0`; the key is left out instead.
- `engine=oracle` or `engine=sqlserver` with no edition on an unbundled
  class gains the license fee and a breakdown. That is the change FR-017
  allows, not a regression.
- GovCloud's license offer has no Developer-edition rows (8 products, against
  10 elsewhere). A Developer row there falls under FR-011's note.
- With `support_type=extended` (#510), the breakdown carries `compute`,
  `storage`, `license` (when known), and `extended_support`, and still sums to
  `cost_per_month`.
- Multi-AZ: the plugin prices one Single-AZ instance today, so
  `windowslicensemultiplier` is 1 for every priced row. The value is read from
  the row anyway.
- A user's Optimize CPU settings (`coreCount`, `threadsPerCore`) are not read.
  The billed vCPU count is the row's default.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: One engine resolver MUST map an RDS engine value to a Price
  List engine and edition, and MUST be used by `GetProjectedCost`,
  `GetActualCost`, `GetPricingSpec`, and RDS recommendations.
  - It MUST recognize `mysql`, `postgres`, `postgresql`, `mariadb`,
    `oracle-ee`, `oracle-ee-cdb`, `oracle-se2`, `oracle-se2-cdb`,
    `sqlserver-ee`, `sqlserver-se`, `sqlserver-ex`, `sqlserver-web`,
    `sqlserver-dev-ee`, `db2-se`, `db2-ae`, and `db2-ce`.
  - It MUST also recognize the legacy aliases recognized today.
- **FR-002**: An unrecognized or absent engine MUST keep today's behavior:
  priced as MySQL, with the "engine defaulted" note and `defaults_applied`
  entry.
- **FR-003**: The RDS instance index MUST keep every eligible variant of an
  instance class and engine (license model and edition).
  - Each variant holds its rate, vCPU count, `operation`, unbundled flag, and
    Windows license multiplier.
  - The existing eligibility rules MUST stay as they are: Single-AZ, AWS
    Region, not Custom, not I/O-Optimized, and an hourly on-demand price.
- **FR-004**: A lookup with no declared edition or license model MUST select
  the variant today's ranking selects, at the same instance rate. MySQL,
  PostgreSQL, and MariaDB responses are then unchanged. Oracle and SQL
  Server responses change only as FR-008, FR-013, FR-014, and FR-017
  allow.
- **FR-005**: Variant selection MUST be deterministic: rank, then an
  `InstanceUsage` row before an `UnusedBox` twin, then rate, then SKU.
- **FR-006**: The plugin MUST read `licenseModel` (alias `license_model`)
  from attributes, then tags.
  - It MUST accept `license-included`, `bring-your-own-license`,
    `bring-your-own-media`, `marketplace-license`, `general-public-license`,
    and `postgresql-license`, case-insensitive.
  - An empty value and the Pulumi unknown placeholder
    `04da6b54-80e4-46f7-96ec-b56ff0331ba9` MUST mean "not declared", with no
    note and no log.
  - Any other value MUST keep the default model, MUST add the
    `billing_detail` note `licenseModel "<value>" not recognized; default
    license model used`, and MUST log a warning that names the field. The
    descriptor's attributes MUST NOT be logged. This note replaces the
    FR-008 "defaulted" note, and FR-008's `defaults_applied` entry is still
    recorded.
- **FR-007**: A declared model with no matching variant MUST take the
  existing pricing-unavailable path (`PricingUnavailableError`):
  `GetProjectedCost` returns $0 with a `billing_detail` naming the model,
  engine, edition, and class, and `GetActualCost` returns empty results.
  `GetPricingSpec` MUST use its existing not-found spec (zero rate), with an
  assumption that names the model. No path falls back to another model.
- **FR-008**: For Oracle, SQL Server, and Db2, `billing_detail` MUST name
  the engine edition and the license model used. It MUST mark the model as
  defaulted only when the lookup applied no license model filter (none
  declared, the placeholder, an unrecognized value, or a value that filters
  nothing such as `general-public-license`) and the class, engine, and
  selected edition have more than one model in the data (`oracle-ee` has only BYOL,
  so nothing is defaulted). A defaulted model MUST also be recorded in
  `defaults_applied` as `license_model`. MySQL, PostgreSQL, and MariaDB
  detail strings and metadata MUST NOT change.
- **FR-009**: The plugin MUST embed the `AmazonRDSOCPULicenseFees` offer for
  every region binary, unfiltered. It MUST index the offer's SQL Server and
  Windows per-vCPU-hour rates by `operation`, matching usage types after the
  region prefix.
- **FR-010**: For a selected variant with `unbundledLicensing` true, the
  hourly rate MUST be instance rate + vCPU x SQL Server license rate +
  vCPU x Windows license rate x Windows license multiplier.
  - It uses the variant's own vCPU count and `operation`.
  - A missing SQL Server rate counts as zero, because BYOM and Developer pay
    only the Windows fee.
- **FR-011**: When the unbundled license rate cannot be found, the estimate
  MUST use the instance-only rate and say in `billing_detail` that the SQL
  Server license is billed separately and is not included.
- **FR-012**: When the selected variant has fewer than 4 vCPUs and an
  unbundled license is added, `billing_detail` MUST say that the Microsoft
  4-vCPU license minimum may apply.
- **FR-013**: `unit_price` MUST be the full hourly rate, license included,
  and `GetPricingSpec.rate_per_unit` MUST equal it. This amends #510 FR-009
  and FR-016: "the instance hourly rate" there now includes the unbundled
  license fee. The extended-support fee stays out of both, as #510 requires.
- **FR-014**: `cost_breakdown.license` MUST be reported when a license share
  is known. A zero license MUST NOT be reported. The license share is either:
  - the unbundled license fee; or
  - for a License included variant with a same-class, same-edition BYOL
    variant at a strictly lower rate, the difference between the two rates
    x 730.

  `compute` is then the rest of the instance cost.
- **FR-015**: Every response with a breakdown MUST list all components,
  sum to `cost_per_month`, and pass
  `pluginsdk.ValidateGetProjectedCostResponse`.
- **FR-016**: RDS recommendations MUST compare full hourly rates (license
  included) on both sides. The current class MUST use the declared license
  model, and the target MUST use the edition and license model of the
  current class's selected row.
  - Lookups use the Price List engine and edition from FR-001.
  - The `engine` value in `current_config`, `recommended_config`, the
    description, and the reasoning MUST stay the lower-case engine family
    reported today (`mysql`, `postgresql`, `oracle`, `sqlserver`, ...).
  - Graviton eligibility MUST be decided on that same family, so the
    Graviton alternative line in a generation-upgrade reasoning is kept.
- **FR-017**: This feature amends #510 FR-013.
  - RDS responses whose selected variant has a known license share gain
    `cost_breakdown` `{compute, storage, license}`.
  - Every other RDS and ElastiCache response without
    `support_type=extended` MUST stay as it was.
  - #510's snapshot tests MUST pass unchanged.
- **FR-018**: Responses priced with the license offer MUST report the older
  publication date of the RDS and license offers as `pricing_as_of`.
  `GetPluginInfo` MUST list `pricing_version.rdslicense`.
- **FR-019**: A region-data test MUST fail when an embedded License included
  row with `unbundledLicensing` true has no license rate.
- **FR-020**: README, `CLAUDE.md`, and `ROADMAP.md` MUST document:
  - the engine values;
  - `licenseModel` and its values;
  - the unbundled license fee;
  - the $0 pricing-unavailable response for an unsold model;
  - what is out of scope.

### Out of Scope

- EC2 license models (Windows BYOL). No EC2 resource property carries one.
  The `AmazonEC2OCPULicenseFees` offer exists and may show a similar gap on
  EC2; that is a separate question.
- Aurora engines (MySQL fallback, unchanged).
- Multi-AZ pricing and the Multi-AZ license split.
- Optimize CPU settings (`coreCount`, `threadsPerCore`).
- Skipping the Pulumi unknown placeholder for every attribute in the shared
  input lookup. This feature treats it as "not declared" for `licenseModel`
  only.
- `EstimateCost` for RDS (it returns $0 today).

### Key Entities

- **RDS engine**: a Price List engine (`Oracle`, `SQL Server`, `Db2`, ...)
  and an edition (`Enterprise`, `Standard Two`, `Standard`, `Web`,
  `Express`, `Enterprise Developer`, `Advanced`, `Community`, or none).
- **RDS instance variant**: one eligible Price List row for a class and
  engine. It holds a license model, edition, hourly rate, vCPU, `operation`,
  unbundled flag, Windows license multiplier, and rank.
- **License model**: the declared `licenseModel` value, mapped to the Price
  List names `License included`, `Bring your own license`,
  `Bring your own media`, and `Marketplace`.
- **RDS license fee**: per `operation`, a SQL Server license rate and a
  Windows license rate per vCPU-hour, from `AmazonRDSOCPULicenseFees`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In us-east-1, `sqlserver-se` on `db.m7i.2xlarge` is priced at
  1.376 USD per hour, matching the published instance and license rates to
  the cent.
- **SC-002**: In us-east-1, `oracle-se2` on `db.m5.large` is priced at 0.438
  USD per hour with no model, and 0.171 with `bring-your-own-license`.
- **SC-003**: No recognized SQL Server, Oracle, or Db2 engine value is priced
  as MySQL.
- **SC-004**: 100% of #510's snapshot cases and the MySQL and PostgreSQL
  cases return the same response as before.
- **SC-005**: Every response with a breakdown passes the SDK's response
  validation.
- **SC-006**: Every unbundled License included SQL Server row in the
  us-east-1 build resolves a license rate.

## Assumptions

- The license fee offer is small (about 14 KB per region) and published for
  all 12 plugin regions, GovCloud included (checked 2026-12-03). It is
  non-critical: if it fails to load, the plugin starts and FR-011 applies.
- The billed vCPU count is the Price List row's `vcpu`. That count already
  reflects RDS's default of disabling simultaneous multithreading on 2xlarge
  and larger Intel classes (`db.m7i.2xlarge`: 4 vCPU for SQL Server, 8 for
  MySQL).
- The license is billed for the same 730 hours a month as the instance.
- The pinned finfocus-spec is v0.7.13. `cost_breakdown` lists `license` among
  its recommended keys. The spec has no license-model field, and no metadata
  key stands in for one.
- Accepted `licenseModel` and engine values follow the AWS
  `CreateDBInstance` API reference, checked 2026-12-03.
