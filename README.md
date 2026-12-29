# FinFocus AWS Public Plugin

![FinFocus](assets/finfocus-logo-horizontal-light.svg#gh-light-mode-only)
![FinFocus](assets/finfocus-logo-horizontal-dark.svg#gh-dark-mode-only)

A gRPC-based cost estimation plugin for
[FinFocus](https://finfocus.dev/) that estimates AWS
infrastructure costs using publicly available AWS on-demand pricing data.

This plugin integrates [Amazon Web Services (AWS)](https://aws.amazon.com/)
pricing and is a plugin for [FinFocus](https://finfocus.dev/), the
Pulumi cost CLI. See the
[FinFocus docs page for this plugin](https://finfocus.dev/docs/plugins/aws-public/).

## Quick Start

### Installation

```bash
# Clone the repository
git clone https://github.com/rshade/finfocus-plugin-aws-public.git
cd finfocus-plugin-aws-public

# Build for your region (example: us-east-1)
make build-region REGION=us-east-1

# Start the plugin
./finfocus-plugin-aws-public-us-east-1
```

### Basic Usage

```bash
# The plugin starts and announces its port
PORT=50051

# Use grpcurl to test (example EC2 instance)
grpcurl -plaintext localhost:$PORT \
  finfocus.v1.CostSourceService/GetProjectedCost \
  -d '{
    "resource": {
      "provider": "aws",
      "resource_type": "ec2",
      "sku": "t3.micro",
      "region": "us-east-1"
    }
  }'
```

## Overview

This plugin provides monthly cost estimates for AWS resources without requiring
access to AWS Cost Explorer, CUR data, or third-party services. It embeds AWS
public pricing data at build time and serves cost estimates via gRPC.

### Supported Resources

**Fully Supported (with accurate pricing):**

- **EC2 Instances**: On-demand Linux instances with shared tenancy
- **EBS Volumes**: All volume types (gp2, gp3, io1, io2, etc.)
- **Lambda Functions**: Request-based and compute-duration pricing
- **S3 Storage**: Storage cost estimation by storage class and size
- **DynamoDB**: On-demand and provisioned capacity modes with storage
- **ELB Load Balancers**: ALB and NLB pricing with LCU/NLCU billing
- **EFS File Systems**: Storage by class (Standard, IA, Archive, One Zone), provisioned and elastic throughput
- **`aws-native` types**: a native type is priced like its `aws:` twin. `aws-native:ec2:Instance`, `aws-native:ec2:Volume`, `aws-native:rds:DbInstance`, `aws-native:ec2:NatGateway`, `aws-native:ec2:Eip`, `aws-native:s3:Bucket`, `aws-native:lambda:Function`, `aws-native:eks:Cluster`, `aws-native:logs:LogGroup` and `aws-native:cloudwatch:Alarm` are priced. An `aws-native:eks:Cluster` without a version defaults to standard control-plane pricing. An `aws-native:ec2:Instance` is priced with every EBS disk in its `blockDeviceMappings`. The alarm is $0 with the classic "not supported" detail. Zero-cost `aws-native` types (VPC, subnet, security group, IAM and similar) are $0. `aws-native:lambda:WebFunction` is listed under stub support; every other `aws-native` type is unsupported

**Stub Support (returns $0 with explanation):**

- RDS
- **`aws-native:lambda:WebFunction`**: $0 with a usage-based billing detail. Active CPU time and request charges are not estimated, and neither is carbon

## Actual Cost Estimation

This plugin provides basic actual cost estimation based on resource runtime and public pricing. However, it has significant limitations compared to billing-integrated solutions.

👉 **[Read the Actual Cost Estimation Guide](docs/actual-cost-estimation.md)** for details on accuracy, limitations with imported resources, and when to use a dedicated FinOps plugin.

## Features

- **gRPC Protocol**: Implements `CostSourceService` from `finfocus.v1` proto
- **Terraform Support**: Translates Terraform resource types (e.g., `aws_instance`) into Pulumi type tokens via the `ResolveResourceTypes` RPC, enabling `finfocus cost projected --terraform-state`. Names from that conversion (`memorySize`, `billingMode`, `loadBalancerType`, `nodeType`, `storageClass`) are accepted. SKU may be omitted for S3, Lambda, DynamoDB, ElastiCache, EFS, load balancers, NAT Gateway, and CloudWatch.
- **CloudFormation & SAM Support**: Implements `CostParseService/Parse` (`format: "cfn"`) for CloudFormation YAML/JSON templates and SAM resources (`AWS::Serverless::Function`, `AWS::Serverless::SimpleTable`), registers `SOURCE_FORMAT_CLOUDFORMATION` type mappings via `ResolveResourceTypes`, and exposes the standalone `pkg/cfnparse` library.
- **Region-Specific Binaries**: One binary per AWS region with embedded pricing
- **Carbon Footprint Estimation**: EC2 instances include gCO2e metrics using CCF methodology
- **Thread-Safe**: Concurrent RPC calls are handled safely
- **Graceful Errors**: Proto-defined error codes with detailed error information
- **No AWS Credentials Required**: Uses embedded public pricing data
- **Build Tags**: Optimized binaries with only relevant region pricing data

## Architecture

### Binary Distribution

Each region has its own binary to minimize size and ensure accurate pricing:

**US Regions:**

- `finfocus-plugin-aws-public-us-east-1` (US East - N. Virginia)
- `finfocus-plugin-aws-public-us-west-1` (US West - N. California)
- `finfocus-plugin-aws-public-us-west-2` (US West - Oregon)

**Europe Regions:**

- `finfocus-plugin-aws-public-eu-west-1` (EU - Ireland)

**Asia Pacific Regions:**

- `finfocus-plugin-aws-public-ap-southeast-1` (Asia Pacific - Singapore)
- `finfocus-plugin-aws-public-ap-southeast-2` (Asia Pacific - Sydney)
- `finfocus-plugin-aws-public-ap-northeast-1` (Asia Pacific - Tokyo)
- `finfocus-plugin-aws-public-ap-south-1` (Asia Pacific - Mumbai)

**Canada Regions:**

- `finfocus-plugin-aws-public-ca-central-1` (Canada Central - Montreal)

**South America Regions:**

- `finfocus-plugin-aws-public-sa-east-1` (South America - São Paulo)

### Cost Estimation

**EC2 Instances:**

- Pricing lookup: `instance_type + operating_system + tenancy`
- Monthly cost: `hourly_rate × 730 hours`
- Assumptions: Linux, Shared tenancy, 24×7 on-demand

**EBS Volumes:**

- Pricing lookup: `volume_type`
- Monthly cost: `rate_per_gb_month × volume_size_gb`
- Size extraction: From `tags["size"]` or `tags["volume_size"]`
- Default size: 8 GB if not specified

**Lambda Functions:**

- Pricing lookup: Requests and Compute Duration (GB-seconds)
- Monthly cost: `(requests × price_per_request) + (gb_seconds × price_per_gb_second)`
- GB-seconds: `(memory_mb / 1024) × (avg_duration_ms / 1000) × requests`
- Tag requirements: `requests_per_month`, `avg_duration_ms`
- Defaults: 128MB memory, 0 requests, 100ms duration if tags missing

**S3 Storage:**

- Pricing lookup: `storage_class`
- Monthly cost: `rate_per_gb_month × storage_size_gb`
- Size extraction: From `tags["size"]`
- Default size: 1 GB if not specified

**DynamoDB:**

- **On-Demand Mode**: `(read_requests × price_per_read) + (write_requests × price_per_write) + (storage_gb × price_per_gb_month)`
- **Provisioned Mode**: `(rcu × 730 × price_per_rcu_hour) + (wcu × 730 × price_per_wcu_hour) + (storage_gb × price_per_gb_month)`
- Tag requirements: `read_capacity_units`/`read_requests_per_month`, `write_capacity_units`/`write_requests_per_month`, `storage_gb`
- SKU specifies capacity mode: "provisioned" or defaults to "on-demand"

**ELB Load Balancers:**

- **ALB Pricing**: `(730 × hourly_rate) + (730 × lcu_per_hour × price_per_lcu)`
- **NLB Pricing**: `(730 × hourly_rate) + (730 × nlcu_per_hour × price_per_nlcu)`
- Load balancer type auto-detected from SKU (contains "alb"/"nlb") or defaults to ALB
- Tag requirements: `lcu_per_hour` (ALB) or `nlcu_per_hour` (NLB), or generic `capacity_units`

**RDS instances:**

- Monthly cost: `hourly_rate × 730 + storage_rate × storage_gb`.
- `multiAz: true` (alias `multi_az`) uses the AWS Multi-AZ rates for the
  instance and its storage, which cover the primary and the standby.
  `billing_detail` names it, for example
  `RDS db.t4g.medium PostgreSQL Multi-AZ, 730 hrs/month + 100GB gp3 storage`.
  - A class, edition, or storage type that AWS does not sell as Multi-AZ
    returns $0 with a `billing_detail` that names Multi-AZ. The Single-AZ
    rate is never used instead.
  - The extended support fee counts the vCPU of both instances, because AWS
    bills it on the standby too.
  - Pricing specifications, actual-cost estimates, and recommendations use the
    same rates.
  - Aurora has no Multi-AZ instance rates, so the setting does not change its
    price. Multi-AZ DB clusters (two readable standbys) are not priced.
- The `engine` input selects the Price List engine and edition. Engine
  values follow the AWS `CreateDBInstance` names, case-insensitive:

  | `engine` | Priced as |
  | --- | --- |
  | `mysql`, `postgres`, `mariadb` | MySQL, PostgreSQL, MariaDB |
  | `oracle-ee`, `oracle-ee-cdb` | Oracle Enterprise |
  | `oracle-se2`, `oracle-se2-cdb` | Oracle Standard Two |
  | `sqlserver-ee`, `sqlserver-se`, `sqlserver-web`, `sqlserver-ex` | SQL Server Enterprise, Standard, Web, Express |
  | `sqlserver-dev-ee` | SQL Server Enterprise Developer |
  | `db2-se`, `db2-ae`, `db2-ce` | Db2 Standard, Advanced, Community |
  | `oracle`, `sqlserver` | that engine, with the default edition |

- The estimate defaults to MySQL when the engine is absent or unsupported,
  including RDS Custom. The response records the engine as defaulted.
  Aurora follows that fallback unless the request supplies an engine
  version for an RDS cluster or cluster instance.
- `licenseModel` (alias `license_model`) selects the license model:

  | `licenseModel` | Priced as |
  | --- | --- |
  | `license-included` | License included |
  | `bring-your-own-license` | Bring your own license |
  | `bring-your-own-media` | Bring your own media (SQL Server) |
  | `marketplace-license` | Marketplace (Db2) |
  | `general-public-license`, `postgresql-license` | the engine's only model |

  Values are case-insensitive. In practice the choice changes Oracle
  Standard Two prices: License included and bring-your-own-license are both
  sold, and the license is about half the License included rate.
- With no `licenseModel`, or the Pulumi placeholder for a value not yet
  known, the default is License included, then Marketplace, then
  bring-your-own; with no edition named, Standard editions come first. When
  the class and edition sell more than one model, `billing_detail` says
  `license model defaulted to <model>` and `defaults_applied` records
  `license_model=<value>`.
- Any other `licenseModel` value keeps the default model, adds
  `licenseModel "<value>" not recognized; default license model used` to
  `billing_detail`, and logs a warning.
- For Oracle, SQL Server, and Db2, `billing_detail` names the edition and
  model, for example `RDS db.m5.large Oracle Standard Two (License included)`.
- When the License included rate has a cheaper bring-your-own-license twin
  for the same class and edition, `cost_breakdown` splits the instance cost
  into `compute` and `license` (the rate difference × 730), next to
  `storage`.
- A class not sold for the engine, edition, and declared model returns $0
  with `billing_detail` naming them, for example
  `RDS Oracle Enterprise (license model license-included) instance type "db.m5.large" not found in pricing data`.
  `GetActualCost` returns no results for it. No other model is used
  instead.
- SQL Server on seventh and eighth generation classes (m7i, r7i, m8i, r8i,
  m8id, r8id, m8a, r8a, x2m) bills the license separately from the
  instance. The estimate adds it from the AWS RDS license fee offer:
  `vCPU × (SQL Server rate + Windows rate)` per hour. A Multi-AZ deployment
  pays the Windows rate twice and the SQL Server rate once. Bring your own media
  and Developer editions pay only the Windows rate. `unit_price` includes
  it, `cost_breakdown.license` shows it, and `billing_detail` names it, for
  example `+ SQL Server and Windows license, 4 vCPU x $0.1660/vCPU-hr`.
  - The fee is billed on the class's own vCPU count. Below 4 vCPU the
    detail adds `(Microsoft 4-vCPU SQL Server license minimum may apply)`.
  - When the offer has no rate for the class, the estimate uses the
    instance rate alone and says
    `(SQL Server license billed separately on this instance class; not included)`.
  - `pricing_as_of` is then the older of the two offers' dates.
- Recommendations compare full hourly rates, license included, for classes
  of the same engine, edition, and license model. They skip Aurora, and skip a class whose SQL Server license rate is
  missing.

**ECS Fargate services**

The billing detail lists which inputs used defaults. If the service omits CPU,
memory, or task count, the estimate uses 0.25 vCPU, 0.5 GiB, or one task,
respectively. CPU, memory, architecture, operating system, and ephemeral storage
come from the linked task definition when the host sends it. A value set on the
service itself wins. When nothing describes the task, the estimate also assumes
x86_64 and lists the architecture as a default.

**Support lifecycle for RDS, Aurora, ElastiCache, and EKS**

For a version covered by the embedded AWS calendar, `GetProjectedCost` and
`EstimateCost` report `support_lifecycle` with the current phase, dated
windows, and monthly estimates where rates are available. RDS, Aurora, and
ElastiCache read `engineVersion` or `engine_version`. EKS reads `version`.
For ordinary RDS `EstimateCost` requests, include an instance class with
the engine and version. Aurora can report known dates without a class.

- With no explicit support pricing override, the calendar selects the current
  fee and its price band. A published price alone never selects the phase.
- `support_type` (`supportType`) can override pricing. With `extended`, RDS
  and ElastiCache accept `extended_support_year` (`extendedSupportYear`) as
  `1-2`, `1`, `2`, or `3`. The default for an explicit override is `1-2`.
- RDS and provisioned Aurora extended support use the price per vCPU-hour.
  ElastiCache Redis OSS uses the price per node-hour. These fees appear in
  `cost_breakdown.extended_support`. EKS adds the extended-support
  premium to the standard control-plane rate. An EKS upgrade policy that
  permits extended support still follows the version calendar.
- Aurora phase prices cover the supplied provisioned instance class and
  exclude shared storage and I/O. A cluster without a usable class reports
  known dates with phase prices unset.
- Missing rates and end-of-life windows leave the phase price unset. An
  existing base estimate can still be shown for a retired version. Historical `GetActualCost` and `GetPricingSpec` continue to use explicit
  support settings.

**Version upgrade recommendations**

For a covered resource, `GetRecommendations` can suggest upgrading to a
version in standard support. It estimates the monthly extended-support fee
avoided and shows the AWS support deadline and its source. Set
`FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` to change the default window of 90 days.
Set it to `0` to show recommendations only after extended support starts.

**Extended-support policy rule (optional)**

The plugin can serve one policy rule, `aws-extended-support`, through the
finfocus-spec `PolicySourceService`, so `finfocus policy check` can fail a
planned resource before an extended-support fee starts. The rule is off by
default. Set `FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY` to turn it on:

| Value | Effect |
| --- | --- |
| unset or `off` | No policy source is served or advertised. Nothing else changes. |
| `advisory` | Failures carry advisory severity. |
| `mandatory` | Failures carry mandatory severity. |

Any other value stops the plugin at startup with a message that names the
variable. The region binaries and the router serve the rule the same way. The
router answers in its own process and never starts a region binary for it.

The rule covers RDS MySQL and PostgreSQL instances, Aurora MySQL and
PostgreSQL clusters and cluster instances, ElastiCache Redis OSS clusters, and
EKS clusters. It reads the same engine and version inputs as the support
lifecycle in the preceding section, and the embedded AWS support calendar
decides the phase. The `aws-native` RDS cluster and ElastiCache cluster and
replication group tokens are judged like their classic types, even though
cost estimates do not price them. An attribute that is unknown at preview
counts as unknown even when a tag carries a value:

| Case | Outcome |
| --- | --- |
| Version in extended support or past end of life | `FAIL` |
| Standard support ends within `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` (default 90) | `FAIL` |
| Standard support ends after the horizon | `PASS` |
| Any other resource type or provider, or Oracle, SQL Server, MariaDB, Memcached, or Valkey | `NOT_APPLICABLE` |
| Engine or version missing, unknown at preview, malformed, or not in the calendar | No result (never `PASS`) |

The rule judges the version only. A `support_type` pricing override or an EKS
upgrade policy does not change the outcome, and support dates are the same in
every region.

### Carbon Estimation

AWS resources include carbon footprint estimation using the
[Cloud Carbon Footprint (CCF)](https://www.cloudcarbonfootprint.org/) methodology.

**Supported Services:**

| Service | Carbon Method |
|---------|---------------|
| EC2 | CPU/GPU power × utilization × grid factor |
| EBS | Storage energy × replication × grid factor |
| S3 | Storage energy × replication × grid factor |
| Lambda | vCPU equivalent × duration × grid factor |
| RDS | Compute + storage carbon |
| DynamoDB | Storage-based (SSD × 3× replication) |
| EFS | Storage energy × HDD coefficient × replication (3× regional, 2× One Zone) |
| EKS | Control plane included (shared); worker nodes as EC2 |

👉 **[Read the Carbon Estimation Guide](docs/carbon-estimation.md)** for detailed
methodology, formulas, and examples.

**EC2 Formula:**

```text
avgWatts = minWatts + (utilization × (maxWatts - minWatts))
energyKWh = (avgWatts × vCPUs × hours) / 1000
energyWithPUE = energyKWh × 1.135  (AWS PUE)
carbonGrams = energyWithPUE × gridIntensity × 1,000,000
```

**Features:**

- Returns `METRIC_KIND_CARBON_FOOTPRINT` in `ImpactMetrics` (unit: gCO2e)
- Supports 500+ EC2 instance types from CCF coefficients
- Region-specific grid emission factors for 12 AWS regions
- Utilization override: per-resource > request-level > 50% default

**Utilization Override:**

```json
{
  "utilization_percentage": 0.8,
  "resource": {
    "utilization_percentage": 0.9
  }
}
```

Priority: `resource.utilization_percentage` > `request.utilization_percentage` > 0.5

## Multi-Region Docker Image

This repository includes a multi-region Docker image that bundles all 12 supported regional binaries into a single container image. This is ideal for Kubernetes deployments where you want a single artifact.

👉 **[Read the ECS Deployment Guide](docs/ecs-deployment.md)** for production deployment on Amazon ECS.

### Build

```bash
docker build \
  --build-arg VERSION=v0.1.0 \
  -t finfocus-plugin-aws-public:latest \
  -f docker/Dockerfile .
```

### Run

```bash
docker run -d \
  --name finfocus-aws \
  -p 8001-8010:8001-8010 \
  -p 9090:9090 \
  finfocus-plugin-aws-public:latest
```

### Verify

- Health endpoint: `curl http://localhost:8001/healthz`
- Metrics endpoint: `curl http://localhost:9090/metrics`
- Logs should include JSON with a `region` field

### Security Scan

Run the included Trivy scan script:

```bash
./test/security/scan.sh finfocus-plugin-aws-public:latest
```

## Installation & Setup

### ⚠️ IMPORTANT: Build Tags Required

**The plugin requires Go build tags to embed region-specific pricing data.**

The v0.0.10 release was built without build tags, resulting in all costs returning $0.
Always use one of the methods below to build with the correct `-tags` flag.

### From Source

**For development/testing (fallback pricing):**

```bash
# Clone the repository
git clone https://github.com/rshade/finfocus-plugin-aws-public.git
cd finfocus-plugin-aws-public

# Build with fallback pricing (development only - NOT for production)
make build
```

**For production (real AWS pricing - RECOMMENDED):**

```bash
# Clone the repository
git clone https://github.com/rshade/finfocus-plugin-aws-public.git
cd finfocus-plugin-aws-public

# Build for default region (us-east-1 with real pricing)
make build-default-region

# OR build for any region with real pricing
make build-region REGION=us-east-1

# OR use go build directly with region tags
go build -tags region_use1 -o finfocus-plugin-aws-public-us-east-1 \
  ./cmd/finfocus-plugin-aws-public
```

### Using GoReleaser

```bash
# Generate pricing data for all supported regions (10 regions)
go run ./tools/generate-pricing \
  --regions us-east-1,us-west-1,us-west-2,eu-west-1,\
ap-southeast-1,ap-southeast-2,ap-northeast-1,\
ap-south-1,ca-central-1,sa-east-1 \
  --out-dir ./internal/pricing/data

# Build all region binaries (10 regions × 3 OS × 2 architectures)
goreleaser build --snapshot --clean
```

### Building Individual Region Binaries

```bash
# N. California (us-west-1)
go build -tags region_usw1 -o finfocus-plugin-aws-public-us-west-1 ./cmd/finfocus-plugin-aws-public

# Singapore (ap-southeast-1)
go build -tags region_apse1 -o finfocus-plugin-aws-public-ap-southeast-1 ./cmd/finfocus-plugin-aws-public

# Sydney (ap-southeast-2)
go build -tags region_apse2 -o finfocus-plugin-aws-public-ap-southeast-2 ./cmd/finfocus-plugin-aws-public

# Tokyo (ap-northeast-1)
go build -tags region_apne1 -o finfocus-plugin-aws-public-ap-northeast-1 \
  ./cmd/finfocus-plugin-aws-public

# Mumbai (ap-south-1)
go build -tags region_aps1 -o finfocus-plugin-aws-public-ap-south-1 ./cmd/finfocus-plugin-aws-public

# Canada (ca-central-1)
go build -tags region_cac1 -o finfocus-plugin-aws-public-ca-central-1 ./cmd/finfocus-plugin-aws-public

# South America (sa-east-1)
go build -tags region_sae1 -o finfocus-plugin-aws-public-sa-east-1 ./cmd/finfocus-plugin-aws-public
```

## Usage

### Starting the Plugin

The plugin is designed to be started by FinFocus core, but can be run
standalone for testing:

```bash
# Start the plugin (announces PORT on stdout)
./finfocus-plugin-aws-public-us-east-1
```

Output:

```text
PORT=50051
```

### Integration with FinFocus Core

FinFocus core discovers and communicates with the plugin via:

1. **Startup**: Core starts plugin binary as subprocess
2. **Port Discovery**: Core reads `PORT=<port>` from stdout
3. **gRPC Communication**: Core connects to `127.0.0.1:<port>`
4. **Lifecycle**: Core cancels context to trigger graceful shutdown

When the router forwards a request to a single region, it preserves the
child plugin’s gRPC error code, message, and details.

### Trace ID Propagation

The plugin supports distributed tracing through trace ID propagation for request
correlation across the FinFocus ecosystem.

#### How It Works

- **Request Correlation**: Each gRPC request can include a `trace_id` for tracking
  requests across multiple services
- **Automatic Generation**: If no `trace_id` is provided, the plugin automatically
  generates a UUID v4
- **Log Correlation**: All log entries include the `trace_id` for debugging and
  monitoring
- **Error Correlation**: Error responses include `trace_id` in the error details

#### Sending Trace ID

Include `trace_id` in gRPC metadata using the key `finfocus-trace-id`:

```go
import "google.golang.org/grpc/metadata"

// Create metadata with trace_id
md := metadata.Pairs("finfocus-trace-id", "your-custom-trace-id")
ctx := metadata.NewOutgoingContext(context.Background(), md)

// Use ctx for gRPC calls
```

#### Log Output

All structured log entries include the trace_id:

```json
{
  "time": "2024-01-15T10:30:00Z",
  "level": "info",
  "message": "Processing GetProjectedCost request",
  "plugin_name": "aws-public",
  "plugin_version": "1.0.0",
  "trace_id": "your-custom-trace-id",
  "operation": "GetProjectedCost",
  "resource_type": "ec2",
  "duration_ms": 5
}
```

#### Error Responses

Error responses include trace_id in the details map:

```json
{
  "code": 9,
  "message": "region mismatch",
  "details": {
    "pluginRegion": "us-east-1",
    "requiredRegion": "eu-west-1",
    "trace_id": "your-custom-trace-id"
  }
}
```

### ResourceDescriptor Format

Resources are described using the `ResourceDescriptor` proto message:

```protobuf
message ResourceDescriptor {
  string provider = 1;       // "aws"
  string resource_type = 2;  // "ec2", "ebs", "s3", etc.
  string sku = 3;            // instance_type (EC2) or volume_type (EBS). Optional for several services.
  string region = 4;         // "us-east-1", "us-west-2", etc.
  map<string, string> tags = 5;  // Additional metadata (e.g., "size": "100")
  google.protobuf.Struct attributes = 6; // Structured properties. These win over tags.
}
```

`attributes` are checked before tags. When both name the same property, the attribute value is used. Terraform state arrives with names such as `allocatedStorage` and `storageType`. The same names are accepted on tags.

Accepted names, by service:

- RDS: `storageType`, `allocatedStorage`, `multiAz`, `engineVersion`, `supportType`, `extendedSupportYear`, `licenseModel`
- DynamoDB: `billingMode`, `readCapacity`, `writeCapacity`
- ElastiCache: `nodeType`, `numCacheNodes`, `supportType`, `extendedSupportYear`
- Lambda: `memorySize`, `architectures`
- EKS: `upgradePolicy`
- Load balancing: `loadBalancerType`
- Auto Scaling: `desiredCapacity`, `minSize`, `mixedInstancesPolicy`
- NAT Gateway: `dataProcessedGb`
- CloudWatch: `logIngestionGb`, `logStorageGb`, `customMetrics`
- S3: `storageClass` (the `STANDARD` default applies when it is absent)
- EBS: `size`
- EFS: `throughputMode`, `provisionedThroughputInMibps`, `availabilityZoneName`, `sizeInBytes`

### Example: EC2 Instance

```json
{
  "provider": "aws",
  "resource_type": "ec2",
  "sku": "t3.micro",
  "region": "us-east-1"
}
```

**Response:**

```json
{
  "cost_per_month": 7.592,
  "unit_price": 0.0104,
  "currency": "USD",
  "billing_detail": "On-demand Linux, Shared tenancy, 730 hrs/month",
  "impact_metrics": [
    {
      "kind": "METRIC_KIND_CARBON_FOOTPRINT",
      "value": 3507.6,
      "unit": "gCO2e"
    }
  ]
}
```

### Example: EBS Volume

```json
{
  "provider": "aws",
  "resource_type": "ebs",
  "sku": "gp3",
  "region": "us-east-1",
  "tags": {
    "size": "100"
  }
}
```

**Response:**

```json
{
  "cost_per_month": 8.0,
  "unit_price": 0.08,
  "currency": "USD",
  "billing_detail": "gp3 volume, 100 GB, $0.0800/GB-month"
}
```

### Example: AP Region (Singapore)

```json
{
  "provider": "aws",
  "resource_type": "ec2",
  "sku": "t3.micro",
  "region": "ap-southeast-1"
}
```

**Response:**

```json
{
  "cost_per_month": 8.468,
  "unit_price": 0.0116,
  "currency": "USD",
  "billing_detail": "On-demand Linux, Shared tenancy, 730 hrs/month"
}
```

### Example: S3 Storage

```json
{
  "provider": "aws",
  "resource_type": "s3",
  "sku": "STANDARD",
  "region": "us-east-1",
  "tags": {
    "size": "100"
  }
}
```

**Response:**

```json
{
  "cost_per_month": 2.3,
  "unit_price": 0.023,
  "currency": "USD",
  "billing_detail": "S3 STANDARD storage, 100 GB, $0.0230/GB-month"
}
```

### Example: DynamoDB On-Demand

```json
{
  "provider": "aws",
  "resource_type": "dynamodb",
  "sku": "on-demand",
  "region": "us-east-1",
  "tags": {
    "read_requests_per_month": "1000000",
    "write_requests_per_month": "500000",
    "storage_gb": "50"
  }
}
```

**Response:**

```json
{
  "cost_per_month": 137.5,
  "unit_price": 0.023,
  "currency": "USD",
  "billing_detail": "DynamoDB on-demand, 1000000 reads, 500000 writes, 50GB storage"
}
```

### Example: DynamoDB Provisioned

```json
{
  "provider": "aws",
  "resource_type": "dynamodb",
  "sku": "provisioned",
  "region": "us-east-1",
  "tags": {
    "read_capacity_units": "100",
    "write_capacity_units": "50",
    "storage_gb": "50"
  }
}
```

**Response:**

```json
{
  "cost_per_month": 178.45,
  "unit_price": 0.00013,
  "currency": "USD",
  "billing_detail": "DynamoDB provisioned, 100 RCUs, 50 WCUs, 730 hrs/month, 50GB storage"
}
```

### Example: ALB Load Balancer

```json
{
  "provider": "aws",
  "resource_type": "elb",
  "sku": "alb",
  "region": "us-east-1",
  "tags": {
    "lcu_per_hour": "10"
  }
}
```

**Response:**

```json
{
  "cost_per_month": 219.0,
  "unit_price": 0.0225,
  "currency": "USD",
  "billing_detail": "ALB, 730 hrs/month, 10.0 LCU avg/hr"
}
```

## gRPC Service API

### Name()

Returns the plugin identifier.

```protobuf
rpc Name(NameRequest) returns (NameResponse);
```

**Response:** `name: "aws-public"`

This is the registry name. The host matches routing rules
(`routing.plugins[].name`) and `--adapter` against it, so write `aws-public`
there. Binaries and release assets keep the `finfocus-plugin-aws-public`
prefix.

### Supports()

Checks if the plugin can estimate costs for a given resource.

```protobuf
rpc Supports(SupportsRequest) returns (SupportsResponse);
```

**Returns:**

- `supported: true` - For EC2/EBS in plugin's region
- `supported: true` with reason - For stub services (S3, Lambda, etc.)
- `supported: false` with reason - For a non-AWS provider, a region mismatch, or an unknown type
- `supported_metrics` - For EC2: includes `METRIC_KIND_CARBON_FOOTPRINT`

The `capabilities_enum` list matches `GetPluginInfo` even when `supported` is
false. The SDK derives the legacy `capabilities` map from that list. Use
`supported` to decide whether the plugin can price this resource.

### GetProjectedCost()

Estimates monthly cost for a resource.

```protobuf
rpc GetProjectedCost(GetProjectedCostRequest) returns (GetProjectedCostResponse);
```

**Returns:**

- `cost_per_month` - Estimated monthly cost
- `unit_price` - Hourly rate (EC2) or per-GB-month rate (EBS)
- `currency` - Always "USD"
- `billing_detail` - Human-readable explanation of calculation
- `impact_metrics` - Array of environmental metrics (EC2 only: carbon footprint in gCO2e)

### GetPluginInfo()

Returns metadata about the plugin for compatibility verification and diagnostics.

```protobuf
rpc GetPluginInfo(GetPluginInfoRequest) returns (GetPluginInfoResponse);
```

**Returns:**

- `name` - The unique identifier for the plugin
- `version` - The plugin version (semver)
- `spec_version` - The finfocus-spec version implemented
- `providers` - List of supported cloud providers (e.g., ["aws"])
- `metadata` - Additional diagnostic key-value pairs (region, plugin type, and pricing freshness). `pricing_as_of` is the oldest embedded Price List `publicationDate`. `pricing_version.<service>` is that file's AWS `version`. Fallback builds also set `pricing_source=fallback`. Successful cost responses carry `pricing_as_of` and `pricing_version` for the offer that priced the resource. Zero-cost resources are not stamped.

## Web Server / HTTP API

The plugin includes a built-in web server for easy testing and inspection of plugin behavior.
This allows you to interact with the plugin using standard HTTP tools like `curl` or browser-based clients.

### Enabling Web Server

Set the environment variable before starting the plugin:

```bash
export FINFOCUS_PLUGIN_WEB_ENABLED=true
./finfocus-plugin-aws-public-us-east-1
```

The plugin will start and log: `"web serving enabled with multi-protocol support"`.

### Usage with `curl`

You can send JSON requests directly to the plugin's gRPC endpoints using HTTP/1.1 POST requests.

**Example: Get Projected Cost**

```bash
PORT=50051 # Replace with the actual port printed by the plugin

curl -X POST "http://localhost:$PORT/finfocus.v1.CostSourceService/GetProjectedCost" \
  -H "Content-Type: application/json" \
  -d '{
    "resource": {
      "provider": "aws",
      "resource_type": "ec2",
      "sku": "t3.micro",
      "region": "us-east-1"
    }
  }'
```

**Example: Get Plugin Info**

```bash
curl -X POST "http://localhost:$PORT/finfocus.v1.CostSourceService/GetPluginInfo" \
  -H "Content-Type: application/json" \
  -d '{}'
```

**Example: Get Actual Cost**

```bash
curl -X POST "http://localhost:$PORT/finfocus.v1.CostSourceService/GetActualCost" \
  -H "Content-Type: application/json" \
  -d '{
    "resource_id": "i-abc123",
    "tags": {
      "provider": "aws",
      "resource_type": "ec2",
      "sku": "t3.micro",
      "region": "us-east-1"
    },
    "start": "2024-01-01T00:00:00Z",
    "end": "2024-01-31T23:59:59Z"
  }'
```

When `resource` is present, its type, SKU, region, and sizing tags are the
pricing inputs. Omit `resource` and the plugin still reads `resource_id` and
`tags`, as in the example above.

**Response:**

```json
{
  "name": "aws-public",
  "version": "0.0.3",
  "specVersion": "v0.4.11",
  "providers": ["aws"],
  "metadata": {
    "region": "us-east-1",
    "type": "public-pricing-fallback"
  }
}
```

### Usage with JavaScript Client

You can use the native `fetch` API in JavaScript/TypeScript to interact with the plugin.

```javascript
const PORT = 50051; // Replace with actual port

// Example: Get Projected Cost
async function getCostEstimate() {
  const response = await fetch(`http://localhost:${PORT}/finfocus.v1.CostSourceService/GetProjectedCost`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      resource: {
        provider: 'aws',
        resource_type: 'ec2',
        sku: 't3.micro',
        region: 'us-east-1'
      }
    })
  });

  const data = await response.json();
  console.log('Estimated Cost:', data);
}

// Example: Get Recommendations
async function getRecommendations() {
  const response = await fetch(`http://localhost:${PORT}/finfocus.v1.CostSourceService/GetRecommendations`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      target_resources: [
        {
          provider: 'aws',
          resource_type: 'ec2',
          sku: 'm5.large',
          region: 'us-east-1'
        }
      ]
    })
  });

  const data = await response.json();
  console.log('Recommendations:', data);
}

