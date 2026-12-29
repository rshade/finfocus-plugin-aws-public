# Contract: RDS responses with `multiAz: true`

No protocol change. Example values are for `db.t4g.medium` PostgreSQL with
100 GB of gp3 in `us-east-1`.

| RPC | Field | Value |
| --- | --- | --- |
| `GetProjectedCost` | `unit_price` | 0.129 |
| | `cost_per_month` | 117.17 |
| | `billing_detail` | `RDS db.t4g.medium PostgreSQL Multi-AZ, 730 hrs/month + 100GB gp3 storage` |
| `GetPricingSpec` | `rate_per_unit` | 0.129 |
| | `assumptions` | `Database engine: PostgreSQL Multi-AZ`, `Multi-AZ deployment` |
| `GetActualCost` | cost | Multi-AZ monthly cost x runtime hours / 730 |
| `GetRecommendations` | impact | Multi-AZ rates for both classes |

A rate that is not sold gives the existing "pricing unavailable" result: a $0
projected response, no actual-cost results, a zero-rate pricing specification,
and no recommendation. The detail names Multi-AZ:
`RDS SQL Server Express Multi-AZ instance type "db.t3.small" not found in pricing data`.
