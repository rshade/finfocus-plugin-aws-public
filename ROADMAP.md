# Strategic Roadmap: finfocus-plugin-aws-public

## Mission Statement

To provide the most comprehensive, air-gapped cost and carbon estimation engine
for AWS, enabling continuous governance and pre-deployment planning without the
security overhead of cloud credentials.

---

## Immediate Focus [In Progress / Planned]

- **[In Progress] Build Infrastructure:**
  - [ ] #287 Consolidate region mappings to `regions.yaml` as single source
    of truth, eliminating hardcoded duplicates in shell scripts [M]
- **[Ready] Router Hardening:**
  - [ ] #351 Re-enable strict checksum verification for region binary
    downloads [S]
    - Unblocked: v0.1.9 `checksums.txt` is clean (66 entries, no `./`
      prefix).
  - [ ] #396 Make runtime region-binary downloads visible (startup warning,
    documented `FINFOCUS_PLUGIN_OFFLINE`) and plan offline-by-default;
    depends on #351 [M]
- **[Planned] Service Breadth Expansion:**
  - **Route53:** Hosted zones and basic query volume estimation.
  - **CloudFront:** Basic data transfer and request pricing (based on regional
    estimates).

---

## Future Vision [Researching / Planned]

- **[Planned] Recommendations & Planning:**
  - [ ] #392 Opt-in cross-region cost and carbon comparison via
    region-migration recommendations [L]
- **[Planned] Pricing Data Trust:**
  - [ ] #391 Pricing drift report comparing each release's pricing data with
    the previous release [L]
