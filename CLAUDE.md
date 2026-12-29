# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is `finfocus-plugin-aws-public`, a fallback FinFocus plugin that estimates AWS resource costs using public AWS on-demand pricing data, without requiring CUR/Cost Explorer/Vantage data access. The plugin implements the gRPC CostSourceService protocol and is invoked as a separate process by FinFocus core.

## Quick Reference (Most Used Commands)

```bash
# Initial setup (REQUIRED before first build)
make develop                    # Install deps + generate pricing + carbon data

# Daily development
make build-default-region       # Build us-east-1 with real pricing (RECOMMENDED)
make test                       # Run all unit tests
make lint                       # Run linter (includes embed verification)

# Single test
go test -v ./internal/plugin/... -run TestMyFunction

# Build verification (single region is sufficient)
go build -tags region_use1 ./cmd/finfocus-plugin-aws-public

# Integration tests
go test -tags=integration ./internal/plugin/... -run TestIntegration_TraceIDPropagation
```

⚠️ **NEVER use `make build` for releases** - it uses fallback pricing and all costs return $0.

## Code Style

Go 1.27+: Follow standard conventions
- **No Dummy Data:** Do not create dummy, fake, or hardcoded placeholder data for core functionality (especially pricing). Always implement fetchers for real authoritative data sources (e.g., AWS Price List API).
- **Validation Pattern:** For parsing numeric tags with bounds checking, use validation helper methods that return validated values and log warnings for invalid inputs. Example: `validateNonNegativeFloat64(traceID, "tag_name", value)` returns 0 and logs warning if value is negative or unparseable. This ensures consistent error handling across all tag parsing.
- **Zero-Cost Resources:** AWS resources with no direct cost (VPC, Security Groups, Subnets, Internet Gateways, Route Tables, Route Table associations, Routes) return $0 estimates gracefully instead of SKU errors. An `aws:ec2/*` type is claimed only when it is a zero-cost pattern, the Elastic IP (`ec2/eip`, matched first), or a priced path in `classicPricedPaths` (`ec2/instance`, `ec2/volume` for EBS, `ec2/natgateway`); any other EC2 type is unsupported, so add a zero-cost pattern for every free EC2 networking type. Add a classic path to `classicPricedPaths` only when its estimator prices that exact type. The pattern match is token-aware (`ec2/route` does not match `ec2/routetable`). Each cost RPC keeps its own zero-cost `case` list in `projected.go`, `actual.go`, and `pricingspec.go`; `TestZeroCostPulumiPatterns_AllCostRPCs` fails when one is missed.
- **Elastic IPs are not zero-cost.** AWS bills every public IPv4 address, so `aws:ec2/eip:Eip` has its own estimator (`internal/plugin/eip.go`); never add it to `ZeroCostServices`. `aws:ec2/eipAssociation:EipAssociation` is free and is zero-cost.
- **Prefer SDK Parsers:** Use battle-tested SDK packages (e.g., `github.com/aws/aws-sdk-go-v2/aws/arn`) over hand-rolled implementations for standard formats. "Air-gapped" means no runtime network calls, not no compile-time dependencies — imported packages compile to static code with zero network capability. Layer domain-specific validation on top of SDK parsing.

## Roadmap
**Important** Keep Roadmap up to date with every PR
- Roadmap: @ROADMAP.md
- Work queue: the ROADMAP.md "Immediate Focus" section sets the order for
  `/pick-issue` (`.claude/commands/pick-issue.md`), and each entry names its
  dependencies. The command takes one issue per run to an open PR and stops;
  the owner merges
- Spot pricing belongs in finfocus-plugin-aws-ce, not here (CONTEXT.md rule 5)

## Architecture

### Plugin Protocol (Multi-Protocol)

- The plugin implements **CostSourceService** from `finfocus.v1` proto (see `../finfocus-spec/proto/finfocus/v1/costsource.proto`)
- **Not** stdin/stdout JSON - uses multi-protocol serving with PORT announcement
- Supports gRPC, gRPC-Web, and Connect protocols on a single HTTP endpoint (when web enabled)
- On startup: plugin writes `PORT=<port>` to stdout, then serves on 127.0.0.1
- Core connects via gRPC and calls methods like `GetProjectedCost()`, `Supports()`, `Name()`
- **One resource per RPC call** (not batch processing)
- Uses **pluginsdk.Serve()** from `finfocus-spec/sdk/go/pluginsdk` for lifecycle management
- The router forwards single-region errors from finfocus-spec v0.8.0’s
  `pluginsdk.Client`, which carries the child’s code, message, and details
  through `GRPCStatus()`. Router test handlers use Connect v2.
- Optional web serving with CORS support via `FINFOCUS_PLUGIN_WEB_ENABLED=true`
- Graceful shutdown on context cancellation

### Required gRPC Methods

