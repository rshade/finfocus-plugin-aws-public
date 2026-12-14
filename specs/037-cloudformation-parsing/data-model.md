# Data Model: CloudFormation Template Parsing

**Feature**: `037-cloudformation-parsing` | **Date**: 2026-12-09 | **Spec**: [spec.md](spec.md)

## Overview

The CloudFormation parser (`pkg/cfnparse`) transforms untrusted YAML/JSON template inputs into validated `pbc.ParseResponse` payloads containing normalized `pbc.ParsedResource` entries and `pbc.ParseWarning` diagnostics. All parsing is pure, stateless, free of `internal/*` dependencies, and isolated per template file.

## Core Entities & Types

### 1. `ParseConfig` (Parser Configuration & Safety Limits)

| Field | Value / Type | Purpose |
| --- | --- | --- |
| `Format` | `"cfn"` | Advertised format identifier in `parse_formats` |
| `InputModes` | `[]string{"content", "path"}` | Advertised modes in `parse_input_modes` |
| `MaxInputBytes` | `1048576` (1 MiB) | Cumulative raw input byte cap (`parse_max_input_bytes`) |
| `MaxNestingDepth` | `64` | Maximum YAML AST depth and recursive intrinsic depth |
| `MaxExpandedNodes` | `100000` | Maximum YAML AST nodes visited during alias/intrinsic expansion |
| `MaxAliasExpansions` | `10000` | Maximum YAML `*alias` dereferences per document (anti-billion-laughs guard) |
| `MaxEvalSteps` | `1000000` | Maximum intrinsic evaluation steps per request, across every file. Parameter defaults and mapping values are evaluated once per template and shared, so repeated references cost one evaluation; the step cap bounds the work that sharing cannot, such as a chain cut short by `MaxNestingDepth`. Evaluation also checks the request context, so a cancelled request stops early |
| `MaxEvalBytes` | `16777216` (16 MiB) | Maximum bytes intrinsic evaluation may build per request: every string `Fn::Join`, `Fn::Sub`, `Fn::Base64`, `Fn::Split`, or a list-typed parameter produces, charged before it is allocated, plus the expanded size of a cached list or mapping each time it is reused. A breach of either evaluation cap rejects the request with `InvalidArgument` naming the file |

### 2. `ParseOptions`

Validated from `ParseRequest.Options` (`*structpb.Struct`) using a strict key allowlist:

| Key | Type | Required | Rules |
| --- | --- | --- | --- |
| `parameters` | `map[string]string` (Struct of scalars) | No | Scalar strings, numbers, or booleans converted to string; any non-scalar value, non-Struct `parameters`, or unknown top-level option key returns `InvalidArgument`. `AWS::Region` is passed inside `parameters`. |

### 3. `TemplateDocument` (Per-File AST & Sections)

Each submitted or discovered CloudFormation file parses into an isolated `TemplateDocument`:

| Field | Type | Description |
| --- | --- | --- |
| `Path` | `string` | Portable slash-separated relative path |
| `RawBytes` | `int64` | Raw byte size counted against `MaxInputBytes` |
| `Root` | `*yaml.Node` | Document root AST node preserving physical line numbers |
| `HasCFNMarker` | `bool` | `true` if `AWSTemplateFormatVersion` exists or `Resources` is a mapping whose entries have string `Type` |
| `HasTransform` | `bool` | `true` if top-level `Transform` is declared |
| `TransformNames` | `[]string` | Declared transform names (e.g., `AWS::Serverless-2016-10-31`, custom macros) |
| `Parameters` | `map[string]*yaml.Node` | Declared parameter `Default` nodes |
| `Mappings` | `map[string]map[string]map[string]*yaml.Node` | Top-level `Mappings` lookup table |
| `Conditions` | `map[string]*yaml.Node` | Top-level `Conditions` AST expressions |
| `Globals` | `map[string]*yaml.Node` | SAM `Globals` defaults (specifically `Globals.Function`) |
| `Resources` | `map[string]RawResource` | Logical ID -> `{Type, Condition, Properties *yaml.Node, Line int}` |

### 4. `EvalContext` (Isolated Per-File Stack Scope)

Constructed independently for each `TemplateDocument` (never shared across files, per Q4):

- `FilePath string`
- `MultiFile bool` (`true` when the request contains > 1 CloudFormation template file)
- `ParamOverrides map[string]string` (from `ParseOptions.parameters`)
- `Parameters map[string]*yaml.Node` (template defaults)
- `Mappings` and `Conditions` (memoized `map[string]CondResult` for cycle-safe condition evaluation)
- `ConditionStack map[string]bool` (cycle guard for self/mutually-recursive conditions)
- `RawResources map[string]RawResource` (used both to distinguish resource `Ref` from parameter `Ref` and for same-template cross-resource lookups)
- `Guards`: `Depth`, `AliasCount`, `NodeCount`