getCostEstimate();
getRecommendations();
```

## Error Handling

### ERROR_CODE_UNSUPPORTED_REGION

Returned when resource region doesn't match plugin region.

**Error Details:**

```json
{
  "pluginRegion": "us-east-1",
  "requiredRegion": "eu-west-1"
}
```

**gRPC Code:** `FailedPrecondition`

### ERROR_CODE_INVALID_RESOURCE

Returned when ResourceDescriptor is missing required fields.

**gRPC Code:** `InvalidArgument`

## E2E Test Support

The plugin includes support for E2E testing with expected cost ranges and test
mode features.

### Enabling Test Mode

Set the environment variable before starting the plugin:

```bash
export FINFOCUS_TEST_MODE=true
./finfocus-plugin-aws-public-us-east-1
```

**Valid Values:**

- `true` - Enable test mode (enhanced logging, validation support)
- `false` or unset - Production mode (standard behavior)
- Other values - Treated as disabled with warning logged

### Expected Cost Ranges

Reference values for E2E test validation (as of 2025-12-01):

| Resource | SKU       | Region    | Monthly Cost | Tolerance |
|----------|-----------|-----------|--------------|-----------|
| EC2      | t3.micro  | us-east-1 | $7.592       | ±1%       |
| EBS      | gp2 (8GB) | us-east-1 | $0.80        | ±5%       |

### Enhanced Logging

When test mode is enabled, additional debug logs include calculation details:

```bash
LOG_LEVEL=debug FINFOCUS_TEST_MODE=true ./finfocus-plugin-aws-public-us-east-1
```

## Development

### Prerequisites

- Go 1.25+
- golangci-lint
- goreleaser (optional, for releases)

### Building

```bash
# Standard build (uses fallback pricing data)
make build

