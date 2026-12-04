# Quickstart: RDS License Model and SQL Server License Pricing

## Declare what you run

| Key | Alias | Values |
| --- | --- | --- |
| `engine` | | `oracle-ee`, `oracle-se2`, the `-cdb` variants, `sqlserver-ee`, `sqlserver-se`, `sqlserver-web`, `sqlserver-ex`, `sqlserver-dev-ee`, `db2-se`, `db2-ae`, `db2-ce`, `mysql`, `postgres`, `mariadb` |
| `licenseModel` | `license_model` | `license-included`, `bring-your-own-license`, `bring-your-own-media`, `marketplace-license` |

A Pulumi `aws.rds.Instance` or Terraform `aws_db_instance` already sends
both keys when the program sets them. With no `licenseModel`, the estimate
assumes License included where AWS sells it.

## Try it with grpcurl

Fetch real pricing data, which includes the new license offer, then build
and start the us-east-1 binary:

```bash
go run ./tools/generate-pricing --regions us-east-1 --out-dir ./internal/pricing/data
make build-default-region
./finfocus-plugin-aws-public-us-east-1   # prints PORT=<port>
```

Price SQL Server Standard on an unbundled class:

```bash
grpcurl -plaintext -d '{
  "resource": {
    "provider": "aws",
    "resource_type": "aws:rds/instance:Instance",
    "sku": "db.m7i.2xlarge",
    "region": "us-east-1",
    "tags": {"engine": "sqlserver-se"}
  }
}' 127.0.0.1:<port> finfocus.v1.CostSourceService/GetProjectedCost
```

Expect `unitPrice` 1.376, `costPerMonth` 1006.78, and
`costBreakdown` `{"compute": 519.76, "license": 484.72, "storage": 2.3}`.
Add `"licenseModel": "bring-your-own-media"` and `unitPrice` drops to 0.896.

Price Oracle with your own license:

```bash
grpcurl -plaintext -d '{
  "resource": {
    "provider": "aws",
    "resource_type": "aws:rds/instance:Instance",
    "sku": "db.m5.large",
    "region": "us-east-1",
    "tags": {"engine": "oracle-se2", "licenseModel": "bring-your-own-license"}
  }
}' 127.0.0.1:<port> finfocus.v1.CostSourceService/GetProjectedCost
```

Expect `unitPrice` 0.171. Without `licenseModel`, it is 0.438, with a
`license` share of 194.91.

## Verify

```bash
go test ./internal/pricing/... ./internal/plugin/...
go test -tags=region_use1 -run 'TestEmbeddedData_RDS' ./internal/pricing/...
```
