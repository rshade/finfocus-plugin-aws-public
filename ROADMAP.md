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
  - [ ] #524 Build release regions in a per-region matrix and publish from
    one job; unblocked now that #523 has shipped the pull request matrix [M]
- **[Ready] Router Hardening:**
  - [ ] #536 Concurrent cold starts that share one HOME race on the region
    binary download and return partial or zero totals; write downloads
    atomically or lock per region. Fix before #351, which would turn the
    partial writes into checksum failures [M]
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
- **[Planned] Policy Source:**
  - [ ] #538 Optional extended-support policy rule served through
    `PolicySourceService`, off by default. Blocked until
    rshade/finfocus-spec#707 (closed 2026-12-14) is in a finfocus-spec
    release and the pin here moves past v0.8.0 [M]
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

- [x] `plugin`: `aws-native:` type tokens priced through their `aws:` twins. [M]
- [x] `plugin`: each service claims only the resource types its estimator prices. [M]
- [x] `plugin`: CloudFormation and SAM templates parsed into resources for pricing. [L]
- [x] #513 `recommendations`: version upgrades suggested before extended-support fees. Closed 2026-12-06. [M]
- [x] #512 `pricing`: support lifecycle phases and prices for versioned resources. Closed 2026-12-06. [L]
- [x] #526 `deps`: finfocus-spec v0.8.0; router forwards child gRPC errors. Closed 2026-12-06. [S]
- [x] #523 `ci`: pull request region builds run as a per-region matrix. Closed 2026-12-05. [M]
- [x] #511 `plugin`: RDS priced by engine edition and declared license model. Closed 2026-12-04. [L]
- [x] #510 `plugin`: RDS and ElastiCache extended support fees priced. Closed 2026-12-04. [M]
- [x] #514 `pricing`: io2 and io2a EBS storage priced. Closed 2026-12-04. [S]
- [x] #515 `build`: an unknown region stops the build instead of using fallback. Closed 2026-12-04. [S]
- [x] #502 `plugin`: `Name()` and `GetPluginInfo` report the registry name `aws-public`. Closed 2026-11-20. [S]
- [x] #493 `pricing`: S3 indexed by API class; bucket size is usage-based. Closed 2026-11-20. [M]
- [x] #492 `plugin`: ASG priced from the referenced launch template type. Closed 2026-11-20. [S]
- [x] #491 `plugin`: only EKS clusters pay the control-plane fee; node groups priced. Closed 2026-11-20. [M]
- [x] #490 `pricing`: EC2 index keeps the On-Demand license-included SKU. Closed 2026-11-17. [M]
- [x] #484 `recommendations`: stable recommendation ids; excluded ids honored. Closed 2026-11-17. [M]
- [x] #480 `plugin`: `GetPricingSpec` failure logs carry `service_type`. Closed 2026-11-17. [S]
- [x] #390 `pricing`: Price List publication date returned as `pricing_as_of`. Closed 2026-11-17. [M]
- [x] #477 `plugin`: Elastic IP addresses priced hourly from public IPv4 rates. Closed 2026-11-16. [M]
- [x] #475 `plugin`: free EC2 networking resources return $0. Closed 2026-11-04. [S]
- [x] #472 `router`: `Supports` declines an AWS resource with no region. Closed 2026-11-04. [S]
- [x] #393 `plugin`: ECS Fargate services priced per task. Closed 2026-11-03. [L]
- [x] #409 `plugin`: EKS Fargate pods priced by vCPU and GiB. Closed 2026-11-03. [M]
- [x] #394 `plugin`: Amazon EFS estimator for storage, throughput, and carbon. Closed 2026-11-03. [M]
- [x] #395 `recommendations`: ElastiCache, Lambda arm64, and NAT endpoint recommendations. Closed 2026-11-02. [M]
- [x] #455 `plugin`: Windows EC2 priced by OS, with no Graviton advice. Closed 2026-11-02. [M]
- [x] #388 `plugin`: Terraform attribute names and optional SKUs priced. Closed 2026-10-19. [L]
- [x] #415 `plugin`: descriptor attributes read before tags on every RPC. Closed 2026-10-19. [L]
- [x] #437 `router`: a non-AWS provider is declined before a child launches. Closed 2026-10-19. [S]
- [x] #428 `plugin`: RDS storage priced from Pulumi storage inputs. Closed 2026-10-04. [S]
- [x] #404 `plugin`: legacy capability metadata dropped for the SDK backfill. Closed 2026-10-04. [S]
- [x] `plugin`: `GetPluginInfo` advertises settings (finfocus-spec v0.7.6). [S]
- [x] `deps`: finfocus-spec v0.7.5; handler status codes reach the host. [S]
- [x] `plugin`: finfocus-spec v0.7.4; `GetActualCost` reads `resource`. [S]
- [x] `plugin`: `PULUMICOST_*` fallbacks removed (breaking); prose and vulnerability checks in CI. Closed 2026-10-04. [M]
- [x] `deps`: finfocus-spec v0.7.3 with descriptor attributes. Closed 2026-10-04. [S]

### 2026-Q3

- [x] #389 `pricing`: NAT Gateway priced from the AmazonEC2 offer. Closed 2026-09-25. [M]
- [x] #385 `plugin`: Terraform types resolve to Pulumi tokens (#382). Closed 2026-09-24. [M]
- [x] #295 `plugin`: ASG cost estimator for autoscaling groups. Closed 2026-09-24. [L]
- [x] `lint`: golangci-lint v2.13.2 upgrade and `goconst` fixes. [S]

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

- [x] #196 Runtime-based GetActualCost with 730-hour fallback
- [x] #198 ResourceID pass-through in recommendation responses
- [x] #171 Per-service raw JSON embedding
- [x] #170 Per-service embedding refactor companion issue
- [x] FOCUS 1.2 cost records and standardized pricing specs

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