### 5. `EvalResult` & `CondResult` (Three-State Evaluation)

```text
EvalResult:
  - evalKind: evalResolved | evalUnknown | evalNoValue
  - Value:    concrete scalar/list/map value when evalResolved (including 0, false, ""); nil otherwise

  evalKind semantics:
  - evalResolved -> concrete scalar/list/map value (including 0, false, "")
  - evalUnknown  -> runtime or missing value; omit from attributes and record path in unknown_properties
  - evalNoValue  -> AWS::NoValue; omit enclosing map key or list element without marking unknown

CondResult:
  - condTrue     -> include resource
  - condFalse    -> omit resource and emit WARNING (code: "resource_skipped")
  - condUnknown  -> include resource and emit WARNING (code: "condition_unresolved")
```

### 6. `CrossRefIndex` (Same-Template Companion Resources)

Extracted within each template file from companion resources before dependent resource property translation:

| Field | Referenced CFN Type | Indexed Fields | Consumed By |
| --- | --- | --- | --- |
| `LaunchTemplate` | `AWS::EC2::LaunchTemplate` | `InstanceType` (from `LaunchTemplateData.InstanceType`) | `AWS::AutoScaling::AutoScalingGroup`, `AWS::EKS::Nodegroup` |
| `LaunchConfiguration` | `AWS::AutoScaling::LaunchConfiguration` | `InstanceType` | `AWS::AutoScaling::AutoScalingGroup` |
| `TaskDefinition` | `AWS::ECS::TaskDefinition` | `CPU`, `Memory`, `CPUArchitecture`, `OperatingSystemFamily`, `EphemeralStorageGiB` | `AWS::ECS::Service` |

### 7. `ResolvedResource` -> `pbc.ParsedResource`

| Field | Rules & Invariants |
| --- | --- |
| `SourceID` | Single-file request: `<LogicalID>`; multi-file request: `<path>:<LogicalID>`. Must be non-empty and response-unique. |
| `Resource.Provider` | Always `"aws"`. |
| `Resource.ResourceType` | Canonical Pulumi token from `cfnparse.CloudFormationMappings` (e.g., `"aws:ec2/instance:Instance"`). |
| `Resource.Sku` | Derived pricing SKU when applicable (`InstanceType`, `DBInstanceClass`, `VolumeType`, `CacheNodeType`, `MemorySize`, `BillingMode`, `Type`, `"cluster"`). |
| `Resource.Region` | `options.parameters["AWS::Region"]` when provided; required if any emitted resource is regional (non-global, non-zero-cost). |
| `Resource.Attributes` | `*structpb.Struct` holding translated pricing attributes; excludes `UserData`, inline Lambda code, IAM policy documents, and any `evalUnknown` / `evalNoValue` fields. Preserves `0`, `false`, `""`. Never emits `null` for unknown paths. Must stay <= `64 KiB` wire size. |
| `UnknownProperties` | Sorted, deduplicated dot-separated paths relative to `Attributes` (e.g., `instanceType`, `rootBlockDevice.volumeSize`, `architectures`). Paths containing literal dots or list indices collapse to their nearest valid ancestor property path. Every listed path MUST be absent from `Attributes`. |
| `Action` | Always `pbc.ParseAction_PARSE_ACTION_UNSPECIFIED` (`0`). |

### 8. `ParseWarning` Taxonomy

| Code | Severity | `source_id` Required? | Trigger |
| --- | --- | --- | --- |
| `resource_skipped` | `WARNING` (`2`) | Yes | Unsupported CFN/SAM resource type, or resource whose `Condition` evaluated to `false` |
| `condition_unresolved` | `WARNING` (`2`) | Yes | Resource included because its `Condition` evaluated to `condUnknown` |
| `nested_stack_skipped` | `WARNING` (`2`) | Yes | `AWS::CloudFormation::Stack` resource skipped (external nested stack not expanded offline) |
| `transform_unexpanded` | `WARNING` (`2`) | No | Template declares `Transform` (other than purely `AWS::Serverless-2016-10-31` when only mapped SAM types exist, or for non-SAM/macro transforms) |
| `empty_template` | `INFO` (`1`) | No | Valid template/directory yielded zero priceable resources without other errors |

## Determinism & Ordering Invariants

1. Directory traversal (`path` mode) sorts discovered paths lexically; content mode sorts `files` by `path` before evaluation while preserving original duplicate-path rejection.
2. Resources within each template file are processed in sorted `LogicalID` order.
3. `ResolvedResource.UnknownProperties` is sorted lexically and deduplicated.
4. `ParseResponse.Warnings` is sorted deterministically by `(SourceID, Code, Message)`.
5. `ParseResponse.ExpiresAt` is always `nil` (pure-input parsing has no time-varying external dependency).