# Region-specific build
go build -tags region_use1 -o finfocus-plugin-aws-public-us-east-1 ./cmd/finfocus-plugin-aws-public
```

### Adding New AWS Regions

To add support for a new AWS region:

1. **Update regions.yaml**: Add the new region to `internal/pricing/regions.yaml`

   ```yaml
   regions:
     - id: euw3      # Short code (unique)
       name: eu-west-3  # Full AWS region name
       tag: region_euw3 # Build tag
   ```

   The build scripts read this file, so no script needs the new region.

2. **Generate configs**: Run the generation scripts

   ```bash
   make generate-embeds    # Creates embed_euw3.go
   make generate-goreleaser # Updates .goreleaser.yaml
   make verify-regions     # Validates all configurations
   ```

3. **Test the region**: Build and test the new region

   ```bash
   make build-region REGION=eu-west-3
   ```

The automated system ensures consistency across region configurations.

### Testing

```bash
# Run all tests
make test

# Run specific package tests
go test ./internal/plugin/... -v
go test ./internal/pricing/... -v
```

### Linting

```bash
make lint
```

### Project Structure

```text
.
├── cmd/
│   └── finfocus-plugin-aws-public/    # CLI entrypoint
│       └── main.go
├── pkg/
│   └── cfnparse/              # Standalone CloudFormation & SAM YAML/JSON parser
├── internal/
│   ├── plugin/
│   │   ├── plugin.go          # Plugin interface implementation
│   │   ├── supports.go        # Supports() RPC
│   │   ├── projected.go       # GetProjectedCost() RPC
│   │   └── *_test.go         # Unit tests
│   └── pricing/
│       ├── client.go          # Pricing lookup client
│       ├── types.go           # Pricing data structures
│       ├── embed_*.go         # Region-specific embedded data
│       └── data/              # Generated pricing JSON files
├── tools/
│   └── generate-pricing/      # Pricing data generator
│       └── main.go
├── .goreleaser.yaml           # Release configuration
└── Makefile                   # Build automation
```

## Edge Cases & Limitations

### EBS Volume Size

If `tags["size"]` or `tags["volume_size"]` is not provided, defaults to 8 GB.

**Response includes assumption:**

```text
"gp2 volume, 8 GB (defaulted), $0.1000/GB-month"
```

### Unknown Instance Types

If instance type is not found in pricing data, returns $0 with explanation.

### Stub Services

S3, RDS, DynamoDB return $0 with:

```text
"s3 cost estimation not fully implemented - returns $0 estimate"
```

### Region Boundaries

Each binary only serves estimates for its embedded region. Requests for other
regions return `ERROR_CODE_UNSUPPORTED_REGION`.

## Assumptions

- **EC2**: Linux operating system, Shared tenancy
- **Hours per Month**: 730 (24×7 on-demand)
- **Currency**: USD only
- **Pricing**: Public on-demand rates (no Reserved Instances, Spot, or Savings Plans)

## Troubleshooting

### Common Issues

#### "Region not supported by this binary"

- Ensure you're using the correct regional binary (e.g., `finfocus-plugin-aws-public-us-east-1` for `us-east-1` resources)

#### "EC2 instance type not found in pricing data"

- Verify the instance type is valid AWS instance type
- Check if the instance type is available in your region
- Regenerate pricing data if it's a new instance type: `make generate-pricing`

#### "failed to initialize pricing client"

- Ensure the binary was built with proper region tags
- Run `make generate-pricing` before building if pricing data is missing

#### Plugin not starting"

- Check that the binary has execute permissions: `chmod +x ./finfocus-plugin-aws-public-*`
- Verify you're in the correct directory
- Check stderr for detailed error messages

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Run `make lint && make test`
5. Submit a pull request

## Release Checklist (v0.0.11+)

**Before releasing a new version, ensure pricing data is embedded in all binaries.**

### Pre-Release (Before Creating Tag)

- [ ] Verify pricing data files exist: `ls -lh internal/pricing/data/*.json`
- [ ] Run unit tests with region tag: `go test -tags=region_use1 -run '^TestEmbeddedData_' ./internal/pricing/...`
- [ ] Run functional pricing test: `go test -tags=integration -run TestIntegration_VerifyPricingEmbedded ./internal/plugin/... -v`
- [ ] Run full test suite: `make test`
- [ ] Run linter: `make lint`

### During Release

- [ ] Use automated release workflow: GitHub Actions will build all regions
- [ ] Do NOT manually build with `make build` (uses fallback pricing)
- [ ] Do NOT build outside the CI/CD pipeline
- [ ] Verify workflow completes successfully

### Post-Release Verification

- [ ] Download released binary for primary region (us-east-1)
- [ ] Check binary size: `stat -c%s finfocus-plugin-aws-public-us-east-1` → should be > 10MB
- [ ] Verify binary signature/checksum matches release

### Testing Real Pricing

```bash
# Download released binary
wget https://github.com/rshade/finfocus-plugin-aws-public/releases/download/v0.x.x/finfocus-plugin-aws-public_v0.x.x_Linux_x86_64

# Extract and test against real Pulumi plan
./finfocus-plugin-aws-public-us-east-1 &
# Plugin starts and announces PORT

# Use gRPC client to verify costs for real instance types:
# - t3.micro should cost ~$7.59/month
# - m5.large should cost ~$96/month
# - NOT $0 for all instance types
```

**v0.0.10 Issue (DO NOT REPEAT):**

The v0.0.10 release shipped with fallback pricing (all costs = $0) because the binary
was built without region tags. This checklist prevents recurrence by:

1. Running verification tests in CI before merge
2. Running functional tests that query the binary for real costs
3. Verifying binary sizes after building all regions
4. Automating the release workflow (reduces manual errors)

## License

See [LICENSE](LICENSE) file for details.

## Attribution

### Cloud Carbon Footprint

This project uses instance specification data from
[Cloud Carbon Footprint](https://www.cloudcarbonfootprint.org/) for carbon
emission estimation.

> Copyright 2021 Thoughtworks, Inc.
> Licensed under the Apache License, Version 2.0

## Links

- [FinFocus Core](https://github.com/rshade/finfocus)
- [FinFocus Spec](https://github.com/rshade/finfocus-spec)
- [AWS Pricing Documentation](https://aws.amazon.com/pricing/)
- [API Documentation](docs/api.md)
- [ECS Deployment Guide](docs/ecs-deployment.md)
- [Code Documentation](https://pkg.go.dev/github.com/rshade/finfocus-plugin-aws-public)
