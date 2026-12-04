# Data Model: RDS and ElastiCache Extended Support Pricing

**Feature**: 001-extended-support-pricing | **Date**: 2026-12-03

## Pricing package (`internal/pricing`)

### ExtendedSupportYear (new, exported)

String type with two values.

| Value | Constant | RDS price-list value | ElastiCache price-list value |
| --- | --- | --- | --- |
| `1-2` | `ExtendedSupportYears1To2` | `Year 1, Year 2` | `Yr1_Yr2` |
| `3` | `ExtendedSupportYear3` | `Year 3` | `Yr3` |

Any other price-list value is skipped at parse time.

### rdsInstancePrice (changed)

| Field | Type | Change |
| --- | --- | --- |
| Unit | string | unchanged |
| HourlyRate | float64 | unchanged |
| Currency | string | unchanged |
| VCPU | int | new: `vcpu` attribute of the same row; 0 when absent or not a positive integer |

The index key (`instanceType/databaseEngine`) and the variant ranking
(`rdsInstanceVariantRank`) do not change.

### rdsExtendedSupportIndex (new, unexported)

`map[string]float64`, rate per vCPU-hour.

| Key part | Source attribute | Example |
| --- | --- | --- |
| engine | `databaseEngine` | `PostgreSQL` |
| major version | `engineMajorVersion` | `11` |
| year | `extendedSupportPricingYear`, mapped | `1-2` |

Key format `engine/major/year`, for example `PostgreSQL/11/1-2`.
Indexed only when `productFamily` is empty, `extendedSupportPricingYear` maps
to a known year, the on-demand unit is exactly `vCPU-hour`, and the rate is
positive. The lower rate wins on a collision.

### elasticacheExtendedSupportIndex (new, unexported)

`map[string]float64`, rate per node hour.

| Key part | Source attribute | Example |
| --- | --- | --- |
| node type | `instanceType` | `cache.r6g.large` |
| engine | `cacheEngine` | `Redis` |
| year | `year_number`, mapped | `1-2` |

Key format `instanceType:engine:year`, for example
`cache.r6g.large:Redis:1-2`. Indexed only for "Cache Instance" rows in an AWS
Region whose usage type (before `:`) ends in `ExtendedSupportYr1_Yr2-NodeUsage`
or `ExtendedSupportYr3-NodeUsage`, with an hourly unit and a positive rate.
The lower rate wins on a collision.

### RDSExtendedSupportRate (new, exported)

| Field | Type | Meaning |
| --- | --- | --- |
| MajorVersion | string | the published major version that matched (`8.0`, `11`) |
| PerVCPUHour | float64 | fee per vCPU-hour |

### PricingClient interface (three new methods)

| Method | Returns |
| --- | --- |
| `RDSInstanceVCPU(instanceType, engine string) (int, bool)` | vCPU of the indexed instance row; false when the row is missing or has no vCPU |
| `RDSExtendedSupportRate(engine, engineVersion string, year ExtendedSupportYear) (RDSExtendedSupportRate, bool)` | longest dotted-prefix match of `engineVersion` for that engine and year |
| `ElastiCacheExtendedSupportPricePerHour(nodeType, engine string, year ExtendedSupportYear) (float64, bool)` | engine normalized like `ElastiCacheOnDemandPricePerHour` (`redis` to `Redis`) |

Engines passed to the RDS methods use the price-list names (`MySQL`,
`PostgreSQL`), the same as `RDSOnDemandPricePerHour`.

## Plugin package (`internal/plugin`)

### Inputs (attributes, then tags)

| Canonical key | Alias | Services | Values | Default |
| --- | --- | --- | --- | --- |
| `support_type` | `supportType` (EKS also `upgradePolicy`) | EKS, RDS, ElastiCache | `extended` adds the fee; anything else does not | none (no fee, nothing recorded) |
| `extended_support_year` | `extendedSupportYear` | RDS, ElastiCache | `1-2`, `1`, `2`, `3` | `1-2`, recorded only when a fee is added |
| `engine_version` | `engineVersion` | RDS | dotted version, e.g. `11.22`, `8.0.35` | none; required for the RDS fee |

`support_type` is compared case-insensitively. `extended_support_year` is
validated only when `support_type` is `extended`.

### extendedSupportRequest (new, unexported)

Parsed once per request from the pricing tag map.

| Field | Type | Meaning |
| --- | --- | --- |
| requested | bool | `support_type` equals `extended` |
| year | `pricing.ExtendedSupportYear` | parsed or default year |
| yearDefaulted | bool | `extended_support_year` was absent |

Parsing returns an `InvalidArgument` error for an unknown year when
`requested` is true.

### extendedSupportFee (new, unexported)

Result of pricing the fee for one resource.

| Field | Type | Meaning |
| --- | --- | --- |
| monthly | float64 | fee for 730 hours |
| detail | string | billing-detail fragment when priced, e.g. `extended support year 1-2, 2 vCPU x $0.1000/vCPU-hr`, joined to the base text by a plus sign |
| skipReason | string | non-empty when requested but not priced |

### Response fields

| Field | Untagged | `support_type=extended`, fee found | `support_type=extended`, no fee |
| --- | --- | --- | --- |
| `cost_per_month` | unchanged | sum of breakdown | unchanged |
| `unit_price` | instance or node hourly rate | same | same |
| `cost_breakdown` | empty | RDS `compute`, `storage`, `extended_support`; ElastiCache `compute`, `extended_support` | empty |
| `billing_detail` | unchanged | base text + fee fragment | base text + `(extended support not priced: <reason>)` |
| `metadata.defaults_applied` | unchanged | adds `extended_support_year=1-2` when defaulted | unchanged |

RDS `compute` = instance hourly rate x 730; `storage` = storage rate x GB;
ElastiCache `compute` = node hourly rate x nodes x 730.

## State

None. All indexes are built once at client initialization and read-only
afterward, like the existing indexes.
