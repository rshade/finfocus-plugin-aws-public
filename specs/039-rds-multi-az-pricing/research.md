# Research: Multi-AZ RDS Pricing

Rates are from the `AmazonRDS` price list, version 20261218175724. All 12
supported regions were checked.

## R1. Use the Multi-AZ rows, not a multiplier

- **Decision**: index `deploymentOption` `Multi-AZ` rows next to `Single-AZ`.
- **Rationale**: `db.t4g.medium` PostgreSQL is $0.129, not 2 x $0.065. SQL
  Server Enterprise with a bundled license is 1.3 to 1.8 times Single-AZ on
  most classes, because the passive node needs no SQL Server license. In every
  region, each class, engine, edition, and license model has exactly one
  Multi-AZ rate.
- **Rejected**: doubling the Single-AZ rate.

## R2. Deployment is a field on the variant, not part of the map key

- **Decision**: `MultiAZ bool` on `RDSInstanceVariant` and `RDSInstanceQuery`.
  Selection drops variants of the other deployment first.
- **Rationale**: false means Single-AZ, so existing queries keep their meaning.
  Filtering first also keeps the BYOL twin and the model count within one
  deployment (FR-005).
- **Rejected**: a third key segment, which every caller and mock would have to
  build.

## R3. Usage types

- **Decision**: treat `Multi-AZUsage:` and `MirrorUsage:` as instance-hour
  usage, like `InstanceUsage:`.
- **Rationale**: these are the only usage types on Multi-AZ rows. SQL Server
  uses `MirrorUsage:`. The preference guards against an `UnusedBox:` twin that
  lacks the unbundled flag.

## R4. Unbundled SQL Server license

- **Decision**: no formula change.
- **Rationale**: Multi-AZ rows carry `windowslicensemultiplier` 2 in every
  region, and Single-AZ rows carry 1. The formula
  `vCPU x (SQL Server + Windows x multiplier)` already gives one SQL Server
  license and two Windows licenses.

## R5. Storage

- **Decision**: index `Multi-AZ` storage only.
- **Rationale**: `Multi-AZ (SQL Server Mirror)` repeats the same rates. The one
  exception is a $0.001 io2 variant in `ca-central-1`.

## R6. Extended support

- **Decision**: count the vCPUs of both nodes.
- **Rationale**: AWS states that the charges apply to standby instances in
  Multi-AZ deployments, and it publishes no Multi-AZ fee row.

## R7. Aurora

- **Decision**: Aurora cluster members always query Single-AZ rows.
- **Rationale**: the price list has no other Aurora rows, and Aurora
  availability comes from adding members.
