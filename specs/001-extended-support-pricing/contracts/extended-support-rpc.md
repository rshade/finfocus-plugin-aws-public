# Contract: Extended Support on GetProjectedCost, GetActualCost, GetPricingSpec

Protocol: `finfocus.v1.CostSourceService`, finfocus-spec v0.7.13. No proto
change. The only response field this feature starts filling is
`GetProjectedCostResponse.cost_breakdown` (field 15).

## GetProjectedCost: RDS

Request (tags shown; the same keys are accepted on `attributes`, which win):

```yaml
resource:
  provider: aws
  resource_type: aws:rds/instance:Instance
  sku: db.m5.large
  region: us-east-1
  tags:
    engine: postgres
    engineVersion: "11.22"
    allocatedStorage: "100"
    storageType: gp2
    support_type: extended
    # extended_support_year: "3"   # optional, default "1-2"
```

Response (us-east-1 data, 2026-12-02):

```yaml
cost_per_month: 287.44
unit_price: 0.178
currency: USD
billing_detail: >-
  RDS db.m5.large PostgreSQL, 730 hrs/month + 100GB gp2 storage
  + extended support year 1-2, 2 vCPU x $0.1000/vCPU-hr
cost_breakdown:
  compute: 129.94
  storage: 11.5
  extended_support: 146.0
metadata:
  defaults_applied: extended_support_year=1-2
  estimate_quality: medium
  pricing_as_of: "2026-12-02T14:22:57Z"   # existing freshness keys, unchanged
growth_type: GROWTH_TYPE_STATIC
```

Rules:

- `cost_per_month` = `compute` + `storage` + `extended_support`.
- `extended_support` = rate per vCPU-hour x vCPU of the priced instance row
  x 730.
- `unit_price` is the instance hourly rate, as without the tag.
- The breakdown passes `pluginsdk.ValidateGetProjectedCostResponse`.

### Not priced

| Condition | `billing_detail` suffix |
| --- | --- |
| no `engine_version` | `(extended support not priced: engine_version is required)` |
| engine not recognized (e.g. `aurora-postgresql`) | `(extended support not priced: engine aurora-postgresql is not supported)` |
| no row for engine, version, year | `(extended support not priced: no price published for MySQL 8.4.3 in year 1-2)` |
| instance row has no vCPU | `(extended support not priced: vCPU count unknown for db.x.y)` |

`cost_per_month`, `unit_price`, and metadata equal the untagged response;
`cost_breakdown` is empty. When the engine tag is absent, MySQL is used for
both the rate and the fee, as today.

## GetProjectedCost: ElastiCache

```yaml
resource:
  provider: aws
  resource_type: aws:elasticache/cluster:Cluster
  sku: cache.r6g.large
  region: us-east-1
  tags:
    engine: redis
    numCacheNodes: "2"
    supportType: Extended
    extendedSupportYear: "3"
```

```yaml
cost_per_month: 782.56
unit_price: 0.206
billing_detail: >-
  ElastiCache cache.r6g.large (redis), 2 nodes, 730 hrs/month
  + extended support year 3, 2 nodes x $0.3300/node-hr
cost_breakdown:
  compute: 300.76
  extended_support: 481.8
```

Not priced (engine `valkey` or `memcached`, or a node type with no row):
suffix `(extended support not priced: no price published for cache.r6g.large Valkey in year 1-2)`.
ElastiCache does not read `engine_version`.

## Errors

| Condition | gRPC code | ErrorCode | Message |
| --- | --- | --- | --- |
| `support_type=extended` and `extended_support_year` not in `1-2`, `1`, `2`, `3` | `InvalidArgument` | `ERROR_CODE_INVALID_RESOURCE` | `invalid extended_support_year "4": use "1-2" or "3"` |

With any other `support_type`, the year is not read.

## GetActualCost

Prices from the same estimators. The actual cost is
`cost_per_month x runtime_hours / 730`, so the fee is included and pro-rated.
`GetActualCostResponse` has no breakdown; nothing else changes.

## GetPricingSpec: RDS

- Engine resolved the same way as `GetProjectedCost` (`postgres` to
  `PostgreSQL`, absent to `MySQL`).
- `rate_per_unit` = instance hourly rate (equal to `unit_price`).
- When the fee is priced, one assumption is added:
  `Extended support year 1-2: $0.1000 per vCPU-hour x 2 vCPU, billed in addition`.
- When requested but not priced, one assumption is added:
  `Extended support not priced: <reason>`.
- No `plugin_metadata` keys are added.

ElastiCache `GetPricingSpec` stays unsupported. `EstimateCost` returns $0 for
both services, as before.
