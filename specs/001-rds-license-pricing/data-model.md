# Data Model: RDS License Model, Engine Edition, and SQL Server License Pricing

**Feature**: 001-rds-license-pricing | **Date**: 2026-12-03

## Plugin package (`internal/plugin`)

### rdsEngine (changed)

Branch #510 has `rdsEngine{priceList, input string; defaulted bool}` with
`unsupported()`. It gains two fields.

| Field | Type | Meaning |
| --- | --- | --- |
| priceList | string | Price List `databaseEngine` (`MySQL`, `Oracle`, `SQL Server`, `Db2`, ...) |
| edition | string | Price List `databaseEdition`; empty means "use the default rank" |
| family | string | new: lower-case family for recommendation output (`mysql`, `postgresql`, `mariadb`, `oracle`, `sqlserver`, `db2`) |
| input | string | the value the resource sent |
| defaulted | bool | no or unrecognized engine, so MySQL |

### Engine table

One table drives `resolveRDSEngine`. Matching is case-insensitive after
trimming.

| Engine value | priceList | edition | family |
| --- | --- | --- | --- |
| `mysql`, `mysql8`, `mysql-8.0` | MySQL | | mysql |
| `postgres`, `postgresql`, `postgres13`, `postgres14`, `postgres15` | PostgreSQL | | postgresql |
| `mariadb`, `maria` | MariaDB | | mariadb |
| `oracle-ee`, `oracle-ee-cdb` | Oracle | Enterprise | oracle |
| `oracle-se2`, `oracle-se2-cdb` | Oracle | Standard Two | oracle |
| `oracle` | Oracle | | oracle |
| `sqlserver-ee` | SQL Server | Enterprise | sqlserver |
| `sqlserver-se` | SQL Server | Standard | sqlserver |
| `sqlserver-ex` | SQL Server | Express | sqlserver |
| `sqlserver-web` | SQL Server | Web | sqlserver |
| `sqlserver-dev-ee` | SQL Server | Enterprise Developer | sqlserver |
| `sqlserver`, `sql-server` | SQL Server | | sqlserver |
| `db2-se` | Db2 | Standard | db2 |
| `db2-ae` | Db2 | Advanced | db2 |
| `db2-ce` | Db2 | Community | db2 |
| `aurora`, `aurora-mysql` | MySQL, defaulted | | aurora-mysql |
| `aurora-postgresql` | MySQL, defaulted | | aurora-postgresql |
| absent or anything else (incl. `custom-*`) | MySQL, defaulted | | mysql |

Aurora keeps #510's MySQL fallback for cost. Recommendations skip an Aurora
family, as they do today: no lookup ever hit an Aurora price. That keeps
Aurora out of scope instead of pricing a MySQL migration for it.

`oracle-se` and `oracle-se1`, which `normalizeRDSEngine` lists today, are
retired editions with no Price List rows. They resolve like `oracle`.

### rdsLicenseModel (new)

The declared model, after the allow-list.

| Declared (case-insensitive) | Price List `licenseModel` filter |
| --- | --- |
| `license-included` | License included |
| `bring-your-own-license` | Bring your own license |
| `bring-your-own-media` | Bring your own media |
| `marketplace-license` | Marketplace |
| `general-public-license`, `postgresql-license` | none (accepted, filters nothing) |
| absent, empty, Pulumi unknown sentinel | none (not declared), silent |
| anything else | none (default model), plus a `billing_detail` note and a WARN log naming the field |

Read with `firstTag(tags, "licenseModel", "license_model")` on
`pricingTags`, so an attribute beats a tag. The WARN log for an
unrecognized value names the field only; attributes are never logged.

### rdsLicenseShare (new helper)

`rdsLicenseShare(rate pricing.RDSInstanceRate) (hourly float64, ok bool)`

1. If `rate.LicenseHourly > 0`, return it (unbundled SQL Server).
2. Else, if `rate.LicenseModel` is License included and
   `rate.BYOLHourly > 0` and `rate.BYOLHourly < rate.HourlyRate`, return
   `rate.HourlyRate - rate.BYOLHourly` (Oracle Standard Two).
3. Else, return `0, false`.

## Pricing package (`internal/pricing`)

### rdsInstanceVariant (new, unexported; replaces rdsInstancePrice)

