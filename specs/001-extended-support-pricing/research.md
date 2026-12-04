# Research: RDS and ElastiCache Extended Support Pricing

All findings were checked on 2026-12-03 against `origin/main` at `1d41966`
and the embedded us-east-1 price lists (RDS `publicationDate`
2026-12-02T14:22:57Z, ElastiCache 2026-11-25T15:02:26Z). Other regions were
spot-checked against the public AWS Price List bulk files.

## R1. Where the breakdown goes

- **Decision**: Use `GetProjectedCostResponse.cost_breakdown` (field 15) with
  keys `compute`, `storage`, and `extended_support`. Fill it only when the
  extended support fee is added.
- **Rationale**: The pinned finfocus-spec is v0.7.13 (`go.mod`); field 15 is
  the same in v0.7.12. The proto names `compute`, `storage`, `root_volume`,
  `network`, `license`, `request`, and `data_transfer` as recommended keys and
  requires other keys to be accepted. When the map is non-empty, its values
  must sum to `cost_per_month` within `max(0.01, 0.001 x cost_per_month)`;
  `pluginsdk.ValidateGetProjectedCostResponse` treats a mismatch as a hard
  error. An `extended_support`-only map would fail, so every component is
  listed. The SDK server does not run that validator, so tests must.
- **Finding**: No plugin code fills `cost_breakdown` today
  (`rg -n CostBreakdown internal cmd` finds nothing). There are no existing
  keys to reuse. #511 plans a `license` key for the same map, which fits this
  layout (it would split `compute`).
- **Setting the field**: the estimators build response struct literals, so
  they set `CostBreakdown` directly. `pluginsdk.WithProjectedCostBreakdown`
  (helpers.go) does the same through the options builder; it does not
  validate either.
- **Alternatives rejected**:
  - A `metadata` key such as `extended_support_monthly`: the issue forbids
    metadata keys that stand in for spec fields, and `cost_breakdown` exists.
  - Always filling the breakdown: changes untagged responses, which the issue
    forbids.

## R2. RDS extended-support rows in the price list

- **Decision**: In `parseRDSPricing`, index rows that have an
  `extendedSupportPricingYear` attribute and an on-demand unit of exactly
  `vCPU-hour`, keyed `databaseEngine/engineMajorVersion/year`. Lower rate wins
  on a key collision.
- **Evidence** (us-east-1, 29 rows, all with no `productFamily`; the issue's
  count of 28 predates the latest refresh):

  | Engine | Major | Year 1-2 | Year 3 | Unit |
  | --- | --- | --- | --- | --- |
  | MySQL | 5.7, 8.0 | 0.10 | 0.20 | vCPU-hour |
  | PostgreSQL | 10, 11, 12, 13 | 0.10 | 0.20 | vCPU-hour |
  | Aurora MySQL | 5.7 | 0.10 | 0.10 | vCPU-hour |
  | Aurora PostgreSQL | 11, 12, 13 | 0.10 | 0.20 | vCPU-hour |
  | Any / Aurora PostgreSQL (Serverless v2) | 8.0, 13, 14, 15 | 0.085 | 0.17 | ACU-hour, ACU-Hr |

  Example: `ExtendedSupport:Yr1-Yr2:PostgreSQL11`, `databaseEngine`
  PostgreSQL, `engineMajorVersion` 11, `extendedSupportPricingYear`
  `Year 1, Year 2`, $0.10 per vCPU-hour; `ExtendedSupport:Yr3:PostgreSQL11`
  $0.20.
- **Collision**: `Aurora PostgreSQL / 13 / Year 1-2` appears twice, once per
  vCPU-hour ($0.10) and once as `ASv2-ExtendedSupport:Yr1-Yr2:AuroraPostgreSQL13`
  per `ACU-Hr` ($0.085). Filtering on the unit removes the Serverless v2 row
  before the collision. A parser fixture pins this.
- **Region prefixes**: outside us-east-1 the usage type is prefixed
  (`SAE1-ExtendedSupport:Yr3:PostgreSQL11`, $0.419 in sa-east-1). The
  attributes are the same in us-gov-west-1, sa-east-1, and ap-south-1 (29
  rows each; 20 vCPU-hour), so the parser keys on attributes only.
- **Year mapping**: `Year 1, Year 2` to `1-2`; `Year 3` to `3`. Any other
  value is skipped, so a future `Year 4` does not land in the wrong bucket.
- **Alternatives rejected**: matching the usage-type text (breaks on region
  prefixes); indexing ACU-hour rows (the plugin prices no Serverless v2).

## R3. RDS vCPU

