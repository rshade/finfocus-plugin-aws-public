# Research: RDS License Model, Engine Edition, and SQL Server License Pricing

All findings were checked on 2026-12-03 against branch
`001-extended-support-pricing` at `170e70a` (#510, rebased on #514) and the
embedded us-east-1 RDS price list (`publicationDate` 2026-12-02T14:22:57Z).
"Eligible rows" means the rows `parseRDSPricing` keeps today: product family
"Database Instance", Single-AZ, AWS Region, not RDS Custom, not I/O-Optimized,
with an hourly on-demand price.

## R1. Core already delivers `licenseModel`

- **Decision**: Read `licenseModel` from the descriptor. Core needs no change.
- **Evidence** (finfocus core `origin/main` 43a32816, read only):
  - Pulumi properties are outputs merged with inputs
    (`internal/ingest/map_resource.go:31`).
  - `BuildAttributes` (`internal/engine/attributes.go:31`) uses a denylist
    (credential-like names, `__*`, `ref*`, secrets). `licenseModel` passes.
  - `ConvertToProto` (`internal/engine/engine.go:2238`) also sends the
    properties as tags.
  - Terraform `license_model` arrives as `licenseModel`, because plan and
    state keys pass through `convertKeysRecursive`
    (`internal/ingest/terraform_plan.go:384`).
- **Consequence**: `pricingTags` already overlays the attribute, so the
  plugin can read the value today. The `license_model` alias helps only
  hand-written tags.
- **Unknown values**: `BuildAttributes` keeps Pulumi unknowns.
  `PrepareProjectedDescriptor` strips the sentinel
  `04da6b54-80e4-46f7-96ec-b56ff0331ba9` from tags only, so the attribute can
  carry it on a create preview. The allow-list in FR-006 treats it as "not
  declared".

## R2. Engine values

- **Decision**: One resolver, keyed by the AWS `CreateDBInstance` `Engine`
  values, returning a Price List engine and an edition (data-model.md,
  "Engine table").
- **Evidence**:
  - The AWS API reference lists `aurora-mysql`, `aurora-postgresql`,
    `custom-*`, `db2-ae`, `db2-ce`, `db2-se`, `mariadb`, `mysql`,
    `oracle-ee`, `oracle-ee-cdb`, `oracle-se2`, `oracle-se2-cdb`,
    `postgres`, `sqlserver-dev-ee`, `sqlserver-ee`, `sqlserver-se`,
    `sqlserver-ex`, and `sqlserver-web`.
  - #510's `engineNormalization` (`internal/plugin/projected.go:204`) knows
    only `mysql`, `postgres`, `postgresql`, `mariadb`, `oracle`,
    `oracle-se2`, `sqlserver`, `sqlserver-ex`, and `sql-server`. Everything
    else falls back to MySQL with the "engine defaulted" note.
  - `normalizeRDSEngine` (`internal/plugin/recommendations.go:577`) knows
    more names but returns lower-case values (`oracle`, `sqlserver`,
    `mysql`). The index is keyed by Price List names (`Oracle`,
    `SQL Server`, `MySQL`), so every recommendation lookup misses on real
    data. #510 task T040 recorded this and reproduced it on its branch.
- **Recommendation output**: `current_config` and `recommended_config` show
  the lower-case family today. FR-016 keeps that value, so only the lookup
  key changes. `rdsGravitonSupportedEngines` is keyed by the lower-case
  family. `recommendations.go:612` lower-cases the engine before the check,
  but `:664` does not, so the plan keeps the family string for both checks.
- **Aurora**: stays on the MySQL fallback (team-lead decision).
  `aurora-*` values are not added to the resolver.

## R3. License models and editions in the data

Eligible us-east-1 rows, one `InstanceUsage` row per key:

| Engine | License model | Edition | Classes |
| --- | --- | --- | --- |
| Oracle | Bring your own license | Enterprise | 256 |
| Oracle | Bring your own license | Standard Two | 151 |
| Oracle | License included | Standard Two | 48 |
| SQL Server | License included | Enterprise / Standard / Web / Express | 158 / 136 / 85 / 8 |
| SQL Server | Bring your own media | Enterprise / Standard | 75 / 54 |
| SQL Server | Bring your own media | Enterprise Developer / Standard Developer | 97 / 54 |
| Db2 | Bring your own license | Advanced / Standard / Community | 80 / 42 / 4 |
| Db2 | Marketplace | Advanced / Standard | 80 / 42 |
| MySQL, MariaDB, PostgreSQL | No license required | none | 305 / 297 / 305 |

- **Oracle**: License included exists only for Standard Two. On the 48
  classes with both models, License included is 2 to 2.6 times BYOL
  (`db.m5.large` 0.438 vs 0.171; `db.r5.large` 0.482 vs 0.233;
  `db.r6i.2xlarge` 1.928 vs 0.932). Enterprise and Standard Two BYOL rates
  are equal on 149 of 151 shared classes. The two that differ (`*.metal-96xl`)
  differ by less than 0.001.
- **SQL Server**: there are no BYOL rows. Bring your own media equals License
  included on every class that has both, and those classes are all unbundled
  (R5).
- **Db2**: BYOL equals Marketplace on all 122 shared pairs.
- **Default rank** (`rdsInstanceVariantRank`, `internal/pricing/client.go`):
  - license: License included 0, Marketplace 1, no license 2, other
    (including BYOL and BYOM) 3;
  - edition: Standard, Standard Two, or none 0, other 1;
  - rank = license x 2 + edition, then the lower rate.

  FR-004 keeps this as the order when nothing is declared.
- **`sqlserver-ex`**: today it maps to `SQL Server` with no edition, so the
  rank picks Standard when the class has it. On `db.t3.xlarge` that is 1.044
  instead of the Express rate, 0.35. On smaller t-classes with no Standard
  row, the lower rate wins and Express is picked by accident (`db.t3.medium`
  0.088). With an edition, Express is always picked. The PR body lists this
  as a price change.

## R4. `UnusedBox` rows need no filter, but must lose the tie-break

- **Decision**: Keep the current eligibility rules. Add no `InstanceUsage`
  filter. Prefer the `InstanceUsage` row over its `UnusedBox` twin in
  variant selection, right after rank.
- **Amended during implementation (commit 3)**: the twins are not identical.
  No `UnusedBox` row carries `unbundledLicensing` (0 of 2,355). With equal
  rank and rate, the SKU tie-break picked the `UnusedBox` twin for 158
  unbundled SQL Server keys, so those classes looked bundled and lost the
  license fee (`db.m7i.large` Standard: 0.178/hr instead of 0.510/hr). A
  preference fixes that without dropping rows, so a region whose usage types
  differ loses no data.
- **Evidence**: Among eligible rows there are 2,469 `InstanceUsage` and
  2,355 `UnusedBox` rows.
  - Every `UnusedBox` row has the same rate as its `InstanceUsage` twin.
  - No key has only an `UnusedBox` row.
  - No key has more than one `InstanceUsage` row.
- **Correction**: the #511 issue comment (2026-12-03) said 10 Oracle BYOL
  keys priced `UnusedBox` below `InstanceUsage`. That extraction did not
  exclude RDS Custom (`deploymentModel: Custom`) rows. The parser already
  drops those rows, so the claim does not apply. Team lead was told on
  2026-12-03.

## R5. Unbundled SQL Server classes

- **Finding**: 83 License included SQL Server classes carry
  `unbundledLicensing: "TRUE"`: the m7i, r7i, m8i, r8i, m8id, r8id, m8a, r8a,
  and x2m families. That is 431 Single-AZ and 391 Multi-AZ rows. Their rate is
  the instance only:
  - `db.m7i.xlarge` is 0.356 for every edition, BYOM, and Developer, the same
    as MySQL;
  - bundled `db.m6i.xlarge` SQL Server Standard is 1.224.
- **`windowslicensemultiplier`**: 1 on Single-AZ rows, 2 on Multi-AZ rows.
- **vCPU**: the SQL Server row's `vcpu` is half of MySQL's from 2xlarge up
  (`db.m7i.2xlarge` 4 vs 8) and equal below. This matches RDS disabling
  simultaneous multithreading by default on 2xlarge and larger Intel classes.
- **Six classes have 2 vCPUs**: `db.m7i.large`, `db.r7i.large`,
  `db.m8i.large`, `db.r8i.large`, `db.m8a.large`, and `db.r8a.large`.

## R6. Where AWS publishes the license fee

- **Decision**: Embed the `AmazonRDSOCPULicenseFees` Price List offer per
  region and join it on `operation`.
- **Evidence**:
  - The public offer index lists `AmazonRDSOCPULicenseFees` (and
    `AmazonEC2OCPULicenseFees`).
  - The us-east-1 file is 13,948 bytes, `publicationDate`
    2026-11-20T22:40:14Z, with 10 products, all
    `productFamily: "Optimized License"`.
  - Each product's attributes are `databaseEdition`, `licenseType`,
    `usagetype`, and `operation`.
  - Rates in us-east-1, USD per vCPU-hour:

    | Edition | `operation` | SQLServerLicenseUsage | WindowsOSLicenseUsage |
    | --- | --- | --- | --- |
    | Enterprise | `CreateDBInstance:0015` | 0.375 | 0.046 |
    | Standard | `CreateDBInstance:0012` | 0.12 | 0.046 |
    | Web | `CreateDBInstance:0011` | 0.017 | 0.046 |
    | Enterprise - BYOM | `CreateDBInstance:0053` | none | 0.046 |
    | Standard - BYOM | `CreateDBInstance:0052` | none | 0.046 |
    | Enterprise Developer | `CreateDBInstance:0051` | none | 0.046 |
    | Standard Developer | `CreateDBInstance:0050` | none | 0.046 |

  - eu-west-1 has the same rates with the `EU-` usage-type prefix.
  - All 12 plugin regions appear in the offer's region index.
  - us-gov-west-1 has 8 products. Its usage types carry the `UGW1-` prefix,
    and it has no Developer rows (`:0050`, `:0051`).
  - The generator's URL pattern
    (`.../offers/v1.0/aws/%s/current/%s/index.json`) returns HTTP 200 for
    us-east-1 and us-gov-west-1.
- **Join**: the RDS instance row's `operation` matches the license row's.
  For example, `db.m7i.xlarge` SQL Server Standard License included is
  `CreateDBInstance:0012`.
- **Alternatives rejected**:
  - A "license excluded" note only. It would leave every unbundled estimate
    2 to 3 times low while the rates are public. It stays as the degraded
    path (FR-011).
  - Hard-coded rates. They break the "no dummy data" rule and drift per
    region.

## R7. Formula and the 4-vCPU minimum

- **Formula** (Single-AZ, the only deployment the plugin prices):

  ```text
  hourly = instance_rate
         + vcpu x sql_license_rate(operation)
         + vcpu x windows_license_rate(operation) x windowslicensemultiplier
  ```

- **Check**:
  - `db.m7i.2xlarge` Standard: 0.712 + 4 x 0.12 + 4 x 0.046 = 1.376 per hour.
    Bundled `db.m6i.2xlarge` Standard is 2.548, so the unbundled class is 46%
    lower, in line with AWS's "up to 55% lower".
  - `db.m7i.xlarge` Standard: 0.356 + 4 x 0.166 = 1.020.
- **AWS wording**:
  - The Optimize CPU guide: "Windows Server and SQL Server licensing costs
    are based on vCPU count", and "A DB instance that uses the instance class
    defaults can have fewer vCPUs".
  - The pricing page: "With unbundled pricing, database costs are calculated
    with separate charges for instance price (priced per CPU hour) and
    licensing (priced per vCPU hour)."
  - The pricing page: "For Intel instances that are xlarge and smaller, those
    with 4 vCPUs or fewer, simultaneous multithreading is enabled by default
    and core count customization is not available. This is because Microsoft
    charges for a minimum of 4 vCPUs for SQL Server licenses, so you are
    unable to reduce the number of vCPUs for these instances."
  - The What's New post (December 2025): for Multi-AZ, SQL Server software is
    charged "for only a single active node for most usage".
- **4-vCPU minimum, decision**: bill the row's `vcpu` and add a note.
  - The sentences above explain why vCPUs cannot be reduced on small
    instances. None of them says that a 2-vCPU instance is billed for 4.
  - The Price List row and the pricing page's data
    (`rds-sqlserver-ondemand.json`) both list `db.m7i.large` with 2 vCPUs,
    and the fee is per vCPU-hour.
  - On a variant with fewer than 4 vCPUs, `billing_detail` says the
    Microsoft 4-vCPU minimum may apply (FR-012). The team lead approved this
    fallback.
- **Not built**: the Multi-AZ split and custom `coreCount` or
  `threadsPerCore`. Pulumi `aws:rds/instance` v6.29.0 has no
  processor-features input.

## R8. The breakdown and the #510 amendments

- **Decision**: Fill `cost_breakdown` `{compute, storage, license}` whenever
  a license share is known, plus `extended_support` when #510 adds it.
  `unit_price` and `rate_per_unit` include the unbundled license.
- **Rationale**:
  - `license` is a recommended key in finfocus-spec v0.7.13 (field 15).
  - The SDK validator requires the values to sum to `cost_per_month` within
    max(0.01, 0.1%), so every component is listed.
  - A bundled rate already contains the license, so an unbundled
    `unit_price` without the license would not be comparable (team-lead
    decision 1).
- **Amendments to #510**:
  - FR-013 (an empty breakdown without extended support) no longer holds for
    responses with a known license share.
  - FR-009 and FR-016 ("unit_price / rate_per_unit stay the instance hourly
    rate") now read the instance rate as including the unbundled license.
    The extended-support fee stays out of both.
  - #510's goldens are all MySQL and PostgreSQL, so they pass unchanged.
- **License share sources**:
  - Unbundled: `vcpu x (sql + windows x multiplier) x 730`.
  - Oracle License included with a same-class, same-edition BYOL row at a
    lower rate: `(li - byol) x 730`. That covers Standard Two on 48 classes.
  - Bundled SQL Server has no license-free twin for the same edition, so it
    reports no `license` key.

## R9. Recommendations and fake savings

- **Finding**: once lookups use real engine names, `rdsGenerationUpgradeMap`
  (`internal/plugin/instance_type.go:117`) maps `db.m6i` to `db.m7i` and
  `db.r6i` to `db.r7i`. A bundled SQL Server source (`db.m6i.xlarge`
  Standard 1.224) against an unbundled instance-only target (0.356) would
  claim 633.64 USD a month in savings. With the license, the target is 1.020,
  and the savings are 148.92.
- **Decision** (team-lead approved):
  - The engine commit skips a pair whose source and target disagree on
    `unbundled`.
  - The license commit replaces the skip with a comparison of the full rate,
    license included, on both sides.

## R10. Embedding a new offer

`CLAUDE.md` "Adding New AWS Services" applies. These are the places that list
the embedded services, found with `git grep` on the branch:

- `tools/generate-pricing/main.go`: the `serviceConfig` map (lines 19-31) and
  the default `-service` list (line 47).
- `tools/generate-embeds/embed_template.go.tmpl`, plus the expected lines in
  `tools/generate-embeds/main_test.go`.
- `internal/pricing/embed_govw1.go` and `embed_gove1.go`, edited by hand.
- `internal/pricing/embed_fallback.go`, with a minimal offer.
- The ten generated region files (`embed_use1.go` and the rest), regenerated
  with `make generate-embeds`.
- `scripts/verify-regions.sh` `SERVICES`.
- `internal/pricing/metadata.go`: the constant, `Files()`, and both `switch`
  blocks, plus a `metaRDSLicense` field.
- `internal/pricing/embed_test.go` `TestEmbeddedData_AllServicesValid`.
- `internal/pricing/client.go` `init()`: one more `wg.Go` parse, which is
  non-critical.

`make verify-embeds` (part of `make lint`) compares the template with the
fallback.

## Sources (fetched 2026-12-03)

- [Price List offer index](https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/index.json)
- [AmazonRDSOCPULicenseFees region index](https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonRDSOCPULicenseFees/current/region_index.json)
- [AmazonRDSOCPULicenseFees us-east-1](https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonRDSOCPULicenseFees/current/us-east-1/index.json)
  (eu-west-1 and us-gov-west-1 fetched the same way)
- [Optimize CPUs for RDS for SQL Server](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/SQLServer.Concepts.General.OptimizeCPU.html)
- [Amazon RDS for SQL Server pricing](https://aws.amazon.com/rds/sqlserver/pricing/)
  and its data file `rds-sqlserver-ondemand.json` (meteredUnitMaps)
- [What's New, December 2025: RDS for SQL Server optimize CPU](https://aws.amazon.com/about-aws/whats-new/2025/12/amazon-rds-sql-server-optimized-cpu-lower-prices/)
- [CreateDBInstance API reference](https://docs.aws.amazon.com/AmazonRDS/latest/APIReference/API_CreateDBInstance.html)