- **[Researching] Memory Optimization:** Implementing lazy-loading or
  memory-mapped access for embedded JSON files to reduce the runtime memory
  footprint without moving to an external database (#84) [L]
- **[Planned] Service Depth (Phase 2):**
  - **EBS Depth:** Adding IOPS and Throughput pricing for `gp3`, `io1`, and
    `io2`.
- **[Researching] Cross-Service Recommendations:** Static lookup logic to
  suggest move-to-managed alternatives (e.g., self-managed DB on EC2 -> RDS)
  based on Resource Tags.
- **[Planned] Additional Regions:** Expansion to include GovCloud
  (us-gov-west-1, us-gov-east-1) and specialized regions (Beijing/Ningxia,
  EU-North-1) as public pricing data parity allows. Infrastructure exists but
  regions.yaml catalog incomplete (#271, #272) [M]
- **[Planned] Forecasting Intelligence:**
  - **Growth Hints:** Implement logic to return `GrowthType` (Linear) for
    accumulation-based resources (S3, ECR, Backup) to support Core forecasting.
- **[Planned] Topology Awareness:**
  - **Lineage Metadata:** Populate `ParentResourceID` for dependent resources
    (e.g., EBS Volumes attached to Instances, NAT Gateways attached to VPCs) to
    support "Blast Radius" visualization.
- **[Planned] Capability Discovery Enhancements:**
  - **Dual-Layer Discovery:** Service-level and resource-level capability
    introspection for richer client integration (#258) [L]
- **[Planned] Testing & Quality:**
  - **E2E Integration Tests:** Pulumi YAML fixture-based end-to-end
    tests (#216) [L]
  - **Memory Profiling:** CI memory usage tracking for parsing (#182) [M]
  - **Pricing Metadata Validation:** Cross-service consistency checks
    (#181) [M]
  - **gRPCurl Integration Tests:** Pricing verification via gRPCurl (#174) [M]
  - **Pricing Client Refactor:** Better maintainability for initialization
    (#83) [M]
- **[Planned] Small Improvements:**
  - Test cleanup: #185, #129 [S]
  - Perf: traceLogger optimization (#265) [S]
  - Refactor: nolint conditionals (#264), port dedup (#259) [S]
  - Docker: configurable metrics threshold (#260) [S]
  - CloudWatch validation warnings (#212) [S]

---

## Completed Milestones

### 2026-Q4

- [x] `plugin`: `aws-native:` type tokens map onto their `aws:` twins, so
  `aws-native:ec2:Instance` prices as `aws:ec2/instance:Instance`. A short
  override list covers renamed types, and types whose inputs differ stay
  unsupported. `aws-native:lambda:WebFunction` is a usage-based $0 row. [M]
- [x] `plugin`: each service claims only the resource types its estimator
  prices. Other types in the EC2, EBS, RDS, Lambda, DynamoDB, ElastiCache,
  EFS, load balancer and CloudWatch modules, such as
  `aws:lambda/permission:Permission` or `aws:rds/subnetGroup:SubnetGroup`,
  are unsupported instead of supported with an error or a $0 row for the
  wrong service. [M]
- [x] #513 `recommendations`: version upgrade advice shows the AWS support
  deadline and the monthly extended-support fee avoided for covered RDS,
  Aurora, ElastiCache, and EKS versions. The window defaults to 90 days. [M]
- [x] #512 `pricing`: projected and estimate responses include support
  phases and monthly prices for covered RDS, Aurora, ElastiCache, and EKS
  versions. Embedded AWS calendars select the current support rate. [L]
- [x] #526 `deps`: upgraded to finfocus-spec v0.8.0 and Connect v2. The
  router forwards the child’s gRPC code, message, and error details. [S]
- [x] #523 `ci`: pull request region builds run one job per region,
  read from `regions.yaml`, behind a single `Build` check. The check
  passes about 5 minutes after a push instead of 31 to 39, and a new
  push cancels the older run for that pull request. [M]
- [x] #511 `plugin`: RDS engines with an edition (`oracle-ee`,
  `sqlserver-se`, `db2-se`, the `-cdb` variants) are priced as that engine
  and edition instead of MySQL. A declared `licenseModel` selects the
  license model (Oracle Standard Two BYOL or License included), and an
  unknown value gets a warning. SQL Server on unbundled classes (m7i, r7i,
  and later) now includes its license from the RDS license fee offer, with
  `cost_breakdown.license`. [L]
- [x] #510 `plugin`: RDS and ElastiCache extended support fees are priced
  when `support_type=extended` (RDS per vCPU-hour by engine major version,
  ElastiCache Redis per node-hour), for years 1-2 or 3, with a
  `cost_breakdown`. `GetPricingSpec` for RDS now finds real rates by
  resolving the engine like `GetProjectedCost`. [M]
- [x] #514 `pricing`: io2 and io2a EBS storage is priced. AWS lists their
  unit as `GB-month` instead of `GB-Mo`, so they were dropped and io2
  volumes returned no estimate. [S]
- [x] #515 `build`: `make build-region` and `make build-all-regions` stop on
  an unknown region instead of building fallback pricing under the region's
  name, and `scripts/region-tag.sh` is executable. [S]
- [x] #502 `plugin`: `Name()` and `GetPluginInfo` report the registry name
  `aws-public` from the region binaries and the router, so routing rules and
  `--adapter` written as `aws-public` match. Binary names are unchanged. [S]
- [x] #493 `pricing`: S3 storage is indexed by API class (`STANDARD` and
  the rest). DynamoDB storage keeps the Standard table class. A bucket
  with no size is usage-based instead of a 1 GB default. Other
  `aws:s3/*` types are not priced as buckets. [M]
- [x] #492 `plugin`: an ASG with no instance type of its own is priced
  from `ref.launchTemplate.sku` or `ref.launchConfiguration.sku` when
  the referenced type matches. [S]
- [x] #491 `plugin`: only `aws:eks/cluster:Cluster` pays the control-plane
  fee. Add-ons and the other free EKS types are $0. A managed node
  group is priced from its instances. Capabilities stay unsupported. [M]
- [x] #490 `pricing`: EC2 index keeps the On-Demand license-included SKU
  when Capacity Block or Windows license variants share a key. [M]
- [x] #484 `recommendations`: recommendation ids are stable name-based
  UUIDs, and `excluded_recommendation_ids` is honored even when
  `include_dismissed` is set. The router forwards that list,
  `include_dismissed`, and `projection_period` to each child. [M]
- [x] #480 `plugin`: `GetPricingSpec` validation failures log `resource_type`
  and `service_type`, matching `GetProjectedCost`. [S]
- [x] #390 `pricing`: embedded Price List `publicationDate` and `version` are
  returned as `pricing_as_of` and `pricing_version` on projected cost and
  pricing spec responses, and as `pricing_as_of` plus
  `pricing_version.<service>` on `GetPluginInfo`. Fallback builds also set
  `pricing_source=fallback`. [M]
- [x] #477 `plugin`: Elastic IPs (`aws:ec2/eip:Eip`) priced hourly from the
  AmazonVPC public IPv4 rates instead of failing with `resource.sku is
  required`; `eipAssociation` is zero-cost; Terraform `aws_eip` and
  `aws_eip_association` map to them. [M]
- [x] #475 `plugin`: internet gateways, route tables, route table
  associations, and routes return $0 instead of `resource.sku is required`
  (Terraform mappings included). Failed `GetProjectedCost` log lines now carry
  `resource_type` and `service_type`. Elastic IPs are not zero-cost and are
  not covered. [S]
- [x] #472 `router`: `Supports` declines an AWS resource with no region
  instead of returning `InvalidArgument`, and child errors keep their gRPC
  status (a missing SKU no longer reaches the host as `Unknown`). [S]
- [x] #395 `recommendations`: static ElastiCache (generation upgrade, Graviton,
  Redis to Valkey), Lambda arm64, and NAT Gateway S3/DynamoDB gateway endpoint
  recommendations, priced from embedded rates and descriptor tags. [M]
- [x] #455 `plugin`: Graviton recommendations are skipped for Windows
  instances, and EC2 recommendations are priced with the instance's own OS
  and tenancy. [M]
- [x] #393 `plugin`: ECS Fargate services (`aws:ecs/service:Service`) priced
  per task from vCPU, memory, ephemeral storage above 20 GiB, the Windows
  license fee, and `desired_count`; arm64 uses the Graviton rates. EC2 and
  EXTERNAL launch types return $0. ECS clusters and task definitions are
  zero-cost. Carbon is not estimated. [L]
- [x] #409 `plugin`: EKS Fargate pods (`aws:eks/fargate:Pod`) priced by
  requested vCPU and GiB from the AmazonECS Price List offer.
  `Client.FargateOnDemandRates` is shared with the ECS Fargate
  estimator (#393). [M]
- [x] #394 `plugin`: Amazon EFS cost estimator for
  `aws:efs/fileSystem:FileSystem` (storage per class, provisioned and
  elastic throughput, CCF carbon). Mount targets and access points are
  zero-cost. [M]
- [x] #388 `plugin`: Terraform attribute names and optional SKUs price the
  mapped Terraform types (S3, Lambda, DynamoDB, ElastiCache, load
  balancers, NAT Gateway, CloudWatch). Gateway Load Balancers and
  CloudWatch metric alarms return $0 with an unsupported billing detail. [L]
- [x] #415 `plugin`: `ResourceDescriptor.attributes` are read before tags
  on GetProjectedCost, GetPricingSpec, GetActualCost, and EstimateCost.
  Attribute values stay out of logs. [L]
- [x] #437 `router`: a non-AWS provider is declined before a region is
  resolved or a child is launched. `Supports` returns `supported=false`. [S]
- [x] `plugin`: finfocus-spec v0.7.6; `GetPluginInfo` now advertises the
  environment variables each binary reads as `PluginSetting` entries
  (`internal/pluginsettings`). [S]
- [x] #428 `plugin`: RDS storage priced from Pulumi `storageType`,
  `allocatedStorage`, and `multiAz` inputs. [S]
- [x] `deps`: finfocus-spec v0.7.5; handler gRPC status codes now reach
  the host instead of `Internal`. [S]
- [x] `plugin`: finfocus-spec v0.7.4; `GetActualCost` reads `resource`
  when the host sets it. [S]
- [x] #404 `plugin`: dropped the hand-built legacy capability metadata;
  finfocus-spec v0.7.3 fills in `supports_*` from the explicit list. [S]
- [x] `plugin`: removed the `PULUMICOST_*` environment variable fallbacks
  (breaking) and added Vale prose linting, commitlint, and govulncheck to CI
  (PR #411). [M]
- [x] `deps`: finfocus-spec v0.7.3 with `ResourceDescriptor.attributes`
  (PR #414). [S]

### 2026-Q3

- [x] #389 `pricing`: NAT Gateway priced from the AmazonEC2 offer. Closed 2026-09-25. [M]
- [x] #385 `plugin`: Terraform types resolve to Pulumi tokens (#382). Closed 2026-09-24. [M]
- [x] #295 `plugin`: ASG cost estimator for autoscaling groups. Closed 2026-09-24. [L]
- [x] `lint`: golangci-lint v2.13.2 upgrade and goconst fixes (PR #377). [S]

### 2026-Q1

- [x] #347 `pricing`: bare metal EC2 instances no longer return $0. Closed 2026-03-26. [S]
- [x] #344 `router`: logger plugin_name aligned with region binaries. Closed 2026-03-24. [S]
- [x] #343 `release`: exact artifact count validation in release-router.sh. Closed 2026-03-24. [S]
- [x] #321 `plugin`: service constants in zero-cost resource maps. Closed 2026-03-19. [S]
- [x] #319 `plugin`: zero-cost branch added to GetPricingSpec. Closed 2026-03-19. [S]
- [x] #318 `lint`: gosec suppression for tools/ narrowed to rules. Closed 2026-03-19. [S]
- [x] #316 `lint`: targeted nolint replaces global threshold increases. Closed 2026-03-19. [S]
- [x] #292 `plugin`: defaults metadata for sparse OldState cost diffs. Closed 2026-03-19. [M]
- [x] #291 `lint`: golangci-lint upgraded from v2.5.0 to v2.8.0. Closed 2026-03-19. [S]
- [x] #324 `plugin`: allowEmptyRegion made service-aware. Closed 2026-03-18. [S]
- [x] #323 `plugin`: injected logger in parsePositiveIntField. Closed 2026-03-18. [S]
- [x] #322 `router`: RWMutex child getters, reused EBS estimator. Closed 2026-03-18. [S]
- [x] #320 `router`: region extracted from ARN resource IDs. Closed 2026-03-18. [M]
- [x] #317 `plugin`: documented parsePositiveIntField zero rejection. Closed 2026-03-18. [S]
- [x] #315 `plugin`: documented parseGoMapString space limitation. Closed 2026-03-18. [S]
- [x] #325 `docs`: fixed doc/code mismatches across packages. Closed 2026-03-17. [S]
- [x] #314 `router`: restored context propagation for child processes. Closed 2026-03-17. [M]
- [x] #294 `plugin`: LaunchTemplate no longer priced as EC2. Closed 2026-03-16. [S]
- [x] #293 `plugin`: GetActualCost handles zero-cost resources. Closed 2026-03-16. [S]
- [x] #289 `lint`: resolved all findings, protected .golangci.yml. Closed 2026-03-16. [M]
- [x] #245 `router`: single-port multi-region router with fan-out. Closed 2026-03-02. [L]
- [x] `router`: router binary entrypoint with eager region warm-up. [M]
- [x] #157 `plugin`: memoized service type resolution. Closed 2026-01-24. [S]
- [x] #274 `plugin`: IAM resources handled as zero-cost. Closed 2026-01-19. [S]
- [x] #273 `region`: us-west-1 (N. California) region support. Closed 2026-01-19. [M]
- [x] #257 `plugin`: carbon metrics advertised per service. Closed 2026-01-18. [S]
- [x] #237 `plugin`: zero-cost VPC, Security Group, Subnet handling. Closed 2026-01-18. [M]
- [x] #244 `docker`: multi-region Docker image with all regions. Closed 2026-01-16. [L]
- [x] #243 `config`: CORS configuration via environment variables. Closed 2026-01-14. [S]
- [x] #239 `repo`: renamed to finfocus-plugin-aws-public. Closed 2026-01-13. [M]
- [x] #209 `plugin`: dev mode usage-profile heuristics. Closed 2026-01-12. [M]
- [x] #208 `plugin`: resource topology lineage linking. Closed 2026-01-12. [M]
- [x] #207 `plugin`: storage growth-type heuristics. Closed 2026-01-12. [S]
- [x] #228 `pricing`: go-json parsing for faster initialization. Closed 2026-01-04. [M]
- [x] #176 `pricing`: pre-allocated pricing index map capacity. Closed 2026-01-04. [S]
- [x] #160 `recommendations`: configurable maxBatchSize. Closed 2026-01-03. [S]
- [x] #156 `recommendations`: optional strict validation mode. Closed 2026-01-03. [S]

### 2025-Q4

- [x] #196 `plugin`: runtime-based GetActualCost with 730-hour fallback. Closed 2025-12-31. [L]
- [x] #198 `recommendations`: ResourceID pass-through in responses. Closed 2025-12-26. [S]
- [x] #171 `pricing`: per-service raw JSON embedding. Closed 2025-12-21. [L]
- [x] #170 `pricing`: per-service embedding refactor (companion issue). Closed 2025-12-21. [M]
- [x] `plugin`: FOCUS 1.2 cost records and standardized pricing specs. [M]

### Foundation

- **Core Infrastructure:** gRPC `CostSourceService` implementation, regional
  build matrix (12 regions), and `zerolog` trace propagation.
- **Compute:** EC2 On-Demand cost estimation, Lambda (requests + GB-seconds,
  x86_64/arm64), and CCF-based Carbon Footprint (gCO2e) metrics.
- **Storage:** EBS (Basic Storage GB-month pricing), S3 (Storage by storage
  class).
- **Managed Services:** EKS Control Plane, DynamoDB (On-Demand/Provisioned
  with validation and hardening), ELB (ALB/NLB with LCU/NLCU support), RDS
  (instance + storage, multi-engine), and ElastiCache (Redis/Memcached/Valkey
  node pricing).
- **Networking:** NAT Gateway (hourly + data processing per GB), CloudWatch
  (Logs ingestion/storage with tiered pricing, custom metrics).
- **Optimization:** `GetRecommendations` batch processing for
  `target_resources` (up to 100 items), SDK mapping package integration for
  configurable recommendation rules.
- **Carbon Estimation (Comprehensive):** Full carbon footprint estimation
  suite covering EC2 (CPU/GPU), EBS (SSD/HDD), RDS (compute + storage),
  S3 (by storage class), Lambda (vCPU-equivalent), DynamoDB (storage-based),
  EKS (control plane), ElastiCache (EC2-equivalent mapping), embodied carbon,
  and GPU-specific power specs.

---

## Strategic Guardrails

1. **Statelessness:** No local databases or historical trend storage. Data
   "intelligence" (comparisons) belongs in FinFocus Core.
2. **Air-Gapped:** Zero runtime network calls. All estimates derived from
   build-time snapshots.
3. **Static Logic:** Recommendations are based on static mappings and SKU
   attributes, never on live monitoring or external telemetry.