- **Decision**: Add `VCPU int` to `rdsInstancePrice`, set from the `vcpu`
  attribute of the same row whose rate is indexed. Expose it with
  `RDSInstanceVCPU(instanceType, engine)`.
- **Evidence**: Every us-east-1 "Database Instance" row has a numeric `vcpu`
  (none missing; same in us-gov-west-1). The value is not unique per class: 40
  classes differ by engine. For example `db.m7i.2xlarge` is 8 vCPU for MySQL,
  PostgreSQL, MariaDB, and Db2, but 4 for SQL Server.
- **Rationale**: Reading vCPU from the indexed row keeps vCPU and rate
  consistent. #511 changes which rows the index keeps (license model) and its
  key; the vCPU field moves with the row, so #511 needs no vCPU work.
- **Alternatives rejected**: a separate class-to-vCPU map (wrong for SQL
  Server; would need its own conflict rule); the EC2 index (a different offer
  and a different file).

## R4. ElastiCache extended-support rows

- **Decision**: In `parseElastiCachePricing`, index "Cache Instance" rows in
  an AWS Region that have a `year_number` attribute and a usage type whose
  part before `:` ends in `ExtendedSupportYr1_Yr2-NodeUsage` or
  `ExtendedSupportYr3-NodeUsage`, keyed `instanceType:cacheEngine:year`. Leave
  `isStandardCacheNodeUsage` unchanged.
- **Evidence** (us-east-1): 146 rows, all `productFamily` "Cache Instance",
  dropped today only by `isStandardCacheNodeUsage`. Engine Redis only. 73
  node types per year. Usage types carry a region prefix in us-east-1 too
  (`USE1-ExtendedSupportYr1_Yr2-NodeUsage:cache.r6g.large`). `year_number`
  is `Yr1_Yr2` or `Yr3`. Unit `Hrs`. No engine version attribute.

  | Node type | Standard | Year 1-2 | Year 3 |
  | --- | --- | --- | --- |
  | cache.t3.micro | 0.017 | 0.014 | 0.027 |
  | cache.m5.large | 0.156 | 0.125 | 0.25 |
  | cache.r6g.large | 0.206 | 0.165 | 0.33 |
  | cache.r7g.large | 0.219 | 0.175 | 0.35 |

  Other regions: 110 rows in each GovCloud region, 132 in sa-east-1 and
  ap-south-1, with the same attributes (`UGW1-`, `SAE1-` prefixes).
- **Rationale**: `TestParseElastiCachePricing_IgnoresNodeVariants` pins the
  standard index against extended-support rows. A second index keeps that
  guard and keeps one parser per offer.
- **Alternatives rejected**: widening `isStandardCacheNodeUsage` (would mix
  fee rows into node rates); reading the engine version (the fee does not
  depend on it).

## R5. Inputs and aliases

- **Decision**: Reuse the EKS key `support_type` and its `supportType` alias
  for RDS and ElastiCache. Add `extended_support_year` (alias
  `extendedSupportYear`) for both, and `engine_version` (alias
  `engineVersion`) for RDS. Do not add `upgradePolicy` to RDS or ElastiCache:
  it is the EKS Terraform block name.
- **Rationale**: `normalizeAliasValue` already lowercases `support_type`. The
  alias table is the one input path the projected, pricing spec, and actual
  cost RPCs share (`pricingTags`).
- **Overlap with #512**: #512's acceptance lists reading `engineVersion`
  through an alias. This feature adds the RDS alias because the fee depends on
  the major version; #512 can reuse it and add EKS `version`.
- **Not read**: RDS `engineLifecycleSupport`
  (`open-source-rds-extended-support`) records enrollment for after standard
  support ends, not the current phase. Mapping it to `extended` would infer
  the phase, which the issue forbids.

## R6. Engine version to major version

- **Decision**: Try the dotted prefixes of `engine_version`, longest first
  (`8.0.35`, `8.0`, `8`), against the index for that engine and year. The
  first hit names the major version.
- **Rationale**: The index already holds the published majors (`8.0`, `5.7`,
  `10`-`13`), so no engine-specific version rule is coded. Component prefixes
  never match across a dot boundary (`8.4` cannot match `8.0`, `1` cannot
  match `11`).
- **Alternatives rejected**: per-engine rules (MySQL two parts, PostgreSQL one
  part from 10 on): same result today, but a second copy of knowledge the
  price list already carries.

## R7. Pricing year default and invalid values

- **Decision**: Default `1-2`, recorded in `defaults_applied` as
  `extended_support_year=1-2` (`KindConfig`). Accept `1-2`, `1`, `2`, `3`.
  Any other value returns `InvalidArgument` with
  `ERROR_CODE_INVALID_RESOURCE`, but only when `support_type=extended`.
