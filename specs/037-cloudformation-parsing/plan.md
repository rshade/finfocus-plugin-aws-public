# Implementation Plan: CloudFormation Template Parsing

**Branch**: `037-cloudformation-parsing` | **Date**: 2026-12-09 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/037-cloudformation-parsing/spec.md`

## Summary

Implement `finfocus.v1.CostParseService/Parse` (`format: "cfn"`) across both the regional plugin binaries (`AWSPublicPlugin`) and the multi-region router (`router.Plugin`), backed by an exported, standalone, stateless `pkg/cfnparse` package built directly on `go.yaml.in/yaml/v3` (`yaml.Node` AST, promoted from indirect to direct in `go.mod`, adding zero external modules and zero `internal/*` imports). The parser accepts YAML (including CloudFormation short-form tags) and JSON templates via `content` or strictly root-confined `path` mode (`os.OpenRoot`), statically evaluates `Parameters`, `Mappings`, `Conditions`, pseudo-parameters (`AWS::Region`, `AWS::NoValue`), intrinsics, and same-template cross-resource references (ASG/LaunchTemplate, ECS Service/TaskDefinition, EKS Nodegroup/LaunchTemplate), translates 45 supported AWS CloudFormation + AWS SAM shorthand (`AWS::Serverless::Function`, `AWS::Serverless::SimpleTable`) resource types into canonical `ResourceDescriptor` messages ready for downstream cost estimation, omits and reports unresolvable runtime properties in `unknown_properties`, emits partial results with structured warnings, and exports `CloudFormationMappings` for registration as `SOURCE_FORMAT_CLOUDFORMATION` in `pkg/typeregistry`.

## Technical Context

**Language/Version**: Go 1.27.1

**Primary Dependencies**: `github.com/rshade/finfocus-spec v0.8.0` (`pluginsdk.CostParseProvider`, `pluginsdk.TypeRegistry`, `pbc.ParseRequest`/`ParseResponse`), `go.yaml.in/yaml/v3 v3.0.5` (already in `go.mod`, promoted from indirect to direct; zero new modules), `github.com/rs/zerolog`, `google.golang.org/grpc`, `google.golang.org/protobuf/types/known/structpb`

**Storage**: N/A (stateless, in-memory per-RPC parsing; read-only root-confined file access only when `root_path` is provided)

**Testing**: `go test`, `github.com/stretchr/testify`, `github.com/rshade/finfocus-spec/sdk/go/testing` (`plugintesting.RunCostParseConformance`), end-to-end CFN fixture-to-`GetProjectedCost` tests (`internal/plugin/cfn_fixture_test.go`), `grpcurl` manual verification

**Target Platform**: Linux, macOS (darwin), Windows (`amd64` / `arm64`, matching `.goreleaser.yaml` cross-compilation targets)

**Project Type**: gRPC / ConnectRPC Go plugin + multi-region router

**Performance Goals**: Typical templates (<= 50 resources, < 100 KB) parse in < 100 ms; strictly deterministic (`proto.Equal` identical across 100 consecutive invocations)

**Constraints**: Air-gapped / zero runtime network calls; zero AWS credentials; `parse_max_input_bytes = 1048576` (1 MiB); YAML AST depth/alias-expansion caps; negligible binary size impact (~30–50 KB, keeping regional binaries well under 200 MB warning / 250 MB ceiling); `UserData`/policy blobs excluded from `ResourceDescriptor.attributes` (64 KiB cap)

**Scale/Scope**: 45 CloudFormation + SAM shorthand resource types (`18` billable CFN types + `2` SAM shorthands + `25` zero-cost types; see [contracts/cfn-resource-mappings.md](contracts/cfn-resource-mappings.md)), both `content` and `path` input modes, single-file and multi-file stack isolation

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **I. Code Quality & Simplicity**: **PASS** — `pkg/cfnparse` is cleanly separated into single-responsibility files (`limits.go`, `options.go`, `warnings.go`, `mappings.go`, `parser.go`, `loader.go`, `rootread.go`, `open_unix.go`, `open_windows.go`, `eval.go`, `conditions.go`, `crossref.go`, `mapper.go`, `mapper_compute.go`), each under ~300 lines, with zero `internal/*` imports, reusing existing `go.yaml.in/yaml/v3` with zero archived third-party CloudFormation SDK bloat.
- **II. Testing Discipline**: **PASS** — Pure unit tests for YAML/JSON AST, intrinsics, conditions, cross-refs, and adversarial guards; SDK `plugintesting.RunCostParseConformance` over real in-memory gRPC for both `AWSPublicPlugin` and `router.Plugin`; end-to-end CFN fixture tests feeding `Parse()` outputs directly into `GetProjectedCost()`. No mocked proto/SDK dependencies.
- **III. Protocol & Interface Consistency**: **PASS** — Uses `finfocus.v1.CostParseService`, `pluginsdk.CostParseProvider`, `pluginsdk.WithParseLimits`, explicit `PLUGIN_CAPABILITY_COST_PARSE`, and `ParseParseLimits`-validated metadata on both `AWSPublicPlugin` and `router.Plugin` (including `ServeConfig.PluginInfo` parity in both `cmd/` entrypoints). Router serves `Parse` directly without spawning child binaries. Logs go exclusively to `stderr` via `zerolog`; no attribute values logged.
- **IV. Performance & Reliability**: **PASS** — No embedded pricing data filtered or modified; `pkg/cfnparse` adds < 100 KB to binary size (well below 200 MB warning / 250 MB ceiling); bounded AST recursion/alias counters and `os.OpenRoot` `io.LimitReader` prevent DoS; pure stateless concurrent-safe functions.
- **V. Build & Release Quality**: **PASS** — Build-tagged Unix/Windows file open helpers preserve `.goreleaser.yaml` cross-compilation (`linux`/`darwin`/`windows`); passes `make lint`, `make test`, `markdownlint-cli2`, and `grpcurl` checks.
- **Security Requirements**: **PASS** — Treats all inputs as untrusted (`os.OpenRoot`, non-blocking open, regular-file check, path traversal rejection, strict `options` allowlist, YAML bomb caps, no secrets/credentials in logs or attributes, loopback-only gRPC).

*Post-Design Re-Check (after Phase 1)*: **PASS** — `data-model.md` and `contracts/` introduce zero new dependencies, zero deviations from Constitution v2.2.0, and zero complexity exceptions.

## Project Structure

### Documentation (this feature)

```text
specs/037-cloudformation-parsing/
├── spec.md                              # Feature specification + Q1-Q5 clarifications
├── plan.md                              # This file (/speckit-plan output)
├── research.md                          # Phase 0 research decisions
├── data-model.md                        # Phase 1 entities, 3-state eval model, warnings
├── quickstart.md                        # Phase 1 runnable validation guide
├── checklists/
│   └── requirements.md                  # Spec quality checklist (16/16 passing)
└── contracts/
    ├── cost-parse-cfn.md                # CostParseService & GetPluginInfo contract
    └── cfn-resource-mappings.md         # Canonical CFN/SAM resource & property mappings
```

### Source Code (repository root)

```text
pkg/
└── cfnparse/                            # NEW: Exported, zero-internal-deps CloudFormation & SAM parser
    ├── limits.go                        # ParseConfig limits, AST safety bounds, ParseMetadata()
    ├── options.go                       # Strict ParseOptions allowlist parser ("parameters")
    ├── warnings.go                      # Structured ParseWarning constants and builders
    ├── mappings.go                      # CloudFormationMappings + regional service classification
    ├── parser.go                        # Entrypoint Parse(), SourceID/region check, deterministic sorting
    ├── loader.go                        # YAML/JSON yaml.Node loader, line errors, AST depth/alias guards, CFN markers
    ├── rootread.go                      # os.OpenRoot lexical directory traversal & cumulative byte cap
    ├── open_unix.go                     # //go:build !windows nonblocking regular-file open helper
    ├── open_windows.go                  # //go:build windows regular-file open helper
    ├── eval.go                          # 3-state static evaluator (Parameters, Mappings, Ref/Sub/Join/Select/Split/If/NoValue)
    ├── conditions.go                    # Conditions evaluator (Fn::Equals/And/Or/Not/If) with cycle guard
    ├── crossref.go                      # Per-file LaunchTemplate / LaunchConfig / TaskDefinition resolution
    ├── mapper.go                        # Storage, DB, networking, SAM table, and zero-cost translators
    ├── mapper_compute.go                # Compute, container, and SAM function translators + cross-ref wiring
    ├── parser_test.go                   # Unit tests: YAML/JSON mappings, SAM, Globals, region validation
    ├── eval_test.go                     # Unit tests: parameters, mappings, conditions, intrinsics, unknown_properties
    ├── crossref_test.go                 # Unit tests: ASG/ECS/EKS cross-resource refs & per-file isolation
    ├── safety_test.go                   # Adversarial tests: traversal, symlink escape, FIFO, YAML bombs, byte caps
    └── parser_bench_test.go             # Benchmark: 50-resource / <100 KB template < 100 ms target

internal/
├── typeregistry/
│   ├── typeregistry.go                  # MODIFIED: Register cfnparse.CloudFormationMappings for SOURCE_FORMAT_CLOUDFORMATION
│   └── typeregistry_test.go             # MODIFIED: Verify CFN type resolution coverage
├── plugin/
│   ├── plugin.go                        # MODIFIED: Advertise COST_PARSE + parse_* metadata in GetPluginInfo
│   ├── parse.go                         # NEW: AWSPublicPlugin.Parse() implementing pluginsdk.CostParseProvider
│   ├── parse_test.go                    # NEW: SDK RunCostParseConformance + plugin Parse unit tests
│   ├── cfn_fixture_test.go              # NEW: E2E CFN fixture -> Parse() -> GetProjectedCost() parity tests
│   └── testdata/
│       └── cfn/                         # NEW: YAML/JSON CloudFormation & SAM fixtures covering all mapped types
└── router/
    ├── router.go                        # MODIFIED: Advertise COST_PARSE + parse_* metadata in GetPluginInfo
    ├── parse.go                         # NEW: router.Plugin.Parse() handling CFN directly without child binaries
    └── parse_test.go                    # NEW: SDK RunCostParseConformance + router Parse tests

cmd/
├── finfocus-plugin-aws-public/
│   └── main.go                          # MODIFIED: Sync ServeConfig.PluginInfo with parse limits metadata
└── finfocus-plugin-aws-public-router/
    └── main.go                          # MODIFIED: Sync ServeConfig.PluginInfo with parse limits metadata
```

**Structure Decision**: Place all CloudFormation parsing logic and `CloudFormationMappings` in an exported, standalone package (`pkg/cfnparse`) with zero `internal/*` imports so it can be reused directly across other FinFocus repositories or split into its own Go module later, while both the regional plugin (`internal/plugin`) and multi-region router (`internal/router`) consume it directly without subprocess delegation and `pkg/typeregistry` registers `cfnparse.CloudFormationMappings` for `ResolveResourceTypes`.

## Complexity Tracking

No constitution violations.
