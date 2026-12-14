# Research: CloudFormation Template Parsing

**Feature**: `037-cloudformation-parsing` | **Date**: 2026-12-09 | **Spec**: [spec.md](spec.md)

## Research Decisions

### 1. CloudFormation & SAM Parser Engine

- **Decision**: Implement `pkg/cfnparse` as an exported, standalone package (zero imports from `internal/*`) directly on top of **`go.yaml.in/yaml/v3`** (`yaml.Node` AST), promoting the existing `go.yaml.in/yaml/v3 v3.0.5` entry in `go.mod` from indirect to direct and adding zero new external modules.
- **Rationale**:
  - `gopkg.in/yaml.v3` was archived in April 2025; **`go.yaml.in/yaml/v3`** is the official maintained YAML Organization drop-in fork and is already present in `go.mod` (`v3.0.5`).
  - Placing the parser under `pkg/cfnparse` (with zero imports from `internal/*`) keeps it cleanly decoupled and directly reusable by other FinFocus repositories or extractable into its own Go module later—without inheriting any CLI or AWS SDK fork baggage.
  - Operating directly on `yaml.Node` handles both YAML 1.2 and JSON in a single parser, preserves exact physical `node.Line` numbers (`FR-017`), preserves `!Tag` AST nodes for short-form intrinsics (`!Ref`, `!Sub`, `!GetAtt`, etc.), supports pre-evaluation YAML alias-expansion and nesting-depth bounds (`FR-004`), cleanly supports 3-state `Resolved`/`Unknown`/`NoValue` evaluation (`FR-011`–`FR-014`), and adds only ~30–50 KB to compiled binaries.