- **Rationale**: Year 1-2 is the first phase and the lower rate. The
  repository rule is that a broken config is reported, not guessed; the
  ElastiCache node count already fails with `InvalidArgument` the same way.

## R8. Fee not found

- **Decision**: Price the base estimate, add no breakdown, and append
  `(extended support not priced: <reason>)` to `billing_detail`. Log at
  warn level with the reason (no attributes logged). Reasons:
  `engine_version is required`; `engine <x> is not supported`;
  `no price published for <Engine> <version> in year <y>`;
  `no price published for <node type> <Engine> in year <y>`;
  `vCPU count unknown for <class>`.
- **Rationale**: Failing the RPC would drop a whole resource from the stack
  over one tag. Adding a guessed fee would invent a price. The note keeps the
  base estimate and says what is missing.

## R9. Entry points

| RPC | Today for RDS / ElastiCache | After |
| --- | --- | --- |
| `GetProjectedCost` | `estimateRDS`, `estimateElastiCache` | Fee, breakdown, note |
| `GetActualCost` | calls the same estimators (`actual.go` `getProjectedForResource`) | Fee flows through, pro-rated; test added |
| `GetPricingSpec` | RDS: `rdsPricingSpec`; ElastiCache: unsupported | RDS assumption line; ElastiCache unchanged |
| `EstimateCost` | $0 for both (only EC2 and EBS modules) | Unchanged |
| Router | returns the child response unchanged | `cost_breakdown` passes through |

- **Defect found**: `rdsPricingSpec` passes the raw engine tag (`mysql`,
  `postgres`) to `RDSOnDemandPricePerHour`, whose real index keys are
  `MySQL` and `PostgreSQL`. With embedded data it returns "not found" for
  every RDS instance. `TestGetPricingSpec_RDS` hides this by seeding the mock
  with `db.t3.medium/mysql`. FR-016 needs the shared engine resolution, so
  the fix is in scope. The implement phase reproduces it with a test before
  fixing.
- **Same pattern, out of scope**: RDS recommendations
  (`recommendations.go` `generateRDSRecommendations`) also pass a lowercase
  engine, and `recommendations_test.go` seeds `db.t2.medium/mysql`. Not
  reproduced here; report as a separate issue.
- **Two engine maps**: `engineNormalization` (`projected.go`) maps `mysql`,
  `postgres`, `postgresql`, `mariadb`, `oracle`, `oracle-se2`, `sqlserver`,
  `sqlserver-ex`, and `sql-server` to price-list names (`MySQL`,
  `PostgreSQL`, ...). `normalizeRDSEngine` (`recommendations.go`) is a second
  map that returns lowercase plugin names (`mysql`, `postgresql`,
  `aurora-mysql`) and knows more aliases. `resolveRDSEngine` is built on
  `engineNormalization`, the map that yields index keys, and is shared by
  `estimateRDS` and `rdsPricingSpec`. Every engine the plugin prices that has
  extended-support rows (MySQL, PostgreSQL) maps correctly. Aurora engines
  are not in `engineNormalization`: their instances are priced as MySQL
  today with a defaulted-engine note, so their (indexed) extended-support
  rows are unreachable and the fee is skipped with
  `engine aurora-postgresql is not supported`. Adding Aurora to the map would
  change untagged Aurora estimates, so it is left out. Merging the two maps
  belongs with the recommendations fix or #511 (edition-suffixed Oracle and
  SQL Server engines).

## R10. Breakdown arithmetic and dev profile

- `cost_per_month` is computed as the sum of the breakdown values, so the sum
  rule holds by construction.
- No post-estimator step scales `cost_per_month` (`hasUsageProfile` is an
  unused placeholder), so the breakdown cannot drift from the total.
  `rg -n 'iscount|DryRunResult|CostPerMonth\s*[*/+-]?=' internal --type go`
  outside tests finds only comments and an assumption string: no discount
  factor is applied and no projected-cost path sets `dry_run_result`.
- `pricing_as_of` stamping is unchanged: the fee comes from the same offer
  file as the base rate.

## R11. Embeds

No new `raw*JSON` variable. The RDS and ElastiCache files already carry the
rows, so `tools/generate-embeds/embed_template.go.tmpl`, the gov-region embed
files, and `embed_fallback.go` do not change, and `make verify-embeds` is not
affected. The fallback RDS embed has no products; unit tests use the parser
fixtures in `parser_determinism_test.go` and the mock pricing clients.
