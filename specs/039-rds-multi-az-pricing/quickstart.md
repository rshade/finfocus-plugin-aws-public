# Quickstart: Multi-AZ RDS Pricing

```bash
go run ./tools/generate-pricing --regions us-east-1 --out-dir ./internal/pricing/data
go test ./internal/pricing/... ./internal/plugin/... -run 'RDS|MultiAZ'
go test -tags=region_use1 ./internal/pricing/... -run TestEmbeddedData_RDSMultiAZ
```

The region-tagged test checks the issue's rates against the real price list.