- **Alternatives considered**:
  - `github.com/awslabs/goformation/v7` (full module): Archived by AWS on October 17, 2024; 1,200+ generated AWS resource structs bloat regional binaries (risking the Constitution's 200 MB warning / 250 MB ceiling); base64-encoded intrinsics lose physical line numbers and `unknown_properties` dot-path fidelity; depends on unmaintained `sanathkr/yaml`.
  - `github.com/awslabs/goformation/v7/intrinsics` (subpackage only): Avoids the 1,200+ struct bloat, but is still archived with `sanathkr/yaml`, collapses unresolved intrinsics to `nil` (conflating `AWS::NoValue`, `null`, and `unknown_properties`), lacks 3-state `Condition` evaluation (`condition_unresolved`), and drops physical YAML line numbers (`FR-017`).
  - `github.com/aws-cloudformation/rain` (`cft/parse`): Archived read-only by AWS on July 29, 2026 (final release `v1.24.4` in April 2026); parses and normalizes YAML AST only without evaluating `Parameters`, `Conditions`, or intrinsics.
  - `github.com/awesome-foundation/cfnrain` (`cft/parse` — direct dependency or fork): Active mid-2026 community fork of Rain, but rejected for both importing and forking: `cft/parse` is only ~350 lines (`NormalizeNode` + `ParseSub`) built on archived `gopkg.in/yaml.v3`, performs no static intrinsic/condition/cross-ref evaluation, and carries an entire AWS deployment CLI codebase that creates unnecessary `govulncheck` and dependency-sync overhead.
  - `github.com/aquasecurity/trivy` (`pkg/iac/scanners/cloudformation/parser`): Actively maintained and validates the custom `yaml.Node` AST approach, but is not a standalone Go module (embedded inside monolithic `github.com/aquasecurity/trivy`).
  - `github.com/crewjam/go-cloudformation`: Dormant (primary commits ~8–10 years old), JSON-oriented, no YAML short-tag intrinsic evaluator or SAM support.

### 2. Protocol Integration & Discovery Metadata Gate

- **Decision**: Implement `pluginsdk.CostParseProvider` (`Parse(context.Context, *pbc.ParseRequest) (*pbc.ParseResponse, error)`) on both `AWSPublicPlugin` (`internal/plugin/parse.go`) and `router.Plugin` (`internal/router/parse.go`), delegating to the shared `pkg/cfnparse` package. Both plugins explicitly append `pbc.PluginCapability_PLUGIN_CAPABILITY_COST_PARSE` in `capabilities()` and merge `parse_formats="cfn"`, `parse_input_modes="content,path"`, and `parse_max_input_bytes="1048576"` into `GetPluginInfo().Metadata` as well as `ServeConfig.PluginInfo` in both `cmd/` entrypoints.
- **Rationale**:
  - Both `AWSPublicPlugin` and `router.Plugin` implement `GetPluginInfo` with an explicit non-empty `Capabilities` slice, which disables SDK capability auto-inference. `pluginsdk.Serve` enforces `configuredParseLimits` at startup and fails with `ErrInvalidParseLimits` unless all three `parse_*` metadata keys are present on `GetPluginInfo()`.
  - Serving `Parse` directly in `router.Plugin` (mirroring `ResolveResourceTypes`) satisfies `FR-001` without spawning or routing to a region-specific child binary.
- **Alternatives considered**:
  - Forwarding `Parse` from the router to a region child binary: Rejected because template parsing is region-independent and stateless; forwarding would violate `FR-001` and add unnecessary child-process startup latency.

### 3. Root-Confined Directory Traversal & Cross-Platform File Reads

- **Decision**: Implement `path` mode using Go stdlib `os.OpenRoot(rootPath)` and `fs.WalkDir` in deterministic lexical order, paired with a build-tagged nonblocking open helper (`open_unix.go` with `//go:build !windows` using `os.O_RDONLY|syscall.O_NONBLOCK`, and `open_windows.go` with `//go:build windows` using `os.O_RDONLY`). Verify `info.Mode().IsRegular()` before reading, bound every read with `io.LimitReader`, and accumulate raw bytes read against `MaxInputBytes` (1 MiB) before crossing the cap. Scan `.yaml`, `.yml`, `.json`, and `.template` files; parse only files exhibiting a CloudFormation marker (`AWSTemplateFormatVersion` or a `Resources` map with typed entries), and ignore unrelated files while still counting their read bytes toward the cap.
- **Rationale**:
  - `os.OpenRoot` prevents TOCTOU symlink escapes outside the submitted root directory (`FR-004`).
  - `O_NONBLOCK` on Unix prevents named pipes/FIFOs or device nodes from hanging the handler before `Stat().Mode().IsRegular()` rejects them, while the Windows build tag keeps GoReleaser cross-compilation (`linux`/`darwin`/`windows`) green.
  - CloudFormation marker filtering keeps repository-root `path` scans usable when `package.json`, `tsconfig.json`, or CI YAML files live alongside templates (`FR-003`).
- **Alternatives considered**:
  - `filepath.WalkDir` with `filepath.Rel` prefix checks: Rejected because path-string checks are vulnerable to symlink race conditions.
  - Unconditional `syscall.O_NONBLOCK`: Rejected because `syscall.O_NONBLOCK` is not portable to Windows targets in `.goreleaser.yaml`.

### 4. Three-State Static Evaluator & Indeterminate Conditions

- **Decision**: Represent expression evaluation as a 3-state `evalResult{kind: evalResolved | evalUnknown | evalNoValue, val: any}` and condition evaluation as `condResult{condTrue | condFalse | condUnknown}`.
  - `AWS::NoValue` produces `evalNoValue`, omitting the enclosing object property or list element cleanly.
  - Runtime/unresolvable expressions (`Fn::GetAtt`, `Fn::ImportValue`, `Fn::Cidr`, `Fn::GetAZs`, `Fn::Base64` with unknown input, resource-to-resource `Ref`, `{{resolve:...}}` dynamic references, or `Ref` to a parameter with neither default nor override) produce `evalUnknown`, omitting the property from `attributes` (never emitting `null`) and recording its dot-separated path (or containing property path for lists or keys with literal dots) in `unknown_properties`.
  - When a resource's `Condition` evaluates to `condFalse`, omit the resource and emit a source-linked `WARNING` (`resource_skipped`). When it evaluates to `condUnknown`, include the resource and emit a source-linked `WARNING` (`condition_unresolved`).
- **Rationale**: Cleanly separates `AWS::NoValue` (property absent, not unknown), legitimate falsy/zero values (`0`, `false`, `""` -> `evalResolved`), and unresolvable intrinsics (`evalUnknown`), directly satisfying `FR-010`–`FR-014`, `SC-006`, and `pluginsdk.ValidateParseResponse` strict `absentParseAttribute` checks.
- **Alternatives considered**: Using Go `nil` to represent both `AWS::NoValue` and unknown values (cannot distinguish deliberate omission from unresolved properties).

### 5. Required `AWS::Region` Validation Timing

- **Decision**: Validate `options.parameters["AWS::Region"]` after filtering out `condFalse` and unsupported/skipped resources, requiring a non-empty `AWS::Region` whenever at least one emitted resource belongs to a billable regional AWS service (i.e., `Service` is not global S3/IAM and not in `ZeroCostServices`). Templates emitting only global/zero-cost resources succeed without `AWS::Region`.
- **Rationale**: Matches `FR-010` while avoiding false failures when a regional resource is disabled by a false `Condition` or when a stack defines only VPC/IAM/S3 resources.
- **Alternatives considered**: Checking `AWS::Region` unconditionally before template evaluation (rejects valid global/IAM-only or zero-cost VPC templates).

### 6. Single Source of Truth for Type Mappings & AWS SAM Shorthands

- **Decision**: Export the canonical `CloudFormationMappings` map from `pkg/cfnparse` (keeping `pkg/cfnparse` free of `internal/*` imports) and register `cfnparse.CloudFormationMappings` inside `pkg/typeregistry.New()` under `pbc.SourceFormat_SOURCE_FORMAT_CLOUDFORMATION`. Include both standard `AWS::*` resource types matching all supported billable and zero-cost estimators and the two directly priceable AWS SAM shorthands (`AWS::Serverless::Function` → `aws:lambda/function:Function`, `AWS::Serverless::SimpleTable` → `aws:dynamodb/table:Table`), with `Globals.Function` inheritance for SAM functions.
- **Rationale**: Eliminates drift between `ResolveResourceTypes` (`FR-020`) and `CostParseService/Parse` (`FR-007`), avoids duplicating mapping tables, and keeps `pkg/cfnparse` independently importable.
- **Alternatives considered**: Defining mappings in `pkg/typeregistry` (would make `pkg/cfnparse` depend on the registry package) or maintaining separate mapping tables (risks divergence over future service additions).
