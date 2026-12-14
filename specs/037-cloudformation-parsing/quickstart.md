# Quickstart Validation Guide: CloudFormation Template Parsing

**Feature**: `037-cloudformation-parsing` | **Date**: 2026-12-09 | **Spec**: [spec.md](spec.md)

## Prerequisites

- Go `1.27.1+`
- `golangci-lint` (for `make lint`)
- Optional for manual RPC checks: `grpcurl`

## 1. Unit & SDK Conformance Tests

Run parser unit tests, regional plugin conformance (`plugintesting.RunCostParseConformance`), and router conformance:

```bash
go test -v ./pkg/cfnparse/... ./pkg/typeregistry/...
go test -v ./internal/plugin -run "TestCostParse|TestCFNFixtures"
go test -v ./internal/router -run "TestCostParse|TestResolveResourceTypes"
```

Expected outcomes:

- All YAML/JSON intrinsic, parameter, mapping, condition, cross-reference, and safety-guard tests pass.
- SDK conformance suite passes for both `AWSPublicPlugin` and `router.Plugin` (format rejection, mode handling, path traversal rejection, unique `source_id`, absent `unknown_properties`, 100-call determinism, metadata cross-check).
- End-to-end CFN fixture tests verify every mapped resource type parses cleanly and triggers the matching cost estimator in `GetProjectedCost`.

## 2. Full Suite, Linter & Cross-Platform Build Verification

```bash
make lint
make test
GOOS=windows GOARCH=amd64 go build ./cmd/finfocus-plugin-aws-public ./cmd/finfocus-plugin-aws-public-router
```

Expected outcomes:

- `make lint` exits 0 with zero `golangci-lint` issues.
- `make test` passes across all packages.
- Windows cross-compilation succeeds (verifying build-tagged root-open file helpers).

## 3. Manual gRPC Verification (Router & Single-Region Binary)

Start the router binary (or single-region binary) and note the announced `PORT=<port>` on stdout:

```bash
go run ./cmd/finfocus-plugin-aws-public-router
```

### Verify Discovery Metadata & Capability

```bash
grpcurl -plaintext 127.0.0.1:<PORT> finfocus.v1.CostSourceService/GetPluginInfo
```

Verify response includes:

- Capability `PLUGIN_CAPABILITY_COST_PARSE`
- Metadata `parse_formats: "cfn"`, `parse_input_modes: "content,path"`, `parse_max_input_bytes: "1048576"`

### Verify Standalone CloudFormation Type Resolution

```bash
grpcurl -plaintext -d '{
  "source_format": "SOURCE_FORMAT_CLOUDFORMATION",
  "source_types": ["AWS::EC2::Instance", "AWS::Serverless::Function", "AWS::VPC::Unknown"]
}' 127.0.0.1:<PORT> finfocus.v1.CostSourceService/ResolveResourceTypes
```

Verify `AWS::EC2::Instance` -> `aws:ec2/instance:Instance` and `AWS::Serverless::Function` -> `aws:lambda/function:Function`, with unknown types omitted.

### Verify CloudFormation Parsing (`CostParseService/Parse`)

```bash
TEMPLATE_B64=$(base64 -w0 <<'EOF'
AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Env:
    Type: String
    Default: dev
Resources:
  WebServer:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
  AppBucket:
    Type: AWS::S3::Bucket
EOF
)

grpcurl -plaintext -d "{
  \"format\": \"cfn\",
  \"files\": {\"files\": [{\"path\": \"template.yaml\", \"content\": \"$TEMPLATE_B64\"}]},
  \"options\": {\"parameters\": {\"AWS::Region\": \"us-east-1\"}}
}" 127.0.0.1:<PORT> finfocus.v1.CostParseService/Parse
```

Verify response returns `WebServer` (`aws:ec2/instance:Instance`, `sku: "t3.micro"`, `region: "us-east-1"`) and `AppBucket` (`aws:s3/bucket:Bucket`). See [cost-parse-cfn.md](contracts/cost-parse-cfn.md) for error cases and multi-file responses.