- **Name()**: Returns the registry name `aws-public`. Core
  matches routing rules and `--adapter` against it. Both `Name()` methods,
  both `PluginInfo.Name` fields, the logger names, and `sourceAWSPublic` use
  `pluginid.Name` (`internal/pluginid`). Binary names keep the
  `finfocus-plugin-aws-public` prefix (#502)
- **Supports(ResourceDescriptor)**: Checks if plugin supports a resource type/region
- **GetProjectedCost(ResourceDescriptor)**: Returns cost estimate for **one** resource
- **GetPricingSpec(ResourceDescriptor)** (optional): Returns detailed pricing info

### Actual cost resource (finfocus-spec v0.7.4+)

When `GetActualCostRequest.resource` is set, `GetActualCost` prices from that
descriptor: provider, resource type, SKU, region, attributes, and the
descriptor's own tags (for example EBS size). Request tags stay cloud labels.
The multi-region router uses that descriptor's region even when the region
string is empty. A provider or resource-type prefix that does not match
`/aws/` is rejected before that lookup, so a foreign resource never launches
a child. `aws`, `aws-public`, and `aws-native` match. When `resource`
is unset, the plugin falls back to the ARN, then a JSON `resource_id`, then
request tags. `resource_id` stays required.

### Capability metadata (finfocus-spec v0.7.3+)

`GetPluginInfo` returns an explicit, non-empty `Capabilities` list and does
not build legacy `supports_*` metadata. The SDK backfills missing `supports_*`
keys from that list and logs unmapped-capability warnings itself. Keep the
list explicit: an empty list makes the SDK infer capabilities from
implemented interfaces, which would advertise the router's `GetBudgets` and
`DismissRecommendation` stubs. `HandleDryRun` is a real handler, so
`PLUGIN_CAPABILITY_DRY_RUN` stays on the router list.

Both binaries build the SDK configuration from the served plugin's
`GetPluginInfo` after applying the optional policy wrapper. The SDK fills
`Supports.CapabilitiesEnum` from this list and derives the legacy map on
both supported and declined responses. The router clears the child's
capability fields so its own list applies even with an older child.
`POLICY_SOURCE` appears only when enabled. Resource-specific metrics stay
in `SupportedMetrics`.

### Plugin settings (finfocus-spec v0.7.6+)

`GetPluginInfoResponse.settings` tells the host which environment variables a
binary reads, so the host can show and inject them. The lists live in
`internal/pluginsettings` (`Region()` and `Router()`) and are wired into both
`GetPluginInfo` methods and both `main.go` `PluginInfo` structs. A plugin that
implements `PluginInfoProvider` takes precedence over `ServeConfig.PluginInfo`,
so the method is the one the host sees. Rules:

- Add a setting here whenever code starts reading a new `FINFOCUS_*` variable,
  and keep `DefaultValue` equal to the default the reading code applies.
  `TestSettingsEnvNames` pins the variable names.
- This plugin reads no credentials, so nothing is `Required` or `Secret`.
  `TestSettingsHoldNoSecrets` fails if that changes without a decision.
- Do not advertise `PORT`, `FINFOCUS_PLUGIN_PORT`, or the test-mode variables.
  The host or the test harness sets those, and users should not.
- A malformed list (bad key, default that does not parse for its type,
  duplicate key or env) fails `Serve` for `ServeConfig.PluginInfo`, and fails
  the `GetPluginInfo` RPC with `Internal` for a `PluginInfoProvider`. The
  package test runs the same `ValidatePluginSettings` check.

### Support policy source (finfocus-spec v0.8.1+)

`FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY` (`off` by default, `advisory`,
`mandatory`; `pluginsettings.ParseSupportPolicy`) turns on one
`PolicySourceService` rule, `aws-extended-support`
(`internal/plugin/support_policy.go`). An invalid value stops either binary
at startup. Rules:

- The SDK registers `PolicySourceService` for any served value that has
  `EvaluatePolicies`, so the method lives only on the wrappers
  `plugin.SupportPolicySource` and `router.PolicySource`. Each `main.go` serves
  the wrapper only when the setting is on, and the wrapper's `GetPluginInfo`
  appends `PLUGIN_CAPABILITY_POLICY_SOURCE`. Never add `EvaluatePolicies` to
  `AWSPublicPlugin` or the router `Plugin`, or "off" would still serve it.
- `EvaluateSupportPolicies` is pure: it takes no prices and no region. The
  router calls it in process (it imports `internal/plugin` for this, an owner
  decision; no pricing data is linked) and never launches a child for it.
- Phases come from `newSupportQuote` and `rdsSupportQuote`, never the
  `estimate*` path. The horizon is `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS`,
  and `withinSupportHorizon` is the one boundary shared with the upgrade
  recommendations: a deadline exactly at the horizon fails.
- NOT_APPLICABLE removes a resource from the host's compliance total, so it is
  only for types the rule does not cover, non-AWS providers, and recognized
  engines without extended support. A missing, Pulumi-unknown, or
  unrecognized engine or version is an unset result, never PASS.
- The rule reads its inputs with `policyInput` (`resourceInputs`), not
  `pricingTags`: `pricingTags` skips an unknown attribute and falls back to a
  tag, which would judge a stale version. In `supportVersion`, a malformed
  Aurora MySQL version (`3.invalid`, `8.0.mysql_aurora.invalid`) maps to no
  major, and only Redis accepts the `6.x` wildcard (the Terraform and Pulumi
  spelling), as major 6.
- `policyNativeTypes` maps `aws-native:rds:DbCluster`,
  `aws-native:elasticache:CacheCluster`, and
  `aws-native:elasticache:ReplicationGroup` to their classic types. The cost
  RPCs refuse or decline them, but the rule reads only engine and version,
  which those schemas carry. Without the map they were NOT_APPLICABLE, which
  hid old clusters from compliance.
- `support_type` and the EKS upgrade policy do not change the outcome.

### Handler status codes (finfocus-spec v0.7.5+)

`pluginsdk.Server` no longer rewraps handler errors as `Internal` for
`Supports`, `GetRecommendations`, `GetBudgets`, `DismissRecommendation`,
`DryRun`, and `GetPluginInfo`. A gRPC status a handler returns reaches the
host unchanged, details included. `Unimplemented` means "use the SDK
default", so the router's `GetBudgets` and `DismissRecommendation` stubs get
the SDK's not-a-provider response. To refuse a request, return a different
code. The router forwards child statuses as they are, which is safe because
the children are this plugin's own binaries. Never pass through a status from
a third-party upstream.

`include_dismissed` on `GetRecommendationsRequest` does nothing here. The
plugin is stateless and stores no dismissals.

### ResourceDescriptor (Proto Input)

```protobuf
message ResourceDescriptor {
  string provider = 1;       // "aws"
  string resource_type = 2;  // "ec2", "ebs", "s3", etc.
  string sku = 3;            // instance type (e.g., "t3.micro") or volume type (e.g., "gp3")
  string region = 4;         // "us-east-1", "us-west-2", etc.
  map<string, string> tags = 5;  // For EBS, may contain "size" or "volume_size"
  google.protobuf.Struct attributes = 6; // Host properties. Checked before tags.
}
```

### Pricing inputs (attributes, then tags)

`GetProjectedCost`, `GetPricingSpec`, `GetActualCost`, and `EstimateCost`
build one lookup per request in `internal/plugin/inputs.go`. The lookup
reads `attributes` first, then tags. An empty string and a null attribute
are skipped. A present empty tag is returned so the caller can reject it
(NAT Gateway). Integers above 2^53 arrive as strings and are parsed with
`ParseInt`.

`pricingTags` in `internal/plugin/attr_aliases.go` is the map estimators
read. It copies tags, overlays attribute scalars, then writes each resolved
alias onto the canonical key and every alias key. The Pulumi unknown
placeholder (`pulumiUnknownValue` in `inputs.go`) counts as absent there,
like an empty value, so an unknown attribute or alias never hides a known
value. The incoming descriptor is cloned and left unchanged. Attribute
values stay on the struct.

Within one source, the earlier key wins. RDS checks the Pulumi name before
the legacy snake_case name (`storageType`, then `storage_type`). Every other
service checks the canonical key before its aliases. An attribute alias still
beats a canonical tag, because every attribute key is checked before any tag.

`canonicalizeResource` copies an alias tag onto an empty canonical tag and
derives a SKU only when `sku` is empty. Derived values are real inputs, so
they stay out of `defaults_applied`. A second canonicalize pass is
idempotent.

SKU is optional for ASG, S3, Lambda, DynamoDB, NAT Gateway, CloudWatch,
ElastiCache, and ELB. Those requests use
`ValidateProjectedCostRequestLenient`, then require provider `aws` and a
region. An empty region uses the plugin region only for S3, IAM, and
zero-cost services. S3, NAT Gateway, and CloudWatch keep their estimator
defaults when no SKU is present. ElastiCache fills `nodeType`. Lambda fills
memory MB. DynamoDB fills `billingMode`. ELB fills `loadBalancerType`
(`application` to `alb`, `network` to `nlb`, `gateway` to `gwlb`).

`aws-native:` type tokens resolve in `internal/plugin/aws_native.go`.
`classicAWSType` rewrites `aws-native:<mod>:<Res>` to
`aws:<mod>/<lowerFirst(Res)>:<Res>`, and `normalizeResourceType` classifies
that with the strict classic path. Some types are claimed before the per-service
table: Elastic IPs, every `aws:iam/` type and the `ZeroCostPulumiPatterns`
networking types (the last two at zero cost), EKS Fargate pods, ECS services,
and the EKS cluster and node group, S3 bucket, and EFS file system paths. So
`aws-native:iam:Role` is supported at $0 with no override. Everything else must
be in `classicPricedPaths`, so a native token whose rewrite is not priced is
refused without an entry. `awsNativeOverrides` is checked first. A classic
entry renames a token to its real twin (`cloudwatch:Alarm`, `logs:LogGroup`,
`rds:DbInstance`, `ec2:Volume`, which must reach `ebs/volume` so `EstimateCost`
uses the EBS path).
A service entry prices a token with no twin. `awsNativeDeclines` holds the five
tokens whose twin is priced by the right service but whose estimator reads
classic input names the aws-native schema does not carry (`dynamodb:Table`,
`ecs:Service`, `efs:FileSystem`, `eks:Nodegroup`, `elasticache:ReplicationGroup`).
Add a decline only with a test that proves the decision. Raw-type readers
(`isCloudWatchAlarm`, `auroraResourceType`, `parsePulumiResourceType`,
`setGrowthHint`, the reason in `Supports`) go through `classicAWSType`.
To add a priced token, use a genuine descriptor in
`internal/plugin/testdata/aws_native_heuristic/` and a twin-parity test.
Rewrite-correct tokens need no entry. Tokens that must stay refused go in
`internal/plugin/testdata/aws_native_heuristic/unsupported.txt`, which
`TestAWSNativeTokens_EveryRPCRefusesUnsupported` checks.
`aws-native:lambda:WebFunction` is usage-based: supported, $0, and SKU-optional,
and it never takes a Lambda function rate.
An `aws-native` instance's disks come from `blockDeviceMappings`
(`internal/plugin/ec2_block_devices.go`). Every entry with an `ebs` block is
priced at its EBS GB-month rate, labeled by device name; none is guessed to be
the root. Instance store and `noDevice` entries have no `ebs` block and add
nothing. Attributes are read before the `blockDeviceMappings.<n>.*` tags; the
plain `blockDeviceMappings` tag is a lossy string and is never parsed. Classic
`rootBlockDevice` is priced the same way, and classic `ebsBlockDevices` is not
priced.

Do not log `attributes`. Tag logs go through `sanitizeTagsForLogging`.
Production `GetTags()` calls stay in `inputs.go` and in those log lines.
`TestProductionGetTagsStayInInputs` enforces that.

Terraform fixtures live in `internal/plugin/testdata/terraform/`.
`TestTerraformMappingsHaveFixtures` fails when a mapping has no fixture.
The fixture plugin uses a mock pricing client because the fallback
RDS, Lambda, and DynamoDB embeds have empty product maps.

CloudFormation and SAM template parsing lives in the standalone exported
package `pkg/cfnparse`, implementing `CostParseService/Parse` (`format: "cfn"`)
on both `AWSPublicPlugin` (`internal/plugin/parse.go`) and `router.Plugin`
(`internal/router/parse.go`), and registering `SOURCE_FORMAT_CLOUDFORMATION` in
`pkg/typeregistry`. CloudFormation fixtures live in
`internal/plugin/testdata/cfn/` (`TestCFNMappingsHaveFixtures`, `TestCFNFixtures`).
A supplied `AWS::Region` is stamped on every parsed resource, including S3,
IAM, and zero-cost types; regional classification only decides whether
`AWS::Region` is required. The router declines a descriptor with no region,
so leaving it off global types would price them on a regional binary but not
through the router (`TestCostParse_RouterPlacesGlobalAndZeroCostResources`).
Intrinsic evaluation shares one budget per request, across every file:
`MaxEvalSteps` steps and `MaxEvalBytes` of built strings, charged before
allocation, plus a request-context check. A breach is `InvalidArgument`
naming the file. Parameter defaults and mapping values are evaluated once
per template and shared (`memoEval`), so chained references no longer cost
`2^levels`; a result cut short by `MaxNestingDepth` is not cached, which is
the case the step cap still bounds
(`TestSafety_StepBudgetBoundsDepthCutFanOut`). Every new string producer
must charge `chargeBytes`, or a shared value becomes an amplifier again.
A reused cached list or mapping is charged its expanded size
(`chargeShared`): lists of references to a cached list nest it `2^levels`
times at constant evaluation cost, and `structpb` would walk every leaf
(`TestSafety_SharedListsAreCharged`). A scalar's dynamic-reference scan
is cached per node (`dynamicScalars`): rescanning a 1 MiB scalar on each of
a million steps took about 28 s (`TestSafety_LargeScalarsAreScannedOnce`).
Conditions follow the same rules: each condition node charges a step
(`enterNode`), and a condition result cut short by the depth limit is not
cached, or a deep chain would cache a false condition as unknown for every
later resource (`TestMapper_DepthCutConditionsAreNotCached`,
`TestSafety_ConditionFanOutIsBounded`). A
descriptor that breaks a protocol limit (`pluginsdk.ValidateResourceDescriptor`)
is `InvalidArgument` too; `Internal` is left for real parser bugs. Byte-cap
tests must keep the built string out of the resource (an `Fn::Sub` local
variable does this), or the descriptor limit rejects it first and the test
passes without the byte cap.

### GetProjectedCostResponse (Proto Output)

```protobuf
message GetProjectedCostResponse {
  double unit_price = 1;       // Hourly rate for EC2, GB-month rate for EBS
  string currency = 2;         // "USD"
  double cost_per_month = 3;   // Total monthly cost (730 hours for EC2)
  string billing_detail = 4;   // Human-readable assumptions (e.g., "On-demand Linux, shared tenancy, 730 hrs/month")
}
```

### Metadata Enrichment (v0.4.14+)

The plugin enriches `GetProjectedCostResponse` with metadata fields for FinFocus Core's advanced features:

#### Pricing freshness

Successful, priced `GetProjectedCost` and `GetPricingSpec` responses include
`pricing_as_of` (the embedded Price List `publicationDate` for the offer that
priced the resource) and `pricing_version`. EBS and ASG use the EC2 file.
Elastic IP uses the VPC file. NAT Gateway uses whichever offer supplied
the selected rate (EC2 when that hourly rate is present, otherwise VPC).
Fargate uses the ECS file. A response that did not look up a rate
(missing SKU, unsupported type, EC2 or EXTERNAL launch) is not stamped.
Zero-cost and unknown types are not stamped. `GetPluginInfo` reports the
oldest date as `pricing_as_of` and one `pricing_version.<service>` key per
loaded file. Fallback embeds add `pricing_source=fallback`. These keys are
merged with `defaults_applied` and `estimate_quality` and do not replace them.
`billing_detail` is unchanged.

#### Growth Type Hints

- **Field:** `growth_type` (GrowthType enum)
- **Purpose:** Indicates cost growth pattern for forecasting models (Cost Time Machine)
- **Values:**
  - `GROWTH_TYPE_STATIC`: Fixed cost (EC2, EBS, EKS, ELB, NAT Gateway, CloudWatch, ElastiCache, RDS)
  - `GROWTH_TYPE_LINEAR`: Accumulates linearly (S3, DynamoDB)
  - `GROWTH_TYPE_UNSPECIFIED`: Default if field unavailable
- **Implementation:** Static service classification map in `internal/plugin/classification.go`

#### Dev mode and topology linking (not implemented)

Neither feature exists. #233 closed #208 and #209 with two placeholders,
`hasUsageProfile` and `hasLineage` in `internal/plugin/enrichment.go`, which
always return false; both issues were reopened on 2026-12-17. There is no
`applyDevMode` or `extractLineage`, and no estimate reads either field.

- **Dev mode (#209):** finfocus-spec v0.8.3 carries `usage_profile` on
  `GetProjectedCostRequest` and `GetRecommendationsRequest`, not on
  `ResourceDescriptor`, which is what `hasUsageProfile` takes.
- **Topology (#208):** `lineage` is a `LineageNode` the host sets on
  `ResourceDescriptor`, and `ActualCostResult` carries one.
  `GetProjectedCostResponse` has no lineage field, so the plugin cannot attach
  lineage to a projected estimate.
- #264 removes the placeholders once #208 and #209 are decided.

#### Implementation Patterns

- **Thread Safety:** Read-only constant maps, no shared mutable state
- **Backward Compatibility:** Optional fields default to zero values when unavailable
- **Logging:** Structured zerolog INFO messages when metadata is applied
- **Performance:** < 10ms enrichment overhead, < 100ms total RPC response
- **Multi-Protocol Support:** Plugin supports gRPC, gRPC-Web, and Connect protocols via connect-go

### Error Handling

- Uses **ErrorCode enum** from proto (not custom codes)
- Key error codes:
  - `ERROR_CODE_UNSUPPORTED_REGION`: Resource region doesn't match plugin binary region
  - `ERROR_CODE_INVALID_RESOURCE`: Missing required ResourceDescriptor fields
  - `ERROR_CODE_DATA_CORRUPTION`: Embedded pricing data is corrupt
- ERROR_CODE_UNSUPPORTED_REGION includes `ErrorDetail.details` map with:
  - `pluginRegion`: The region this binary supports
  - `requiredRegion`: The region the resource needs

### Critical vs Non-Critical Service Policy (v0.0.12+)

The plugin initialization (`internal/pricing/client.go`) handles pricing data loading errors differently based on service criticality:

**Critical Services (EC2, EBS):**
- **Definition:** Primary cost drivers, most commonly estimated services.
- **Failure Policy:** Initialization **FAILS** if pricing data cannot be loaded. The plugin will exit with a fatal error.
- **Reasoning:** Without EC2/EBS pricing, the plugin is functionally useless for most users.

**Non-Critical Services (S3, RDS, EKS, Lambda, DynamoDB, ELB, CloudWatch):**
- **Definition:** specialized services, stubbed implementations, or secondary cost drivers.
- **Failure Policy:** Initialization **CONTINUES** with a warning log. The service will return $0 estimates or error on specific requests, but the plugin remains operational.
- **Reasoning:** A failure in a niche service should not prevent the plugin from estimating core resources.
- **Promotion:** Services can be promoted to "Critical" once they are fully stable and deemed essential for all users.

### Region-Specific Binaries
- **One binary per AWS region** using GoReleaser with build tags
- Binary naming: `finfocus-plugin-aws-public-<region>` (e.g., `finfocus-plugin-aws-public-us-east-1`)
- Each binary embeds only its region's pricing data via `//go:embed`
- Build tag mapping (12 regions):
  - `us-east-1` → `region_use1`
  - `us-west-1` → `region_usw1` (N. California)
  - `us-west-2` → `region_usw2`
  - `ca-central-1` → `region_cac1`
  - `eu-west-1` → `region_euw1`
  - `ap-southeast-1` → `region_apse1` (Singapore)
  - `ap-southeast-2` → `region_apse2` (Sydney)
  - `ap-northeast-1` → `region_apne1` (Tokyo)
  - `ap-south-1` → `region_aps1` (Mumbai)
  - `sa-east-1` → `region_sae1` (São Paulo)
  - `us-gov-west-1` → `region_govw1` (GovCloud)
  - `us-gov-east-1` → `region_gove1` (GovCloud)

### Embedded Pricing Data

**Per-Service Architecture (v0.0.12+):**

Pricing data is embedded as separate per-service JSON files for maintainability:

| Service | File Pattern | Typical Size |
|---------|--------------|--------------|
| EC2 | `ec2_{region}.json` | ~154MB |
| RDS | `rds_{region}.json` | ~7MB |
| EKS | `eks_{region}.json` | ~800KB |
| Lambda | `lambda_{region}.json` | ~450KB |
| S3 | `s3_{region}.json` | ~300KB |
| DynamoDB | `dynamodb_{region}.json` | ~22KB |
| ELB | `elb_{region}.json` | ~13KB |
| EFS | `efs_{region}.json` | ~12KB |
| RDS license fees | `rdslicense_{region}.json` | ~10KB |

**Build Process:**

1. `tools/generate-pricing` fetches AWS public pricing per service
2. Filters out Reserved Instance and Savings Plans terms (see [Pricing Term Filtering](#pricing-term-filtering))
3. Output: `internal/pricing/data/{service}_{region}.json` files
4. Files embedded via `//go:embed` in region-specific files (`embed_use1.go`, etc.)

**Parallel Initialization:**

The pricing client uses parallel goroutines for fast initialization:

```go
// In client.go init()
var wg sync.WaitGroup
wg.Add(7)  // One goroutine per service

go func() { defer wg.Done(); c.parseEC2Pricing(rawEC2JSON) }()
go func() { defer wg.Done(); c.parseS3Pricing(rawS3JSON) }()
// ... other services ...

wg.Wait()  // Wait for all parsing to complete
```

Each parser writes to its own dedicated index, so no locking is needed. Region is
captured from EC2 data (largest/most reliable) after all parsing completes.

**Performance Tracking:**

Run benchmarks to detect parsing regressions:

```bash
go test -tags=region_use1 -bench=BenchmarkNewClient -benchmem ./internal/pricing/...
```

`TestParallelParsing_NoRace` builds several pricing clients at once so the
race detector can see the parallel service parse. `make test-race` runs the
pricing package with `-race` on the fallback embed. After pricing data is
generated, `make test-race RACE_TAGS=-tags=region_use1` runs it against the
us-east-1 files. CI runs the fallback form.

**Thread Safety:**

- `sync.Once` ensures parsing happens exactly once
- Lookup methods are read-only after initialization
- Safe for concurrent gRPC calls

### Pricing Term Filtering

The pricing generator (`tools/generate-pricing`) filters AWS pricing data to keep only
On-Demand terms, reducing binary size significantly while maintaining full functionality:

| Service | With RI/SP | OnDemand Only | Reduction |
|---------|------------|---------------|-----------|
| EC2     | ~400MB     | ~154MB        | 61%       |
| Other services | Varies | Minimal savings | <5% |

**What is filtered:**

The AWS Price List API returns multiple term types in the `terms` object:

- **OnDemand** (KEPT): Pay-as-you-go pricing with no commitment
- **Reserved** (FILTERED): Reserved Instance pricing (1yr, 3yr upfront commitments)
  - Typically 30-75% discount vs OnDemand, but requires commitment
  - ~14,000 SKUs for EC2 in us-east-1 alone
- **savingsPlan** (FILTERED): Savings Plans pricing (flexible discount program)

**Why filter:**

1. **Binary size**: Reduces EC2 data from ~400MB to ~154MB (61% reduction)
2. **Scope alignment**: Plugin only supports On-Demand pricing for v1
3. **User expectation**: On-demand is the default/fallback pricing model

**Implications for users:**

- Plugin estimates **On-Demand costs only**
- Reserved Instance and Savings Plans discounts are NOT reflected
- For RI/SP pricing, users need different data sources (CUR, Cost Explorer, Vantage)

**Code location:** `tools/generate-pricing/main.go` in `fetchServicePricingRaw()` function, lines 188-211.

### ⚠️ CRITICAL: No Pricing Data Filtering

**DO NOT filter, trim, or strip pricing data in `tools/generate-pricing`.**

The v0.0.10 and v0.0.11 releases were broken because aggressive filtering was
added to `tools/generate-pricing/main.go` that stripped 85% of pricing data:

- EC2 products reduced from ~90,000 to ~12,000
- EBS volume pricing was missing
- Many instance types returned $0

**Rules for pricing data handling:**

1. **Merge ALL products** - The `generateCombinedPricingData()` function must
   merge all products without filtering
2. **Keep ALL attributes** - Do not strip product attributes to "required"
   fields
3. **Keep ALL terms** - Merge all OnDemand terms without filtering by
   ProductFamily
4. **No "optimization"** - Do not add filtering to "reduce binary size" - the
   full data is required

**Immutable tests prevent regression:**

- `TestEmbeddedData_EC2Size` - Fails if EC2 data < 100MB (v0.0.10 had ~5MB)
- `TestEmbeddedData_EC2ProductCount` - Fails if < 50,000 (v0.0.10 had ~16,000)

**If you need to change `tools/generate-pricing/main.go`:**

1. Verify the generated JSON is still ~150MB for us-east-1
2. Run `go test -tags=region_use1 ./internal/pricing/...` to verify thresholds
3. Check that product count is ~98,000 for us-east-1

### Service Support (v1)

**Fully implemented:**

- EC2 instances
- EBS volumes
- EKS clusters
- DynamoDB (On-Demand and Provisioned modes)
- ElastiCache (Redis, Memcached, Valkey engines)
- Elastic Load Balancing (ALB/NLB) - Application Load Balancers and Network Load Balancers
- NAT Gateway
- CloudWatch (Logs ingestion/storage, custom metrics)
- S3 (Storage per GB-month by storage class)
- Lambda (Requests + compute GB-seconds, x86_64/arm64 architecture support)
- RDS (Instance hours + storage, Multi-engine support)
- Auto Scaling Groups (EC2 pricing × desired capacity, carbon estimation)
- EKS Fargate pods (`aws:eks/fargate:Pod`, vCPU and GiB rates)
- ECS Fargate services (`aws:ecs/service:Service`, vCPU, memory, ephemeral storage, Windows fee)
- Amazon EFS (storage per class, provisioned and elastic throughput, carbon estimation)
- Elastic IPs (public IPv4 address, hourly)

## Directory Structure

```text
cmd/
  finfocus-plugin-aws-public/          # gRPC service entrypoint (CostSource + CostParse)
    main.go                            # Calls pluginsdk.Serve()
  finfocus-plugin-aws-public-router/   # Multi-region router gRPC entrypoint
    main.go                            # Routes regional RPCs and handles CostParse directly
pkg/
  cfnparse/          # Standalone CloudFormation & SAM YAML/JSON parser (CostParse format "cfn")
internal/
  carbon/
    constants.go     # PUE, default utilization, hours per month
    estimator.go     # CarbonEstimator interface and CCF formula
    grid_factors.go  # AWS region grid emission factors
    instance_specs.go  # go:embed CSV parsing with sync.Once
    utilization.go   # Utilization priority logic
    data/
      ccf_instance_specs.csv  # Embedded CCF instance power data
  plugin/
    plugin.go        # Implements Plugin & CostParseProvider interfaces from pluginsdk
    parse.go         # CostParseService/Parse handler (format: "cfn")
    support_policy.go  # aws-extended-support rule and SupportPolicySource wrapper
    supports.go      # Supports() logic for resource type + region checks
    projected.go     # GetProjectedCost() logic for EC2/EBS/stubs
    pricingspec.go   # Optional GetPricingSpec() logic
    inputs.go        # Attribute-then-tag lookup
    attr_aliases.go  # Terraform and Pulumi name aliases, optional SKU
  pricing/
    client.go        # Pricing client with thread-safe lookup methods
    embed_*.go       # Region-specific embedded pricing (build-tagged)
  router/
    router.go        # Multi-region router and capability advertisement
    parse.go         # Direct in-process CostParseService/Parse handler
    policy.go        # In-process PolicySourceService wrapper (setting on only)
  typeregistry/
    typeregistry.go  # SOURCE_FORMAT_TERRAFORM and SOURCE_FORMAT_CLOUDFORMATION mappings
  config/
    config.go        # Configuration (currency, discount factor)
tools/
  generate-pricing/
    main.go          # Build-time tool to fetch/trim AWS pricing
  parse-regions/
    main.go          # CLI tool to parse regions.yaml (replaces fragile sed/awk)
data/
  aws_pricing_*.json  # Generated pricing files (not in git)
```

## Build Tag System (CRITICAL)

**The plugin uses Go build tags to embed region-specific AWS pricing data. This is CRITICAL for production.**

Region-to-tag mappings live only in `internal/pricing/regions.yaml`. The
scripts (`scripts/region-tag.sh`, `build-region.sh`, `release-region.sh`) read
it through `scripts/lib/region-mappings.sh`, and `make verify-region-mappings`
(part of `make lint`) fails if a script or the Makefile carries its own table.
Adding a region needs no script edit.

`release.yml` (workflow name `GoReleaser`, which `docker-publish.yml`
watches) runs `plan`, one `region` job per region, `router`, then
`publish`. Only `publish` has `contents: write`, and it uploads only when
every job succeeded and the archive count is `regions x 6 + 6`. A
`dry_run` dispatch uploads nothing and keeps the asset list as the
`release-dry-run` artifact.

### How It Works

The plugin has 12 region-specific embed files in `internal/pricing/`:
- `embed_use1.go` (us-east-1) → requires `-tags=region_use1`
- `embed_usw2.go` (us-west-2) → requires `-tags=region_usw2`
- `embed_euw1.go` (eu-west-1) → requires `-tags=region_euw1`
- `embed_apse1.go` (ap-southeast-1) → requires `-tags=region_apse1`
- `embed_apse2.go` (ap-southeast-2) → requires `-tags=region_apse2`
- `embed_apne1.go` (ap-northeast-1) → requires `-tags=region_apne1`
- `embed_aps1.go` (ap-south-1) → requires `-tags=region_aps1`
- `embed_cac1.go` (ca-central-1) → requires `-tags=region_cac1`
- `embed_sae1.go` (sa-east-1) → requires `-tags=region_sae1`
- `embed_govw1.go` (us-gov-west-1) → requires `-tags=region_govw1`
- `embed_gove1.go` (us-gov-east-1) → requires `-tags=region_gove1`
- `embed_usw1.go` (us-west-1) → requires `-tags=region_usw1`
- `embed_fallback.go` → Used when NO region tag (dummy pricing for testing)

### ⚠️ CRITICAL v0.0.10 Issue (FIXED in v0.0.11+)

The released v0.0.10 binary was built **WITHOUT region tags**, resulting in:
- All EC2 prices returned $0
- Only test SKUs (t3.micro, t3.small) had prices
- Real instance types (m5.large, c5.xlarge, etc.) were unsupported
- Silent failure - no error message, just $0 costs

**Root cause:** Binary was built with `make build` or `go build` instead of through the automated release workflow.

**Prevention in v0.0.11+:**
- Build verification tests fail if pricing data < 1MB
- Functional integration test queries binary to verify real costs are returned
- CI workflow runs pricing verification before merge
- Release workflow verifies all binaries have pricing embedded
- Clear Makefile warnings when building without region tags

### Building Correctly

**For development/testing (fallback pricing):**

```bash
make build  # ⚠️  Only for testing plugin structure, NOT for releases
```

**For production or real cost testing (REQUIRED for releases):**

```bash
make build-default-region  # Build us-east-1 with real pricing (RECOMMENDED)
# OR
make build-region REGION=us-east-1  # Build any region with real pricing
# OR
make build-all-regions  # Build all 12 regions with real pricing
```

**Verification:**

```bash
# Unit tests - fail if embedded pricing data is too small or has too few products
go test -tags=region_use1 -run '^TestEmbeddedData_' ./internal/pricing/...

# Functional test - actually queries binary for real costs
go test -tags=integration -run TestIntegration_VerifyPricingEmbedded ./internal/plugin/... -v
```

## Estimation Logic

### EC2 Instances
- `resource_type`: "ec2"
- `sku`: Instance type (e.g., "t3.micro", "m5.large")
- Assumptions (hardcoded for v1):
  - `operatingSystem = "Linux"`
  - `tenancy = "Shared"`
  - `hoursPerMonth = 730` (24×7 on-demand)
- `unit_price`: Hourly rate from pricing data
- `cost_per_month`: (unit_price × 730) + root EBS volume cost (when present)
- `billing_detail`: "On-demand Linux, shared tenancy, 730 hrs/month" (+ root volume detail when present)
- **Root EBS Volume Cost**: `estimateEC2` reads
  `ExtractRootVolumeFromStruct` on `attributes` first, then
  `ExtractRootVolumeFromTags` on `pricingTags`. A multi-key
  `rootBlockDevice` struct keeps values that contain spaces. Tag strings
  go through `parseGoMapString`. Individual `root_volume_type` and
  `root_volume_size` tags override the map. Defaults: gp2 type, 8 GB. With
  no root volume inputs, the estimate stays compute-only. Carbon includes
  the root volume when it is present.

### EBS Volumes
- `resource_type`: "ebs"
- `sku`: Volume type (e.g., "gp2", "gp3", "io1", "io2")
- Size: `size`, then `volume_size`, on attributes or tags. The attribute value wins when the key is in both. Default 8 GB when missing.
- `unit_price`: Rate per GB-month from pricing data. Only the regional,
  Single-AZ, first-tier Storage SKU is indexed, and the lower rate wins a
  collision. AWS lists io2 and io2a storage in `GB-month` and every other
  type in `GB-Mo`; `isGBMonthUnit` accepts both (#514).
- `cost_per_month`: unit_price × size_GB
- `billing_detail`: "EBS <sku> storage, <size>GB" (+ ", defaulted to 8GB" if size not specified)

### EKS Clusters
- `resource_type`: "eks" or "aws:eks/cluster:Cluster". Other `aws:eks/*`
  types do not collapse into the cluster. Add-ons, access entries, access
  policy associations, Pod Identity associations, identity provider configs,
  and Fargate profiles are zero-cost. `aws:eks/nodeGroup:NodeGroup` is priced
  as on-demand EC2 times `scalingConfig.desiredSize` (first `instanceTypes`
  entry, default `t3.medium`). `aws:eks/capability:Capability` is unsupported.
  The desired size is read from flat keys, then a `scalingConfig` or
  `scaling_config` block (object or one-element list), then the host's
  map-string tag (`map[desiredSize:3 maxSize:5]`); zero is a valid count.
  A tag `instanceTypes` value is comma-split, because the host joins lists.
  The `eks/cluster` fallback in `detectService` is token-aware, so
  `aws:eks/clusterPolicy:ClusterPolicy` stays unsupported.
- The `cluster-extended` SKU and `support_type` (`supportType`) explicitly
  select pricing. The ordinary `cluster` SKU allows calendar-based pricing.
  Classic and native clusters can omit both SKU and version for standard pricing.
- With a covered Kubernetes `version`, the calendar selects the pricing tier
  when there is no explicit override. `upgradePolicy` (`upgrade_policy`) is
  separate. `STANDARD` selects standard pricing, and `EXTENDED` lets the
  version follow the calendar. Without a matching calendar entry, the legacy
  estimate uses the configured tier or defaults to standard.
- The standard control-plane rate is $0.10 per hour in us-east-1. AWS lists a
  separate $0.50 per hour extended-support premium, which brings the full
  extended rate to $0.60 per hour.
- Assumptions (hardcoded for v1):
  - `hoursPerMonth = 730` (24×7 on-demand)
- `unit_price`: Hourly cluster management fee from pricing data
- `cost_per_month`: unit_price × 730
- `billing_detail`: "EKS cluster (<support_type> support), 730 hrs/month (control plane only, excludes worker nodes)"

### RDS Instances

- `resource_type`: "rds" or "aws:rds/instance:Instance"
- `sku`: Instance class (e.g., "db.t3.medium"), falling back to the
  `instanceClass` or `instance_class` tag
- Engine: `engine`, then `Engine` (attribute or tag), resolved for every
  RPC by `resolveRDSEngine` and the table in
  `internal/plugin/rds_engine.go` to a Price List engine and edition:
  `oracle-ee`/`-cdb` to Oracle Enterprise, `oracle-se2`/`-cdb` to Oracle
  Standard Two, `sqlserver-ee|se|web|ex|dev-ee` to SQL Server Enterprise,
  Standard, Web, Express, Enterprise Developer, `db2-se|ae|ce` to Db2
  Standard, Advanced, Community. `oracle` and `sqlserver` name no edition.
  The legacy estimator defaults to MySQL for an absent or unsupported engine
- The RDS index keeps every eligible variant per `instanceType/databaseEngine`
  (`[]RDSInstanceVariant`). `RDSInstancePrice(RDSInstanceQuery)` filters by
  edition and license model and picks the most preferred match: rank
  (`rdsInstanceVariantRank`), then rate, then SKU. Mocks use
  `pricing.SelectRDSInstanceRate`, so selection matches the real client
- License model: `licenseModel`, then `license_model`
  (`internal/plugin/rds_license.go`). The allow-list maps
  `license-included`, `bring-your-own-license`, `bring-your-own-media`, and
  `marketplace-license` to a Price List filter; `general-public-license` and
  `postgresql-license` filter nothing. Empty and the Pulumi unknown
  placeholder (`pulumiUnknownValue`) are silently undeclared. Any other value
  keeps the default, adds `licenseModel "<v>" not recognized; default
  license model used` to `billing_detail` (instead of the defaulted note),
  and logs a WARN with only the field name
- For Oracle, SQL Server, and Db2 (`rdsEngine.licensed`), `billing_detail`
  names the model: `RDS <class> <engine> <edition> (<model>)`. The model is
  defaulted when no filter applied and `RDSInstanceRate.AlternativeModels`
  (distinct models within the selected edition) is above 1: the note
  `license model defaulted to <model>` and `license_model=<value>` in
  `defaults_applied`. Oracle Enterprise sells BYOL only, so it is never
  defaulted
- `cost_breakdown.license` is `(HourlyRate - BYOLHourly) × 730` for a
  License included row with a cheaper same-edition BYOL row (Oracle
  Standard Two); `compute` is the rest of the instance cost
- A class not sold for the engine, edition, and declared model is a
  `PricingUnavailableError` ($0, `RDS <engine> <edition> (license model
  <value>) instance type "<class>" not found in pricing data`); no other
  model is ever substituted
- Storage tags: the Pulumi input name is checked first and the legacy
  snake_case tag second. An empty value counts as absent
  - Storage type: `storageType`, then `storage_type`. Defaults to gp2.
    Values outside gp2/gp3/io1/io2/standard also fall back to gp2
  - Storage size (GB): `allocatedStorage`, then `storage_size`. Defaults to
    20 when the value is missing, non-numeric, or not positive
  - Multi-AZ: `multiAz`, then `multi_az`. Selects the Multi-AZ rates (see
    the next bullet) and doubles carbon
- Multi-AZ (#561, `internal/plugin/rds_deployment.go`): `MultiAZ` on
  `RDSInstanceVariant` and `RDSInstanceQuery` selects the Price List
  `deploymentOption`, and `RDSStoragePricePerGBMonth` takes it as a parameter.
  Never multiply the Single-AZ rate: `db.t4g.medium` is 0.129 against 0.065,
  and bundled SQL Server Enterprise is about 1.3 to 1.8 times Single-AZ. A
  missing Multi-AZ instance or storage rate is a `PricingUnavailableError`,
  never the Single-AZ rate.
  - Every RPC calls `rdsMultiAZPriced`, which is false for Aurora engines (the
    Price List has only Single-AZ Aurora rows)
  - `Multi-AZ (readable standbys)` rows belong to DB clusters and are not
    indexed. `Multi-AZ (SQL Server Mirror)` storage repeats the `Multi-AZ`
    rates and is not indexed
  - Multi-AZ rows use usage type `Multi-AZUsage:`, or `MirrorUsage:` for SQL
    Server, and report the vCPUs of one node. Unbundled SQL Server rows carry
    `windowslicensemultiplier` 2, so the license formula needs no change
  - Extended support has no Multi-AZ row, and AWS bills it on the standby, so
    `rdsBilledVCPUs` doubles the vCPU count
  - In test mocks, Multi-AZ rates use the key suffix `mockMultiAZSuffix`
- The same names on `attributes` win over tags. `pricingTags` writes the
  winning value onto both the Pulumi name and the legacy name.
- Engine resolution is `resolveRDSEngine` (`rds_engine.go`), shared by
  `estimateRDS`, `rdsPricingSpec`, and recommendations. It returns the Price
  List name (`PostgreSQL`), because the RDS index key is
  `instanceType/databaseEngine` with that spelling. Mocks must use it too
  (`db.t3.medium/MySQL`, not `/mysql`), or a test can pass against a lookup
  that never hits real data
- Recommendations look up by Price List engine and edition but report the
  lower-case family (`mysql`, `sqlserver`) in `current_config`,
  `recommended_config`, and the text; Graviton eligibility uses the family.
  The target is queried with the current row's edition and license model,
  so a target sold only as BYOL is never compared with a License included
  current class. Both sides are full hourly rates, unbundled license
  included. They skip engines the plugin does not price (Aurora,
  `custom-*`), and skip a pair where either side's license rate is missing
  (`LicenseMissing`)
- Unbundled SQL Server classes (`unbundledLicensing: "TRUE"`: m7i, r7i,
  m8i, r8i, m8id, r8id, m8a, r8a, x2m) have an instance-only rate. The
  license comes from the `AmazonRDSOCPULicenseFees` offer
  (`rdslicense_{region}.json`, embed var `rawRDSLicenseJSON`, parser
  `internal/pricing/rds_license.go`), keyed by the row's `operation`:
  `LicenseHourly = vcpu × (SQL Server + Windows × windowslicensemultiplier)`.
  Bring your own media and Developer rows pay only the Windows fee.
  `unit_price` and `GetPricingSpec.rate_per_unit` include it,
  `cost_breakdown.license` holds it, and `billing_detail` adds
  `+ SQL Server and Windows license, <n> vCPU x $<rate>/vCPU-hr`. Under 4
  vCPUs it ends with `(Microsoft 4-vCPU SQL Server license minimum may
  apply)`. With no fee for the operation, no Windows rate in it, or no
  vCPU count (`LicenseMissing`), the instance-only rate is used and the detail ends with `(SQL Server license
  billed separately on this instance class; not included)`. GovCloud
  publishes no Developer edition rows, so those estimates take that note
- AWS repeats most RDS rows with usage type `UnusedBox:` at the same rate
  but without `unbundledLicensing`. `compareRDSInstanceVariants` prefers the
  `InstanceUsage:` row (after the region prefix) right after rank, or the
  license would be dropped for about a third of the unbundled classes
- A response priced with the license offer reports the older of the RDS
  and license `pricing_as_of` dates. `estimateRDS` and `rdsPricingSpec` mark
  it with the transient `license_offer` metadata key, which the freshness
  stamp removes. `TestEmbeddedData_UnbundledLicenseCoverage` fails when a
  License included unbundled row lacks a SQL Server or Windows rate. On a
  duplicate license row the lower rate wins
- `cost_per_month`: (hourly_rate × 730) + (storage_rate × size_GB), plus the
  extended support fee when priced (see below). `hourly_rate` includes the
  unbundled SQL Server license
- `billing_detail`: `RDS <class> <engine> [<edition>] [Multi-AZ] [(<model>)], 730 hrs/month + <size>GB <type> storage`,
  plus a `(... defaulted ...)` note for each defaulted value

### Support lifecycle

- `internal/plugin/data/support-calendar.csv` is the AWS major-version
  snapshot cited in `CONTEXT.md`. Update `supportCalendarChecked` when the
  dates are reviewed. Dates are UTC and ends are exclusive.
- `GetProjectedCost` and versioned `EstimateCost` requests share the
  estimators and report typed `support_lifecycle` windows. RDS, Aurora, and
  ElastiCache use `engineVersion` and `engine_version`; EKS uses `version`.
- The lifecycle uses AWS support dates independently of rate availability.
  Extended support may start before paid billing. An explicit
  `support_type` overrides pricing and leaves the calendar phase intact.
- RDS and provisioned Aurora use per-vCPU-hour rates. ElastiCache Redis OSS
  uses node-hour rates. A priced premium goes in `cost_breakdown.extended_support`.
  EKS adds the extended-support premium to the standard control-plane rate.
- The Aurora path uses Aurora instance rows for versioned cluster resources
  with an instance class. Shared storage, I/O, and Serverless capacity are
  outside that estimate. Unpriced phases omit `monthly_cost`.
- `GetRecommendations` uses the same priced windows for one
  `version_upgrade` recommendation per eligible resource. Savings equal
  the paid extended price minus the standard price. The horizon setting
  `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` defaults to 90 days and is inherited
  by region children when the router launches them.
- `GetActualCost` and `GetPricingSpec` use explicit support settings.
  The golden tests pin legacy pricing fields and the lifecycle tests verify
  calendar-driven pricing and dates.

### Auto Scaling Groups (ASG)

- `resource_type`: "asg", "autoscaling", or "aws:autoscaling/group:Group"
- `sku`: Instance type (e.g., "m5.large") — optional, resolved from tags
- Instance type resolution priority: `sku`, then `instance_type` on the
  pricing tag map, then `instanceType` or `instance_type` inside a launch
  template, launch configuration, or mixed-instances struct on
  `attributes` (`launchTemplate`, `launchConfiguration`,
  `mixedInstancesPolicy`, and the snake_case twins).
- Capacity: `desired_capacity` or `desiredCapacity`, then `min_size` or
  `minSize`, default 1.
- When the instance type is empty, GetProjectedCost returns $0 and
  billing detail `cannot determine instance type for ASG: no sku, no
  instance_type tag, and no launch template or launch configuration
  resolved by the host (ref.launchTemplate.sku)`. A known desired capacity and a mixed-instance
  policy are appended to that detail. A successful estimate that includes
  a mixed policy appends
  `(mixed instance policies not yet supported, using primary instance type)`.
- OS: Read from `tags["operating_system"]` or `tags["platform"]`, default
  "Linux"
- Assumptions (hardcoded for v1):
  - `tenancy = "Shared"`
  - `hoursPerMonth = 730` (24×7 on-demand)
- `unit_price`: Per-instance EC2 hourly rate from pricing data
- `cost_per_month`: unit_price × desired_capacity × 730
- `billing_detail`: "ASG: N× <type> On-demand <OS>, 730 hrs/month"
- No separate ASG charge — cost is entirely from managed EC2 instances
- Root EBS volumes are excluded to avoid double-counting
- Carbon estimation: EC2 carbon × desired_capacity (gCO2e)
- SKU not required in request (resolved from tags); bypasses SDK SKU validation

### Elastic Load Balancing (ALB/NLB)

- `resource_type`: "elb", "alb", or "nlb"
- `sku`: Load balancer type: "alb" (Application) or "nlb" (Network). `loadBalancerType` fills an empty SKU: `application` becomes `alb`, `network` becomes `nlb`, `gateway` (also `gwlb`) becomes `gwlb`. An unknown type defaults to ALB.
- A gateway load balancer returns $0 before that ALB default, with billing detail `Gateway Load Balancer (GWLB) pricing is not supported`. `GetPricingSpec` uses that same text and a zero rate.
- Capacity Units: `lcu_per_hour` or `lcuPerHour` (ALB), `nlcu_per_hour` or `nlcuPerHour` (NLB), then `capacity_units` or `capacityUnits`.
- Pricing: Fixed hourly rate + capacity unit charges
  - ALB: Fixed hourly (e.g., $0.0225) + LCU rate (e.g., $0.008/LCU-hr)
  - NLB: Fixed hourly (e.g., $0.0225) + NLCU rate (e.g., $0.006/NLCU-hr)
- Assumptions (hardcoded for v1):
  - `hoursPerMonth = 730` (24×7 on-demand)
- `unit_price`: Fixed hourly rate from pricing data
- `cost_per_month`: (fixed_rate × 730) + (capacity_units × cu_rate × 730)
- `billing_detail`: "<ALB|NLB>, 730 hrs/month, <capacity_units> <LCU|NLCU> avg/hr"

### S3 Buckets

- `resource_type`: "s3"
- SKU is optional. When SKU is empty, `storage_class` or `storageClass`
  is the storage class. `STANDARD` is recorded in `defaults_applied` only
  when neither is set and the price lookup succeeds.
- An empty region uses the plugin region.

### Lambda Functions

- `resource_type`: "lambda"
- SKU is optional. `memorySize` or `memory_mb` becomes the memory-MB SKU.
  The defaults are 128 MB and architecture `x86_64`, recorded only when
  the price lookup succeeds.
- `architectures` or `architecture` aliases to `arch`. A comma-joined list
  keeps the first element. `arm64` selects the Graviton GB-second rate.
- `requestsPerMonth` and `avgDurationMs` alias the snake_case usage tags.

### Static recommendations beyond EC2/EBS/RDS

`GetRecommendations` also covers ElastiCache, Lambda, and NAT Gateway
(`internal/plugin/recommendations_extra.go`). Savings use embedded rates and
descriptor tags only.

- ElastiCache: `cache.t2/m4/r4` to `t3/m5/r5` (generation upgrade),
  `t3/m5/r5` to `t4g/m6g/r6g` (Graviton), and Redis to Valkey. Savings are
  rate difference x node count x 730. A target costing more is skipped.
- Lambda: x86_64 to arm64 only when `requests_per_month` > 0. The arm64 rate
  must be strictly below x86, because `LambdaPricePerGBSecond` falls back to
  the x86 rate when ARM pricing is missing.
- NAT Gateway: S3/DynamoDB gateway endpoint advice (`REFACTOR`) only when the
  caller sets the `s3_dynamodb_data_gb` tag (capped at `data_processed_gb`).
  Traffic share is never guessed.

### EKS Fargate Pods

- `resource_type`: "aws:eks/fargate:Pod" (service `eksfargate`; the type is
  detected before the generic `eks` cluster path, and
  `aws:eks/fargateProfile:FargateProfile` is not matched)
- `sku`: "fargate" (optional)
- **Inputs:** `cpu` (vCPU cores, decimal) and `memory_gib` (GiB, decimal), from
  attributes then tags. Missing, non-numeric, non-finite, or non-positive values
  return InvalidArgument rather than a $0 estimate.
- `cost_per_month`: (vcpu_rate × cpu + gib_rate × memory_gib) × 730;
  `unit_price` is the pod's hourly rate. On-demand Linux x86_64 only.
- **Excluded:** Fargate Spot, Windows, Fargate size rounding, ephemeral storage
- **Pricing source:** the `AmazonECS` offer (`ecs_{region}.json`, embed var
  `rawECSJSON`). `Client.FargateOnDemandRates(arch)` in
  `internal/pricing/fargate.go` returns `FargateRates{VCPUPerHour, GiBPerHour}`
  for `x86_64` (also empty) or `arm64`, and is reused by the ECS Fargate
  estimator. `FargateWindowsOnDemandRates()` returns the Windows vCPU, GiB, and
  per-vCPU OS license rates, and `FargateEphemeralStoragePerGiBHour()` the
  ephemeral storage rate (unit `GB-Hours`, so it is matched explicitly). Usage
  types are matched exactly after stripping the region prefix
  (`Fargate-vCPU-Hours:perCPU`, `Fargate-GB-Hours`, the `Fargate-ARM-*` pair,
  `Fargate-Windows-vCPU-Hours:perCPU`, `Fargate-Windows-GB-Hours`,
  `Fargate-Windows-OS-Hours:perCPU`, `Fargate-EphemeralStorage-GB-Hours`).
- The gov-region embed files (`embed_govw1.go`, `embed_gove1.go`) are not
  generated from the template; add new `raw*JSON` vars to them by hand.

### ECS Fargate Services

- `resource_type`: "aws:ecs/service:Service", "ecs", "fargate", or
  "ecs_service" (service `fargate`). `aws:ecs/taskDefinition:TaskDefinition`
  and `aws:ecs/cluster:Cluster` are zero-cost (`ecstaskdefinition`,
  `ecscluster`), so a task is never counted twice. Terraform:
  `aws_ecs_service`, `aws_ecs_task_definition`, `aws_ecs_cluster`.
- `sku`: not used (optional). Inputs are read from attributes, then tags, in
  snake_case or camelCase; `internal/plugin/fargate_attrs.go` has the parser.
  The billing detail names each defaulted field among CPU, memory, task count,
  and architecture.
  - `cpu`: CPU units ("256") or vCPU ("0.25 vCPU"); a bare value above 16 is
    CPU units. Default 0.25, recorded in `defaults_applied`.
  - `memory`: MiB ("512") or GiB ("2GB"). Default 0.5 GiB, recorded.
  - `desired_count`: default 1, recorded. 0 gives $0.
  - `launch_type`: `EC2` or `EXTERNAL` returns $0 (cost belongs to the EC2 or
    ASG resources). Empty means Fargate.
  - `cpu_architecture` and `operating_system_family`, flat or inside
    `runtime_platform`/`runtimePlatform` (a struct, dotted tags, or a Go
    map-string, which is how finfocus core flattens a Terraform block).
    `ARM64` selects the Graviton rates; `WINDOWS_*` selects the Windows rates
    plus the OS fee. Windows on ARM64 is InvalidArgument.
  - `ephemeral_storage_gib`, or `ephemeral_storage.size_in_gib`: default 20.
    Values under 20 clamp to 20; above 200 is InvalidArgument.
  - `capacity_provider_strategy` containing `FARGATE_SPOT`: the on-demand rate
    is shown with a `(Fargate Spot not priced; on-demand rate shown)` note.
- Real state keeps `cpu`, `memory`, the runtime platform, and ephemeral storage
  on the task definition. finfocus core sends its properties as
  `attributes.ref.taskDefinition` (rshade/finfocus#2738), and
  `linkedTaskDefinition` reads them after the service's own inputs. They are
  ignored when `ref.taskDefinition.type` names another type. An older host sends
  none, so the defaults apply. `cpu_architecture` is recorded as a default only
  when CPU and memory were both defaulted, no task definition arrived, and no
  platform was given; otherwise x86_64 is the real AWS default.
- `cost_per_month`: per-task hourly × desired_count × 730, where per-task
  hourly = vcpu × vcpu_rate + memory_gib × gib_rate +
  max(0, ephemeral_gib − 20) × ephemeral_rate + (windows ? vcpu × os_rate : 0).
  `unit_price` is the per-task hourly rate.
- Growth hint `GROWTH_TYPE_NONE` (`aws:ecs:service`). No carbon estimate: the
  CCF data in this repo has no Fargate coefficients, and `billing_detail` says
  so. Fargate is not in `getSupportedMetrics`.

### Amazon EFS

- `resource_type`: "efs" or "aws:efs/fileSystem:FileSystem". Other `aws:efs/*`
  types (policies, backup policy, replication) are unsupported and do not
  collapse into `efs`. `aws:efs/mountTarget` and `aws:efs/accessPoint` are
  zero-cost (`efsmounttarget`, `efsaccesspoint` in `ZeroCostServices`). The
  ARN service `elasticfilesystem` routes the same way.
- `sku`: Optional storage class that `storage_gb` belongs to: `standard`
  (default), `ia`, `archive`, `one_zone`, or `one_zone_ia`.
- Inputs (attributes then tags, snake_case with camelCase aliases):
  `storage_gb`, `ia_storage_gb`, `archive_storage_gb`, `storage_class`,
  `availability_zone_name` (non-empty means One Zone), `throughput_mode`
  (`bursting` default, `provisioned`, `elastic`),
  `provisioned_throughput_in_mibps`, `elastic_read_gb`, `elastic_write_gb`,
  and optional `ia_read_gb`, `ia_write_gb`, `archive_read_gb`,
  `archive_write_gb`. With no `storage_gb`, a Standard file system reads
  `size_in_bytes` (`value_in_standard`, `value_in_ia`, or the total as
  Standard minus IA) and otherwise defaults to 1 GB. The IA and Archive split
  is never inferred from lifecycle policies.
- Provisioned throughput bills only MiB/s above the Bursting baseline
  (50 KiB/s per GiB of Standard storage). Elastic mode uses the IA-ET storage
  rate (`Infrequent Access-ET` in the Price List) and bills read and write GB.
  One Zone has no Archive class, so Archive GB is ignored with a note.
- `cost_per_month`: storage + throughput + access. `unit_price` is the
  Standard (or One Zone) GB-month rate. Growth type is LINEAR.
- Carbon: CCF classifies all EFS storage as HDD with replication 3 (regional)
  or 2 (One Zone). EFS Standard is HDD, unlike the S3 STANDARD row.
- Excluded: backups (AWS Backup), replication, data transfer, and the
  `*-SmallFiles` overhead SKUs.

### Elastic IPs

- `resource_type`: "eip" or "aws:ec2/eip:Eip" (service `eip`). Detected before
  the generic `ec2` split in `normalizeResourceType`, and the match ends at
  the type separator so `aws:ec2/eipAssociation:EipAssociation` (free,
  `eipassociation` in `ZeroCostServices`) is not an Elastic IP. The ARN
  resource type `elastic-ip` routes the same way.
- `sku`: not used (optional).
- Rate: AWS bills every public IPv4 address by the hour, associated or idle,
  from the AmazonVPC offer (`PublicIPv4:InUseAddress` and
  `PublicIPv4:IdleAddress`, region prefix stripped; `ContiguousBlock` is IPAM
  and is ignored). `Client.PublicIPv4Price()` serves both rates only when both
  are present. These products have no `productFamily`, so they are matched by
  usage type in `internal/pricing/public_ipv4.go`.
- The in-use rate applies when `instance`, `network_interface`, or
  `association_id` is non-empty on attributes or tags (`networkInterface` and
  `associationId` are accepted); otherwise the idle rate applies. The two
  rates are equal today, and tests set them apart.
- `cost_per_month`: hourly rate x 730 (about $3.65 in us-east-1 and us-west-2).
  `unit_price` is the hourly rate.
- Excluded: the EC2 free tier of 750 public IPv4 hours per month, data
  transfer, and public IPv4 addresses AWS assigns to other resources. No
  carbon estimate. Growth type `NONE`.
- Known overestimate: AWS does not charge for BYOIP addresses, but nothing in
  the descriptor is known to tell one from an Amazon-pool address, so a BYOIP
  Elastic IP is priced at the standard rate (#477).

### Region Mismatch Handling
- Supports() checks if ResourceDescriptor.region matches plugin's embedded region
- If mismatch: returns `supported=false` with `reason="Region not supported by this binary"`
- GetProjectedCost() for mismatched region: returns gRPC error with ERROR_CODE_UNSUPPORTED_REGION and details map

### Router provider check

The multi-region router (`internal/router`) checks the provider and the
resource-type prefix before it resolves a region or launches a child. A name
is accepted only when it matches `/aws/` (`aws`, `aws-public`, `aws-native`).
`Supports` returns `supported=false` with reason
`Provider "<name>" not supported (only "aws" is supported)`. That includes a
Kubernetes deployment with an empty provider field, so the host does not see
`region is required for Supports`. Cost methods return `InvalidArgument` with
that same reason. `EstimateCost` for a non-AWS Pulumi type returns USD 0,
matching the region binary. `GetRecommendations` skips those resources and
returns an empty result when every resource names another cloud. A
mixed-provider stack, including a resource whose region is `NYC1` or a
resource with no region, no longer logs one `InvalidArgument` or
`Unavailable` per resource.

An AWS descriptor with no region is declined by `Supports` with
`supported=false` and reason `region required`, because the router cannot
place it and FinFocus does not read `aws:region` from provider config. The
cost RPCs and `HandleDryRun` still return `InvalidArgument` for a missing
region.

Children answer over Connect, so a handler status reaches the router as a
`*connect.Error`, which the gRPC server would report as `Unknown`.
`childStatusError` converts it to the same gRPC status code, message, and
`ErrorDetail`. Every router method that calls a child passes the error
through it.

### Region binary downloads

`Downloader` (`internal/router/downloader.go`) writes the archive and the
extracted binary to dot-prefixed `.tmp` files in the target directory and
renames the binary into place (`installAtomic`). Routers that share one HOME
never write to the same file, and `Discover` never matches a partial file.
The archive format (zip or tar.gz) comes from the release archive name, not
the temp path. The rename is tried up to 5 times with a doubling delay
(150 ms of backoff in total), because Windows antivirus can hold the binary
open for a moment. If it still fails while a non-empty regular binary is already
installed (a running binary on Windows), that binary is kept and a warning
is logged (#536). Tests replace the rename through `Downloader.rename`.

## Cost Estimation Scope

Each service estimate covers specific cost components. Understanding what is included
and excluded helps users accurately estimate total infrastructure costs.

| Service | Included | Excluded | Carbon |
|---------|----------|----------|--------|
| EC2 | On-demand instance hours + root EBS volume (when tags present) | Spot, Reserved, data transfer, additional EBS volumes | ✅ gCO2e (CPU/GPU + root EBS) |
| EBS | Storage GB-month | IOPS, throughput, snapshots | ✅ gCO2e (SSD/HDD) |
| EKS | Control plane hours | Worker nodes, add-ons, data transfer | ✅ (guidance only) |
| ElastiCache | On-demand node hours (Redis/Memcached/Valkey), Redis extended support fee when `support_type=extended` | Reserved nodes, data transfer, snapshots | ✅ gCO2e |
| ELB (ALB/NLB) | Fixed hourly + capacity unit charges | Data transfer, SSL/TLS termination, Gateway Load Balancer | N/A |
| NAT Gateway | Hourly rate + data processing (per GB) | Data transfer OUT to internet, VPC peering transfer | N/A |
| CloudWatch | Logs ingestion (tiered), storage, custom metrics (tiered) | Dashboards, alarms, contributor insights, cross-account | N/A |
| RDS | Instance hours by engine, edition, deployment (Single-AZ or Multi-AZ), and declared license model + storage (gp2/gp3/io1/io2/standard), the SQL Server license on unbundled classes, extended support fee when `support_type=extended` | Multi-AZ DB clusters (readable standbys), read replicas, backups, IOPS, Aurora extended support, Microsoft 4-vCPU license minimum | ✅ gCO2e |
| S3 | Storage per GB-month by storage class | Requests, data transfer, lifecycle | ✅ gCO2e |
| Lambda | Requests + compute (GB-seconds), x86_64/arm64 | Provisioned concurrency, Lambda@Edge | ✅ gCO2e |
| DynamoDB | On-Demand/Provisioned throughput, storage | Global tables, streams, DAX, backups | ✅ gCO2e |
| ASG | EC2 hourly rate × desired_capacity × 730 | Root EBS, spot/reserved, mixed instance policies | ✅ gCO2e |
| EFS | Storage per class, provisioned throughput above baseline, elastic read/write GB, optional IA/Archive access | Backups, replication, data transfer, small-file overhead | ✅ gCO2e (HDD storage) |
| Elastic IP | Public IPv4 address hours (in-use or idle rate) | Free tier, data transfer, BYOIP | N/A |

**Note:** EKS estimates control plane only ($0.10/hr standard, $0.60/hr extended in us-east-1). Estimate worker nodes separately as EC2.

Gateway Load Balancers return $0 with billing detail `Gateway Load Balancer (GWLB) pricing is not supported`. CloudWatch metric alarms return $0 with billing detail `CloudWatch alarm pricing is not supported`.

### NAT Gateway

- `resource_type`: "natgw", "nat_gateway", "nat-gateway", or "aws:ec2/natGateway:NatGateway"
- **Inputs:** `data_processed_gb` or `dataProcessedGb` (defaults to 0). A present empty value stays empty so the caller can reject it.
- `cost_per_month`: (hourly_rate × 730) + (data_gb × data_rate)
- **Pricing source:** AWS publishes NAT Gateway products in the **AmazonEC2**
  offer (they previously lived in AmazonVPC). The EC2 parser reads them; the
  VPC parser remains a fallback for older data, and the EC2 price wins when
  both exist (`selectNATGatewayPrice`). Usage types are matched exactly after
  stripping the optional region prefix (`NatGateway-Hours`,
  `CAN1-NatGateway-Hours`), so regional (`RegionalNatGateway-*`) and
  provisioned-bandwidth (`NatGateway-Prvd-*`) gateways are not priced

### CloudWatch

- `resource_type`: "cloudwatch", "aws:cloudwatch/logGroup:LogGroup"
- `sku`: "logs", "metrics", or "combined". The estimator default is `logs` when SKU is empty.
- **Inputs:** `log_ingestion_gb` or `logIngestionGb`, `log_storage_gb` or `logStorageGb`, `custom_metrics` or `customMetrics`
- **Tiered pricing:** Both logs ingestion and metrics use volume-based tiers
- **Metric alarms:** `aws:cloudwatch/metricAlarm:MetricAlarm`, and any original type containing `metricalarm`, `metric_alarm`, or `metric-alarm`, returns $0 with billing detail `CloudWatch alarm pricing is not supported`. `GetPricingSpec` uses that same text and a zero rate. Detection uses the original resource type, because `normalizeResourceType` collapses alarms and log groups to `cloudwatch`.
- **Excluded:** Dashboards, Contributor Insights, Logs Insights queries

### ElastiCache Clusters

- `resource_type`: "elasticache", "aws:elasticache/cluster:Cluster"
- `sku`: Node type (e.g., "cache.t3.micro", "cache.m5.large"). Optional. `nodeType` or `node_type` fills an empty SKU. An empty SKU with no node type returns InvalidArgument `ElastiCache node type not specified: use 'sku' field or 'instanceType' tag`.
- **Inputs:** `engine` (redis/memcached/valkey, defaults to redis). Node count is `num_nodes`, `numCacheNodes`, or `num_cache_nodes` (default 1). An attribute wins over a disagreeing tag.
- `cost_per_month`: hourly_rate × num_nodes × 730, plus the Redis extended
  support fee when `support_type=extended` (see "Extended support" above)
- **Excluded:** Reserved nodes, data transfer, snapshots

### DynamoDB Tables

- `sku`: "on-demand" or "provisioned". Optional. `billingMode` `PAY_PER_REQUEST` (and the on-demand spellings) becomes `on-demand`. `PROVISIONED` becomes `provisioned`. The estimator default stays on-demand when both are absent.
- **On-Demand inputs:** `read_requests_per_month` or `readRequestsPerMonth`, `write_requests_per_month` or `writeRequestsPerMonth`, `storage_gb` or `storageGb`
- **Provisioned inputs:** `read_capacity_units`, `readCapacity`, or `readCapacityUnits`, and the same pattern for write capacity, plus `storage_gb` or `storageGb`
- **Unit Price:** Provisioned = RCU hourly rate; On-Demand = Storage GB-month rate (informational only, use `cost_per_month` for accuracy)
- **Excluded:** Global tables, Streams, DAX, backups, PITR

### Carbon Estimation (Comprehensive)

Carbon footprint estimation uses the Cloud Carbon Footprint (CCF) methodology.

**Supported Services:**

| Service | Carbon Method |
|---------|---------------|
| EC2 | CPU/GPU power × utilization × grid factor |
| EBS | Storage energy × SSD/HDD coefficient × replication |
| S3 | Storage energy × storage class coefficient × replication |
| Lambda | vCPU equivalent × duration × grid factor |
| RDS | Compute + storage carbon (Multi-AZ 2× multiplier) |
| DynamoDB | Storage-based (SSD × 3× replication) |
| EKS | Control plane guidance (worker nodes as EC2) |
| ElastiCache | EC2-equivalent mapping for cache node types |
| EFS | Storage energy × HDD coefficient × replication (3 regional, 2 One Zone), summed over classes |

**EC2 Formula:**
```text
avgWatts = minWatts + (utilization × (maxWatts - minWatts))
energyKWh = (avgWatts × vCPUs × hours) / 1000
energyWithPUE = energyKWh × 1.135  (AWS PUE)
carbonGrams = energyWithPUE × gridIntensity × 1,000,000
```

**Data Sources:**
- Instance power specs: [cloud-carbon-coefficients](https://github.com/cloud-carbon-footprint/cloud-carbon-coefficients) (Apache 2.0)
- Grid emission factors: 12 AWS regions (metric tons CO2eq/kWh)
- GPU-specific power specs for P/G series instances
- Storage specs embedded from CCF cloud-carbon-coefficients

**Supported Metrics:**
- `METRIC_KIND_CARBON_FOOTPRINT` in `ImpactMetrics`
- Unit: gCO2e (grams CO2 equivalent)
- Includes embodied carbon (server manufacturing amortization per CCF)

**Utilization Priority:**
1. Per-resource: `ResourceDescriptor.UtilizationPercentage`
2. Request-level: `GetProjectedCostRequest.UtilizationPercentage`
3. Default: 50%

**Files:**
- `internal/carbon/` - Carbon estimation module
- `internal/carbon/data/ccf_instance_specs.csv` - Embedded instance specs (via `make generate-carbon-data`)
- `internal/carbon/data/*.csv` are gitignored and generated. A stale local
  `storage_specs.csv` without `efs` rows fails `TestGetEFSStorageSpec`,
  `TestEFSEstimator_EstimateCarbonGrams`, and `TestEstimateEFS_Carbon`.
  Rerun `make generate-carbon-data` after pulling a new storage class

## Code Style Guidelines

### Comprehensive Docstrings (CodeRabbit Requirement)

**IMPORTANT**: Always write comprehensive Go doc comments for all exported functions and test
functions. CodeRabbit will flag functions with minimal or missing documentation.

**Good docstring pattern for test functions:**
```go
// TestIntegration_TraceIDPropagation verifies end-to-end trace_id propagation through the gRPC server.
//
// This test validates that when a client sends a request with a trace_id in gRPC metadata
// (using pluginsdk.TraceIDMetadataKey), the server extracts and includes that trace_id
// in all structured log entries. This is critical for distributed tracing and request
// correlation in production environments.
//
// Test workflow:
//  1. Builds the ap-southeast-1 binary with region_apse1 tag
//  2. Starts the binary, capturing stderr (where JSON logs are written)
//  3. Connects via gRPC and sends a request with trace_id in outgoing metadata
//  4. Parses the captured stderr and verifies trace_id appears in log JSON
//
// Prerequisites:
//   - Go toolchain available for building
//   - Port available for gRPC server (uses ephemeral port)
//
// Run with: go test -tags=integration ./internal/plugin/... -run TestIntegration_TraceIDPropagation
func TestIntegration_TraceIDPropagation(t *testing.T) {
```

**Docstring checklist:**
- First line: One-sentence summary starting with function name (Go convention)
- Purpose: What the function does and why it matters
- For tests: Test workflow with numbered steps
- Prerequisites or requirements
- Run command for integration tests
- Use `//` comments with proper spacing per Go conventions

### gRPC Metadata for Trace ID Propagation

When testing trace_id propagation through gRPC:

**Client side (sending):**
```go
md := metadata.New(map[string]string{
    pluginsdk.TraceIDMetadataKey: "my-trace-id",
})
ctx := metadata.NewOutgoingContext(context.Background(), md)
// Use ctx for gRPC call
```

**Server side (receiving):**
```go
if md, ok := metadata.FromIncomingContext(ctx); ok {
    if values := md.Get(pluginsdk.TraceIDMetadataKey); len(values) > 0 {
        traceID = values[0]
    }
}
```

### Integration Test Pattern for Log Verification

To verify log output in integration tests, capture stderr from the binary:
```go
var stderrBuf bytes.Buffer
cmd.Stderr = &stderrBuf
// ... run binary and make gRPC calls ...
logOutput := stderrBuf.String()
// Parse JSON log lines and verify fields
```

### Resource Type Normalization Consistency

**IMPORTANT**: When refactoring functions that process resource types (like `detectService()`), ensure
ALL code paths use the same normalization pattern. The plugin has multiple entry points that process
resource types:

- `GetProjectedCost()` - main cost estimation
- `GetActualCost()` - fallback actual cost calculation
- `GetPricingSpec()` - pricing specification lookup
- `Supports()` - resource support checking
- `GetRecommendations()` - optimization recommendations
- `ValidateARN()` / `ValidateTags()` - input validation

**Two-Step Normalization Pattern (v0.0.17+):**

```go
// CORRECT: Always normalize before detecting service
normalizedType := normalizeResourceType(resource.ResourceType)
serviceType := detectService(normalizedType)

// WRONG: Direct detection without normalization
serviceType := detectService(resource.ResourceType)  // May fail for Pulumi formats!
```

**Testing Pattern to Prevent Regression:**
Consider adding tests that verify all service detection paths handle Pulumi-format resource types
identically. For example, test that `GetActualCost()` and `GetProjectedCost()` return identical
costs for the same Pulumi-format resource types like `aws:eks/cluster:Cluster`.

This pattern was added after a code review found that `actual.go` was missing the `normalizeResourceType()`
call while all other code paths had been updated.

### Dual-Path Test Coverage (PR #281 Learning)

When a helper function is used by multiple callers, test ALL callers - not just one path.

**Example:** `normalizePlatform()` is called by both:
- `ExtractEC2AttributesFromTags()` - tag-based extraction
- `ExtractEC2AttributesFromStruct()` - protobuf struct extraction

If you add new values (like RHEL, SUSE), add test cases to BOTH:
- `TestExtractEC2AttributesFromTags_PlatformNormalization`
- `TestExtractEC2AttributesFromStruct_PlatformNormalization`

**Pattern:** Search for all callers of a modified function and ensure test coverage for each path.

### Enum Value Documentation Sync

When adding new enum/constant values, update ALL documentation that enumerates them:

1. **Struct field comments:** `OS string // "Linux", "Windows", "RHEL", or "SUSE"`
2. **Function docstrings:** Platform normalization sections in ExtractEC2AttributesFromTags/Struct
3. **Package-level docs:** Any overview documentation listing valid values

**Checklist when adding enum values:**
```bash
# Find all places that enumerate the values
grep -rn '"Linux".*"Windows"' internal/plugin/
grep -rn 'Platform normalization' internal/plugin/
```

### Integration Test Timeouts

Use reasonable timeouts for integration tests:

| Test Type | Recommended Timeout | Rationale |
|-----------|---------------------|-----------|
| Binary startup + single RPC | 30 seconds | Plugin starts < 1s, RPC < 100ms |
| Multi-RPC test suite | 2-3 minutes | Allows for build time + multiple calls |
| **Avoid** | 10 minutes | Masks performance regressions |

Per CLAUDE.md performance goals: "startup < 1s, PORT < 1s, GetProjectedCost < 100ms"

## Development Notes

### Adding New AWS Services

> ⚠️ **EMBED FILE SYNC IS CRITICAL** ⚠️
>
> When adding a new service, you MUST update BOTH embed files in sync:
> 1. `tools/generate-embeds/embed_template.go.tmpl` - Template for region builds
> 2. `internal/pricing/embed_fallback.go` - Fallback for local development
>
> **Why this breaks:** Local tests use fallback (no region tag), but CI builds
> with region tags use the generated template. If the template is missing the
> new `rawXXXJSON` variable, CI fails with "undefined: rawXXXJSON".
>
> **Validation:** Run `make verify-embeds` or `make lint` to catch mismatches.

1. Update `internal/plugin/supports.go` to include the new resource_type
2. Add estimation logic in `internal/plugin/projected.go` with a helper function
3. Extend `tools/generate-pricing` to fetch pricing for the new service (add to `serviceConfig` map)
4. Update `internal/pricing/client.go` with thread-safe lookup methods for the new service
5. **CRITICAL: Update BOTH embed files for the new service:**
   - `tools/generate-embeds/embed_template.go.tmpl`: Add `//go:embed data/{service}_{{.Name}}.json` and `var raw{Service}JSON []byte`
   - `internal/pricing/embed_fallback.go`: Add `var raw{Service}JSON = []byte(...)` with minimal test data
   - Run `make verify-embeds` to confirm they match
6. Add tests for the new resource type
7. **Research carbon estimation data** for the new service:
   - Check [Cloud Carbon Footprint](https://www.cloudcarbonfootprint.org/docs/methodology) for applicable coefficients
   - If data exists, add carbon estimation to `internal/carbon/` and return `ImpactMetrics`
   - If no data, document in the service's billing_detail that carbon is not available
   - Update `getSupportedMetrics()` in `supports.go` to advertise carbon capability
   - Related issues: #135 (EBS), #136 (EKS), #137 (stub services)

### Go Version Bumps and Nested Tool Modules

`tools/generate-embeds`, `tools/generate-goreleaser`, and `tools/parse-regions`
are separate modules. The first two `replace` the root module with `../..`, so
their `go` directive must be at least the root `go.mod`'s. When raising the root
Go version, bump all three (`go mod edit -go=X && go mod tidy` in each); CI reads
the version from `go.mod` with `GOTOOLCHAIN=local` and fails `make
generate-embeds` with "updates to go.mod needed" otherwise.

`setup-go` installs the exact `go` directive, so the directive decides which
standard library the releases contain. Renovate treats it as a minimum by
default and never bumps it; the `go toolchain` rule in `renovate.json` sets
`rangeStrategy: bump` and groups all four `go.mod` files with `mise.toml` and
the Dockerfile. Keep them in step: CI runs govulncheck with mise's Go, so a
newer mise version hides vulnerabilities that the release binaries have
(v0.3.5 shipped on 1.27.1 while the scan ran on 1.27.5). The scan is blocking.
To check a built binary, use `govulncheck -mode=binary <file>`.

### Working with Build Tags
- Region-specific files use build tags like `//go:build region_use1`
- The fallback file uses negation: `//go:build !region_use1 && !region_usw2 && !region_euw1`
- Always ensure exactly one embed file is selected at build time

### Pricing Data Generation
- The `tools/generate-pricing` tool fetches real pricing data from AWS Price List API
- No AWS credentials required - uses public pricing endpoint
- Data includes all instance types and volume types available in each region

### Logging
- **Never** log to stdout except for the PORT announcement, always use zerolog
- Stdout is used **only** for `PORT=<port>` announcement
- Use stderr with prefix `[finfocus-plugin-aws-public]` for debug/diagnostic messages
- Keep logging minimal by default
- Do not log `ResourceDescriptor.attributes`. Tag logs go through `sanitizeTagsForLogging`.

### Thread Safety
- Pricing lookups must be thread-safe (concurrent RPC calls)
- Use sync.RWMutex or sync.Once for initialization
- Avoid global mutable state

## Critical Protocol Notes

**DO NOT:**
- Read from stdin or write JSON to stdout (except PORT announcement)
- Implement custom error codes outside the proto ErrorCode enum
- Process multiple resources in a single RPC call (one resource = one call)
- Assume batch processing semantics

**DO:**
- Use pluginsdk.Serve() for lifecycle management
- Announce PORT=<port> to stdout once on startup
- Serve gRPC on 127.0.0.1 loopback only
- Return proto-defined error codes via gRPC status
- Handle context cancellation for graceful shutdown
- Make pricing lookups thread-safe for concurrent RPCs


- **Go 1.27+** with gRPC via finfocus-spec/sdk/go/pluginsdk
- **finfocus-spec** protos for CostSourceService API
- **zerolog** for structured JSON logging (stderr only)
- **Embedded JSON** pricing data via `//go:embed` (no external storage)

## Active Technologies
- Go 1.27+ + `finfocus-spec` v0.7.10 (`pluginsdk`, `pbcconnect`), `connectrpc.com/connect` v1.19.1, `zerolog` (036-multi-region-router, 001-correctness-fixes)
- N/A (in-memory child process registry only) (036-multi-region-router, 001-correctness-fixes)
- Go 1.27+ + finfocus-spec v0.7.10 (pluginsdk, pbc, pbcconnect), (001-asg-estimator)
- N/A (in-memory pricing data via `//go:embed`) (001-asg-estimator)
- Go 1.27+ + finfocus-spec v0.7.13 (`pluginsdk`, `pbc`), zerolog (001-extended-support-pricing)
- N/A (in-memory indexes built from `//go:embed` price lists) (001-extended-support-pricing)
- Go 1.27+ + finfocus-spec v0.8.3 (`pluginsdk`, `sdk/go/testing`), zerolog (038-support-policy-source)
- N/A (embedded support calendar CSV) (038-support-policy-source)

- Go 1.25+ + gRPC (finfocus-spec/sdk/go/pluginsdk), zerolog (001-cache-service-type)
- N/A (pure in-memory optimization, no persistence) (001-cache-service-type)

## Recent Changes

- 001-cache-service-type: Added Go 1.25+ + gRPC (finfocus-spec/sdk/go/pluginsdk), zerolog
