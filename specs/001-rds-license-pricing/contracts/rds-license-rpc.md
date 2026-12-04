# Contract: RDS Engine Edition and License Model on the Cost RPCs

Protocol: `finfocus.v1.CostSourceService`, finfocus-spec v0.7.13. No proto
change. The feature fills `GetProjectedCostResponse.cost_breakdown`
(field 15) in more cases and changes `unit_price` for unbundled SQL Server.
All figures use the us-east-1 data: RDS 2026-12-02, license offer
2026-11-20.

## Inputs

| Key | Alias | Where | Values |
| --- | --- | --- | --- |
| `engine` | | attribute or tag | data-model.md "Engine table" |
| `licenseModel` | `license_model` | attribute or tag (attribute wins) | `license-included`, `bring-your-own-license`, `bring-your-own-media`, `marketplace-license`, `general-public-license`, `postgresql-license`. Empty or the Pulumi unknown placeholder means not declared. Any other value keeps the default and adds `licenseModel "<value>" not recognized; default license model used` to `billing_detail` |

## GetProjectedCost

### Oracle Standard Two, no model (default License included)

```yaml
resource:
  provider: aws
  resource_type: aws:rds/instance:Instance
  sku: db.m5.large
  region: us-east-1
  tags: {engine: oracle-se2}
```

```yaml
cost_per_month: 322.04
unit_price: 0.438
billing_detail: >-
  RDS db.m5.large Oracle Standard Two (License included), 730 hrs/month
  + 20GB gp2 storage (license model defaulted to License included,
  storage type defaulted, size defaulted to 20GB)
cost_breakdown: {compute: 124.83, license: 194.91, storage: 2.3}
metadata:
  defaults_applied: includes license_model=license-included
```

### Oracle Standard Two, unrecognized `licenseModel: byol`

Same price and breakdown as no model. The default note is replaced:
`(licenseModel "byol" not recognized; default license model used, storage
type defaulted, size defaulted to 20GB)`. `defaults_applied` still records
`license_model=license-included`, and one WARN names the field.

### Oracle Standard Two, `bring-your-own-license`

`cost_per_month` 127.13, `unit_price` 0.171, no `cost_breakdown`, and
`billing_detail` `RDS db.m5.large Oracle Standard Two (Bring your own
license), ...` with no license-model default note.

### SQL Server Standard on an unbundled class

```yaml
resource: {sku: db.m7i.2xlarge, tags: {engine: sqlserver-se}, ...}
```

```yaml
cost_per_month: 1006.78
unit_price: 1.376
billing_detail: >-
  RDS db.m7i.2xlarge SQL Server Standard (License included), 730 hrs/month
  + 20GB gp2 storage + SQL Server and Windows license, 4 vCPU x
  $0.1660/vCPU-hr (license model defaulted to License included, ...)
cost_breakdown: {compute: 519.76, license: 484.72, storage: 2.3}
metadata:
  pricing_as_of: "2026-11-20T22:40:14Z"   # older of the RDS and license offers
```

- `bring-your-own-media`: `unit_price` 0.896, `license` 134.32 (Windows
  only), and the detail says `Windows license, 4 vCPU x $0.0460/vCPU-hr`.
- `sqlserver-dev-ee`: the Enterprise Developer row, plus the Windows fee only.
- `db.m7i.large` (2 vCPU): `unit_price` 0.510, and the detail ends with
  `(Microsoft 4-vCPU SQL Server license minimum may apply)`.
- No license rate for the row's `operation`: `unit_price` 0.712, no
  `license` key, and the detail ends with `(SQL Server license billed
  separately on this instance class; not included)`. No `defaults_applied`
  entry.

### SQL Server on a bundled class

`sqlserver-se` on `db.m6i.xlarge`: `cost_per_month` 895.82, `unit_price`
1.224, no `cost_breakdown`.

### Unchanged

`mysql`, `postgres`, `mariadb`, no engine, and an unrecognized engine return
exactly what they return today (#510 goldens, plus new MySQL and PostgreSQL
goldens). A declared `general-public-license` or `postgresql-license`
changes nothing.

### Not priced

| Condition | Result |
| --- | --- |
| declared model has no variant (`oracle-ee` + `license-included`) | existing `PricingUnavailableError` path: `GetProjectedCost` returns `cost_per_month` 0 with `billing_detail` `RDS Oracle Enterprise (license model license-included) instance type "db.m5.large" not found in pricing data`; `GetActualCost` returns empty results |
| class not in the data | unchanged |

### Breakdown rules

- The components are `compute`, `storage`, and `license` (when known), plus
  `extended_support` when #510 adds it. They sum to `cost_per_month`.
- `license` is never 0. When it is not known, the key is left out.
- With extended support, `extended_support` uses the variant's own vCPU.
  `unit_price` stays without the extended-support fee.

## GetPricingSpec (RDS)

- `rate_per_unit` = `GetProjectedCost.unit_price`.
- Assumptions keep today's lines. The first line names the edition and model:
  `Database engine: SQL Server Standard (License included)`.
- An unbundled class adds
  `Includes SQL Server and Windows license: $0.6640/hr (4 vCPU)`.
  When the rate is missing, the line is
  `SQL Server license billed separately on this instance class; not included`.
- For a declared model with no variant, the existing not-found spec is
  returned (rate 0), and its assumption reads `Instance type db.m5.large with
  engine Oracle Enterprise and license model license-included not found`.

## GetActualCost

`GetActualCost` prices through `estimateRDS`, so it uses the same rate,
including the license fee, scaled by runtime hours as today.

## GetRecommendations (RDS)

- Lookups use the Price List engine and edition, and the declared license
  model for the current class. The target is queried with the edition and
  license model of the current class's selected row, so a License included
  class is never compared with a target sold only as BYOL.
- Savings compare `HourlyRate + LicenseHourly` on both sides. For example,
  SQL Server Standard `db.m6i.xlarge` to `db.m7i.xlarge`: 1.224 vs 1.020 per
  hour, so 148.92 USD a month.
- When either side's license rate is missing, the recommendation is
  skipped.
- In the engine commit, before the license offer exists, a pair whose
  `Unbundled` flags differ is skipped.
- `current_config.engine`, `recommended_config.engine`, the description, and
  the reasoning keep the lower-case family (`sqlserver`, `mysql`).
- Graviton eligibility uses that family, so the Graviton alternative line
  stays in MySQL, PostgreSQL, and MariaDB generation-upgrade reasoning.
- Aurora families are skipped.

## GetPluginInfo

`pricing_version.rdslicense` is added, and `pricing_as_of` stays the oldest
date across the loaded files.
