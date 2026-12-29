# Data Model: Multi-AZ RDS Pricing

| Type | Change | Rule |
| --- | --- | --- |
| `pricing.RDSInstanceVariant` | `MultiAZ bool` | true for `deploymentOption` `Multi-AZ`, false for `Single-AZ`; other options are not indexed |
| `pricing.RDSInstanceQuery` | `MultiAZ bool` | must equal the variant's value |
| RDS storage index | key gains the deployment | `gp3` for Single-AZ, `gp3/Multi-AZ` for Multi-AZ; the lower rate wins a collision |
| `PricingClient.RDSStoragePricePerGBMonth` | `multiAZ bool` parameter | returns not found instead of the other deployment's rate |
| `plugin.rdsLookup` | `multiAZ bool` | both classes of a recommendation use it |