| Field | Type | Source |
| --- | --- | --- |
| LicenseModel | string | `licenseModel` |
| Edition | string | `databaseEdition` |
| Rank | int | `rdsInstanceVariantRank` (unchanged) |
| HourlyRate | float64 | on-demand hourly USD |
| Unit, Currency | string | price dimension |
| VCPU | int | `vcpu` (#510) |
| SKU | string | product SKU, the last tie-break |
| Operation | string | `operation` (license commit) |
| Unbundled | bool | `unbundledLicensing == "TRUE"` (engine commit, for the recommendation guard) |
| WindowsMultiplier | float64 | `windowslicensemultiplier`, 1 when absent or invalid (license commit) |

The index becomes `rdsInstanceIndex map[string][]RDSInstanceVariant`, with
the same `instanceType/databaseEngine` key. Selection scans the slice and
keeps the most preferred match: rank, then an `InstanceUsage` row before
its `UnusedBox` twin, then rate, then SKU. The eligibility rules do not
change (research R4).

### RDSInstanceQuery (new, exported)

| Field | Meaning |
| --- | --- |
| InstanceType | `db.*` class |
| Engine | Price List engine |
| Edition | empty matches any edition |
| LicenseModel | Price List license model; empty matches any model |

### RDSInstanceRate (new, exported)

| Field | Type | Meaning |
| --- | --- | --- |
| HourlyRate | float64 | instance rate from the selected row |
| VCPU | int | selected row's vCPU (used by #510's fee and the license) |
| Edition | string | selected row's edition |
| LicenseModel | string | selected row's license model |
| Unbundled | bool | selected row is unbundled |
| LicenseHourly | float64 | license commit: unbundled SQL Server plus Windows license per hour; 0 otherwise |
| LicenseMissing | bool | license commit: unbundled row whose `operation` has no license rate |
| BYOLHourly | float64 | license-model commit: same class, engine, and edition BYOL rate; 0 when none |
| AlternativeModels | int | license-model commit: number of distinct license models for the class, engine, and edition (FR-008 "defaulted") |

### PricingClient method (changed)

```go
RDSInstancePrice(q RDSInstanceQuery) (RDSInstanceRate, bool)
```

It replaces `RDSOnDemandPricePerHour(instanceType, engine)` and #510's
`RDSInstanceVCPU(instanceType, engine)`. The first variant in sorted order
that matches the non-empty filters wins. When no variant matches, it returns
`false`.

### rdsLicenseFee (new, unexported)

`rdsLicenseFees map[string]rdsLicenseFee`, keyed by `operation`.

| Field | Type | Source |
| --- | --- | --- |
| SQLServerPerVCPUHour | float64 | usage type `SQLServerLicenseUsage` |
| WindowsPerVCPUHour | float64 | usage type `WindowsOSLicenseUsage` |

- Usage types are matched after an optional region prefix is stripped
  (`EU-`, `UGW1-`), through the existing prefix helper used for NAT
  Gateway.
- Only on-demand, positive rates whose unit is vCPU-hour are kept.
- On a collision, the lower rate wins.
- A license row with no `operation` is skipped.

License for a selected unbundled variant:

```text
LicenseHourly = VCPU x (SQLServerPerVCPUHour + WindowsPerVCPUHour x WindowsMultiplier)
```

When no fee entry exists for the variant's `operation`, or the entry has no
Windows rate, `LicenseHourly` is 0 and `LicenseMissing` is true.

### Metadata

- New constant `ServiceRDSLicense = "rdslicense"`, added to `Files()`, to
  both `switch` blocks, and to a `metaRDSLicense` field.
- `GetPluginInfo` reports `pricing_version.rdslicense`. Its oldest-date
  calculation picks up the new file automatically.

## Response mapping (`estimateRDS`)

| Component | Value |
| --- | --- |
| compute | `(HourlyRate - oracleShare) x 730`, where `oracleShare` is the hourly share from `rdsLicenseShare` step 2 and 0 otherwise |
| license | the hourly share from `rdsLicenseShare` x 730; omitted when not ok |
| storage | unchanged |
| extended_support | #510, unchanged |
| `unit_price` | `HourlyRate + LicenseHourly` |
| `cost_per_month` | sum of the components |
| `cost_breakdown` | set when `license` or `extended_support` is present |

## State transitions

None. Both indexes are built once under the existing `sync.Once` and are
read-only after that.
