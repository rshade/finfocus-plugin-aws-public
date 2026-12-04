# Quickstart: Extended Support Pricing

## Tag a resource

Tell the plugin that an RDS instance or ElastiCache cluster is on extended
support. The plugin never decides this itself.

| Key | Alias | Applies to | Values |
| --- | --- | --- | --- |
| `support_type` | `supportType` | EKS, RDS, ElastiCache | `extended` (anything else means standard) |
| `extended_support_year` | `extendedSupportYear` | RDS, ElastiCache | `1-2` (default), `3` |
| `engine_version` | `engineVersion` | RDS | the engine version, e.g. `11.22` |

RDS needs `engine_version` so the fee for that major version is found. A
Pulumi or Terraform `engineVersion` property already supplies it.

## Try it with grpcurl

Build the us-east-1 binary with real pricing and start it:

```bash
make build-default-region
./finfocus-plugin-aws-public-us-east-1   # prints PORT=<port>
```

Request an RDS estimate:

```bash
grpcurl -plaintext -d '{
  "resource": {
    "provider": "aws",
    "resource_type": "aws:rds/instance:Instance",
    "sku": "db.m5.large",
    "region": "us-east-1",
    "tags": {
      "engine": "postgres",
      "engine_version": "11.22",
      "allocatedStorage": "100",
      "support_type": "extended"
    }
  }
}' 127.0.0.1:<port> finfocus.v1.CostSourceService/GetProjectedCost
```

Expect `costPerMonth` 287.44 and
`costBreakdown` `{"compute": 129.94, "storage": 11.5, "extended_support": 146}`
(grpcurl prints field names in camelCase but keeps map keys as sent).
Remove `support_type` and the response matches the old estimate, with no
`costBreakdown`.

## Verify

```bash
go test ./internal/pricing/... ./internal/plugin/...
go test -tags=region_use1 -run 'TestEmbeddedData_ExtendedSupport' ./internal/pricing/...
```
