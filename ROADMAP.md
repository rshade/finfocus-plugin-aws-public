# Strategic Roadmap: finfocus-plugin-aws-public

## Mission Statement

To provide the most comprehensive, air-gapped cost and carbon estimation engine
for AWS, enabling continuous governance and pre-deployment planning without the
security overhead of cloud credentials.

---

## Immediate Focus [In Progress / Planned]

- **[In Progress] GovCloud Regions:**
  - [ ] #271 Add us-gov-west-1 (GovCloud West) region support [M]
  - [ ] #272 Add us-gov-east-1 (GovCloud East) region support [M]
    - Implemented together on one unpushed branch: `regions.yaml`, embeds,
      GovCloud grid factors, Docker, router tests, size floors, and docs.
      Remaining: rebase onto `main` (the branch still carries the
      pre-squash #524 commits) and open the PR.
- **[Ready] Router Hardening:**
  - [ ] #351 Re-enable strict checksum verification for region binary
    downloads [S]
    - Unblocked: every `checksums.txt` from v0.1.9 through v0.3.4 has 66
      entries, none with a `./` prefix, and #536 ended the concurrent
      writes that strict checks would have turned into checksum failures.
  - [ ] #396 Make runtime region-binary downloads visible (startup warning,
    documented `FINFOCUS_PLUGIN_OFFLINE`) and plan offline-by-default;
    depends on #351 [M]

---

## Future Vision [Researching / Planned]

- **[Needs Decision] Spec fields #233 left as placeholders:** #233 closed
  #208 and #209 with two placeholders that always return false; both were
  reopened on 2026-12-17. Decide for each: implement against finfocus-spec
  v0.8.3, or close as won't-do.
  - [ ] #209 Dev-mode cost profile from the request's `usage_profile` [M]
  - [ ] #208 Topology lineage; v0.8.3 has `lineage` on the descriptor and
    on actual-cost results, but not on projected-cost responses [M]
  - [ ] #264 Remove the `//nolint:unused` placeholders once #208 and #209
    are decided [S]
- **[Planned] Recommendations & Planning:**
  - [ ] #392 Opt-in cross-region cost and carbon comparison via
    region-migration recommendations [L]
- **[Planned] Pricing Data Trust:**
  - [ ] #391 Pricing drift report comparing each release's pricing data with
    the previous release, built on the matrix release workflow [L]
- **[Planned] Memory & Startup:**
  - [ ] #84 Reduce parsing memory with lazy loading or memory-mapped access,
    no external database; measure a baseline first [L]
  - [ ] #182 Track parsing memory and allocations in CI [M]
  - [ ] #83 Make pricing client initialization table-driven [M]
  - [ ] #265 Profile `traceLogger` allocations before changing it [S]
- **[Planned] Docker Image:**
  - [ ] #259 Derive the image's region and port lists from `regions.yaml`;
    they have already drifted (the metrics aggregator scrapes 8001-8012
    while 10 regions run) [S]
  - [ ] #260 Make the metrics aggregation failure threshold configurable [S]
- **[Planned] Testing & Quality:**
  - [ ] #216 Pulumi YAML fixture runner for end-to-end tests [L]
  - [ ] #174 Optional grpcurl smoke test over gRPC reflection [M]
  - [ ] #185 Binary size limit in PR CI; needs a 250 MB or 300 MB
    decision [S]
  - [ ] #129 Build integration test binaries into `t.TempDir()` [S]
- **[Planned] Service Breadth:** Route53 (hosted zones and query volume) and
  CloudFront (data transfer and requests from regional estimates).
- **[Planned] Service Depth (Phase 2):** EBS IOPS and throughput pricing for
  `gp3`, `io1`, and `io2`.
- **[Planned] Forecasting Intelligence:** `GrowthType` hints for
  accumulation-based resources not yet covered (ECR, Backup).
- **[Researching] Cross-Service Recommendations:** Static lookup logic to
  suggest move-to-managed alternatives (e.g., self-managed DB on EC2 -> RDS)
  based on Resource Tags.
- **[Researching] Additional Regions:** Specialized regions (Beijing/Ningxia,
  eu-north-1) as public pricing data parity allows. GovCloud is in Immediate
  Focus.

---

## Completed Milestones

### 2026-Q4

- [x] `plugin`: ECS Fargate size and architecture read from the linked task definition. [S]
- [x] #561 `pricing`: Multi-AZ RDS instances and storage priced at AWS Multi-AZ rates. [M]
- [x] `deps`: Go 1.27.5 for releases, kept in step by Renovate; vulnerability scan blocks CI. [S]
- [x] #562 `plugin`: show defaulted ECS Fargate inputs in the billing detail. [S]
- [x] #258 `capabilities`: keep `Supports` in sync with `GetPluginInfo` for both binaries. [M]
- [x] #559 `plugin`: price EKS clusters without a version or SKU at the standard rate. [S]
- [x] #538 `policy`: optional extended-support rule served through `PolicySourceService`. Closed 2026-12-17. [M]
- [x] `deps`: finfocus-spec v0.8.3. [S]
- [x] #524 `release`: regions built in parallel jobs, published from one job. Closed 2026-12-17. [M]
- [x] #536 `router`: concurrent cold starts install region binaries atomically. Closed 2026-12-17. [M]
- [x] #212 `pricing`: CloudWatch missing-field warnings (shipped in #210). Closed 2026-12-17. [S]
- [x] #287 `build`: `regions.yaml` is the only region list; scripts read it. Closed 2026-12-14. [M]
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
2. **Air-Gapped:** Region binaries make zero runtime network calls; all
   estimates come from build-time snapshots. The router's one exception,
   downloading a missing region binary from this project's releases, is
   defined in CONTEXT.md rule 1 and disabled by `FINFOCUS_PLUGIN_OFFLINE`.
3. **Static Logic:** Recommendations are based on static mappings and SKU
   attributes, never on live monitoring or external telemetry.
