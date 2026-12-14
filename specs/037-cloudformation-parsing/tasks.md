---

description: "Task list for CloudFormation template parsing implementation"
---

# Tasks: CloudFormation Template Parsing

**Input**: Design documents from `/specs/037-cloudformation-parsing/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md), [contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Test tasks are included per User Story and `quickstart.md` verification requirements (unit tests, SDK conformance tests, adversarial safety tests, and end-to-end CFN fixture-to-pricing parity tests).

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., `US1`, `US2`, `US3`, `US4`, `US5`)
- Include exact file paths in descriptions

## Path Conventions

- **Standalone Parser**: `pkg/cfnparse/` (exported, zero `internal/*` imports)
- **Plugin Integration**: `pkg/typeregistry/`, `internal/plugin/`, `internal/router/`, `cmd/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Dependency alignment and directory scaffolding

- [X] T001 Promote `go.yaml.in/yaml/v3` from indirect to direct dependency in `go.mod` and verify zero new external modules are added via `go mod tidy`
- [X] T002 [P] Scaffold `pkg/cfnparse/` package directory and `internal/plugin/testdata/cfn/` fixture directory per `specs/037-cloudformation-parsing/plan.md`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared configuration, options, diagnostics, AST loader, and resource type registry that MUST complete before user story implementation

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T003 [P] Define parser limits, AST safety bounds, and discovery metadata helper `ParseMetadata()` in `pkg/cfnparse/limits.go`, citing `specs/037-cloudformation-parsing/data-model.md` (`ParseConfig.Format`, `ParseConfig.InputModes`, `ParseConfig.MaxInputBytes`, `ParseConfig.MaxNestingDepth`, `ParseConfig.MaxExpandedNodes`, `ParseConfig.MaxAliasExpansions`)
- [X] T004 [P] Implement strict options allowlist parser in `pkg/cfnparse/options.go` per `specs/037-cloudformation-parsing/contracts/cost-parse-cfn.md`, citing `specs/037-cloudformation-parsing/data-model.md` (`ParseOptions.parameters`)
- [X] T005 [P] Implement structured warning constants and builders in `pkg/cfnparse/warnings.go`, citing `specs/037-cloudformation-parsing/data-model.md` (`ParseWarning.Code`, `ParseWarning.Severity`, `ParseWarning.source_id`)
- [X] T006 Implement YAML/JSON `yaml.Node` AST loader with `<path>:<line>` syntax errors, alias-expansion/depth guards, and CloudFormation marker detection in `pkg/cfnparse/loader.go`, citing `specs/037-cloudformation-parsing/data-model.md` (`TemplateDocument.Path`, `TemplateDocument.RawBytes`, `TemplateDocument.Root`, `TemplateDocument.HasCFNMarker`, `TemplateDocument.HasTransform`, `TemplateDocument.TransformNames`, `TemplateDocument.Parameters`, `TemplateDocument.Mappings`, `TemplateDocument.Conditions`, `TemplateDocument.Globals`, `TemplateDocument.Resources`, `ParseConfig.MaxNestingDepth`, `ParseConfig.MaxExpandedNodes`, `ParseConfig.MaxAliasExpansions`)
- [X] T007 Export canonical `CloudFormationMappings` (18 billable CFN types, 2 SAM shorthands, and 25 zero-cost CFN types) and regional-service classification in `pkg/cfnparse/mappings.go` per `specs/037-cloudformation-parsing/contracts/cfn-resource-mappings.md`
- [X] T008 Register `cfnparse.CloudFormationMappings` under `pbc.SourceFormat_SOURCE_FORMAT_CLOUDFORMATION` in `pkg/typeregistry/typeregistry.go`

**Checkpoint**: Foundation ready - user story implementation can now begin in parallel

---

## Phase 3: User Story 1 - Parse Declared CloudFormation Templates into Priceable Resources (Priority: P1) 🎯 MVP

**Goal**: Parse declared YAML and JSON CloudFormation templates into canonical `ResourceDescriptor` entries for all supported billable, SAM shorthand, and zero-cost AWS resources, offline and without calculating prices.

**Independent Test**: Submit YAML and JSON CloudFormation templates containing supported compute, storage, database, networking, serverless, container, SAM shorthand, and zero-cost resources to `pkg/cfnparse.Parse()`, verifying each emitted resource's canonical `resource_type`, unique `source_id`, translated `attributes`/`sku`, excluded non-pricing blobs, and `AWS::Region` validation.

### Tests for User Story 1

- [X] T009 [P] [US1] Write unit tests for YAML/JSON parsing, all billable/zero-cost/SAM resource mappings, `Globals.Function` defaults, excluded non-pricing blobs, and required `AWS::Region` validation in `pkg/cfnparse/parser_test.go`

### Implementation for User Story 1

- [X] T010 [P] [US1] Implement billable compute, container, and SAM function property translators (`AWS::EC2::Instance` with `BlockDeviceMappings` root EBS, `AWS::AutoScaling::AutoScalingGroup`, `AWS::Lambda::Function`, `AWS::Serverless::Function` with `Globals.Function`, `AWS::EKS::Cluster`, `AWS::EKS::Nodegroup`, `AWS::ECS::Service`) in `pkg/cfnparse/mapper_compute.go` per `specs/037-cloudformation-parsing/contracts/cfn-resource-mappings.md`, citing `specs/037-cloudformation-parsing/data-model.md` (`ResolvedResource.Resource.Provider`, `ResolvedResource.Resource.ResourceType`, `ResolvedResource.Resource.Sku`, `ResolvedResource.Resource.Attributes`, `ResolvedResource.Action`)
- [X] T011 [P] [US1] Implement billable storage, database, networking, observability, SAM table, and 25 zero-cost resource translators in `pkg/cfnparse/mapper.go` per `specs/037-cloudformation-parsing/contracts/cfn-resource-mappings.md`, excluding non-pricing blobs (`UserData`, `Code.ZipFile`, `InlineCode`, IAM policy documents) and citing `specs/037-cloudformation-parsing/data-model.md` (`ResolvedResource.Resource.Attributes`, `ResolvedResource.Resource.Sku`, `ResolvedResource.Resource.Region`)
- [X] T012 [US1] Implement `Parse(ctx, req)` entrypoint in `pkg/cfnparse/parser.go` handling `pluginsdk.ValidateParseRequest`, `content`-mode per-file parsing, `<LogicalID>` vs. `<path>:<LogicalID>` `SourceID` generation, post-filter required `AWS::Region` validation for billable regional resources, deterministic resource/warning sorting, unset `ExpiresAt`, and `pluginsdk.ValidateParseResponse`, citing `specs/037-cloudformation-parsing/data-model.md` (`ResolvedResource.SourceID`, `ResolvedResource.Resource.Region`, `ResolvedResource.Action`, `ParseResponse.Warnings`, `ParseResponse.ExpiresAt`)
- [X] T013 [US1] Verify US1 tests pass (`go test -v ./pkg/cfnparse -run TestParse`) in `pkg/cfnparse/parser_test.go`

**Checkpoint**: User Story 1 (MVP) is functional and independently testable for declared templates

---

## Phase 4: User Story 2 - Evaluate Template Parameters, Mappings, Conditions, and Intrinsics (Priority: P1)

**Goal**: Statically evaluate `Parameters`, `Mappings`, `Conditions`, pseudo-parameters (`AWS::Region`, `AWS::NoValue`), and short/long-form intrinsics per isolated template file while omitting and reporting runtime-only properties in `unknown_properties` and preserving `0`, `false`, and `""`.

**Independent Test**: Submit templates exercising parameter overrides/defaults, `Mappings`, `Conditions` (true, false, indeterminate, cyclic), `AWS::NoValue`, short-form `!Tag` and long-form intrinsics, and runtime intrinsics (`Fn::GetAtt`, `Fn::ImportValue`, resource `Ref`, SSM/Secrets dynamic references), verifying evaluated values, omitted false conditions (`resource_skipped`), included indeterminate conditions (`condition_unresolved`), preserved `0`/`false`/`""`, and absent `unknown_properties` paths.

### Tests for User Story 2

- [X] T014 [P] [US2] Write unit tests for `Parameters`, `Mappings`, `Conditions` (`true`/`false`/`unknown`/cycle), `AWS::NoValue`, short-form `!Tag` & long-form intrinsics, preserved `0`/`false`/`""`, and `unknown_properties` in `pkg/cfnparse/eval_test.go`

### Implementation for User Story 2

- [X] T015 [P] [US2] Implement 3-state static expression evaluator (`evalResolved`, `evalUnknown`, `evalNoValue`) and YAML short-form `!Tag` normalizer in `pkg/cfnparse/eval.go`, citing `specs/037-cloudformation-parsing/data-model.md` (`EvalContext.FilePath`, `EvalContext.MultiFile`, `EvalContext.ParamOverrides`, `EvalContext.Parameters`, `EvalContext.Mappings`, `EvalContext.RawResources`, `EvalContext.Guards`, `EvalResult.evalKind`, `EvalResult.Value`)
- [X] T016 [P] [US2] Implement 3-state `Conditions` evaluator (`condTrue`, `condFalse`, `condUnknown`) with cycle detection for `Fn::Equals`, `Fn::And`, `Fn::Or`, `Fn::Not`, and `Fn::If` in `pkg/cfnparse/conditions.go`, citing `specs/037-cloudformation-parsing/data-model.md` (`EvalContext.Conditions`, `EvalContext.ConditionStack`, `CondResult`)
- [X] T017 [US2] Integrate static evaluator, 3-state condition filtering (`condFalse` -> `resource_skipped`, `condUnknown` -> `condition_unresolved`), and absent-attribute `unknown_properties` tracking into `pkg/cfnparse/mapper.go`, `pkg/cfnparse/mapper_compute.go`, and `pkg/cfnparse/parser.go`, citing `specs/037-cloudformation-parsing/data-model.md` (`ResolvedResource.UnknownProperties`, `ResolvedResource.Resource.Attributes`, `ParseWarning.Code`, `ParseWarning.source_id`)
- [X] T018 [US2] Verify US2 evaluator and condition tests pass (`go test -v ./pkg/cfnparse -run "TestEval|TestCondition"`) in `pkg/cfnparse/eval_test.go`

**Checkpoint**: User Stories 1 and 2 work together to evaluate realistic parameterized CloudFormation templates

---

## Phase 5: User Story 3 - Resolve Same-Template Cross-Resource Pricing References (Priority: P2)

**Goal**: Resolve same-template companion sizing references for ASGs referencing Launch Templates/Configurations, ECS Services referencing Task Definitions, and EKS Nodegroups referencing Launch Templates, isolated strictly per template file.

**Independent Test**: Submit single-file and multi-file templates pairing ASG + LaunchTemplate/LaunchConfiguration, ECS Service + TaskDefinition, and EKS Nodegroup + LaunchTemplate, verifying dependent resources receive referenced sizing attributes without leaking references across files.

### Tests for User Story 3

- [X] T019 [P] [US3] Write unit tests for same-template ASG/LaunchTemplate/LaunchConfiguration, ECS Service/TaskDefinition, EKS Nodegroup/LaunchTemplate resolution, and per-file stack isolation in `pkg/cfnparse/crossref_test.go`

### Implementation for User Story 3

- [X] T020 [US3] Implement per-file `CrossRefIndex` builder extracting `LaunchTemplate`, `LaunchConfiguration`, and `TaskDefinition` sizing specs from evaluated template resources in `pkg/cfnparse/crossref.go`, citing `specs/037-cloudformation-parsing/data-model.md` (`CrossRefIndex.LaunchTemplate`, `CrossRefIndex.LaunchConfiguration`, `CrossRefIndex.TaskDefinition`)
- [X] T021 [US3] Wire `CrossRefIndex` lookups into `AWS::AutoScaling::AutoScalingGroup`, `AWS::ECS::Service`, and `AWS::EKS::Nodegroup` translators in `pkg/cfnparse/mapper_compute.go` and `pkg/cfnparse/parser.go` per `specs/037-cloudformation-parsing/contracts/cfn-resource-mappings.md`
- [X] T022 [US3] Verify US3 cross-resource tests pass (`go test -v ./pkg/cfnparse -run TestCrossRef`) in `pkg/cfnparse/crossref_test.go`

**Checkpoint**: Composite compute and container workloads resolve complete sizing attributes within each template

---

## Phase 6: User Story 4 - Enforce Untrusted Input Safety and Emit Partial Results with Diagnostics (Priority: P2)

**Goal**: Support root-confined `path` mode with CFN marker filtering and enforce all untrusted input guards (path traversal, escaping symlinks, non-regular files, YAML bombs, 1 MiB byte cap, strict options, `<path>:<line>` errors) while returning partial results and structured warnings.

**Independent Test**: Run adversarial test cases (malformed YAML/JSON, traversal, escaping symlinks, FIFOs, YAML alias bombs, >1 MiB inputs, unknown options, conflicting modes) and mixed templates (supported + unsupported + SAM + nested stack + Transform + unrelated repo files), verifying clean rejections and accurate partial results/warnings.

### Tests for User Story 4

- [X] T023 [P] [US4] Write adversarial safety, `path`-mode marker filtering, and partial-result diagnostic unit tests in `pkg/cfnparse/safety_test.go`

### Implementation for User Story 4

- [X] T024 [P] [US4] Implement Unix non-blocking regular-file open helper (`//go:build !windows` with `os.O_RDONLY|syscall.O_NONBLOCK`) in `pkg/cfnparse/open_unix.go`
- [X] T025 [P] [US4] Implement Windows regular-file open helper (`//go:build windows` with `os.O_RDONLY`) in `pkg/cfnparse/open_windows.go`
- [X] T026 [US4] Implement root-confined lexical directory reader (`os.OpenRoot`, `.yaml`/`.yml`/`.json`/`.template` scan, CFN marker filtering ignoring unrelated files while counting raw bytes read, escaping symlink and non-regular file rejection, `io.LimitReader`, cumulative byte cap) in `pkg/cfnparse/rootread.go` and wire `root_path` handling in `pkg/cfnparse/parser.go`, citing `specs/037-cloudformation-parsing/data-model.md` (`ParseConfig.MaxInputBytes`, `TemplateDocument.HasCFNMarker`, `TemplateDocument.RawBytes`)
- [X] T027 [US4] Complete partial-result diagnostic emission (`resource_skipped`, `nested_stack_skipped`, `transform_unexpanded`, `empty_template`) in `pkg/cfnparse/parser.go`, citing `specs/037-cloudformation-parsing/data-model.md` (`ParseWarning.Code`, `ParseWarning.Severity`, `ParseWarning.source_id`)
- [X] T028 [US4] Verify US4 safety, `path`-mode, and partial-result tests pass (`go test -v ./pkg/cfnparse -run "TestSafety|TestPartial|TestPathMode"`) in `pkg/cfnparse/safety_test.go`

**Checkpoint**: Untrusted `content` and `path` inputs are safely bounded and mixed templates return structured partial diagnostics

---

## Phase 7: User Story 5 - Consistent Discovery and Deterministic Output Across Deployment Modes (Priority: P3)

**Goal**: Wire `pkg/cfnparse` into both regional plugin binaries (`AWSPublicPlugin`) and the multi-region router (`router.Plugin`) with identical discovery metadata, SDK conformance, standalone type resolution parity, and end-to-end fixture-to-pricing verification.

**Independent Test**: Run `plugintesting.RunCostParseConformance` against both `AWSPublicPlugin` and `router.Plugin`, verify `SOURCE_FORMAT_CLOUDFORMATION` resolution in `pkg/typeregistry`, and execute `TestCFNFixtures` parsing fixtures through `Parse()` into `GetProjectedCost()`.

### Implementation & Tests for User Story 5

- [X] T029 [P] [US5] Implement `AWSPublicPlugin.Parse` (`pluginsdk.CostParseProvider` with compile-time assertion and zerolog trace logging omitting attributes) in `internal/plugin/parse.go`, and advertise `PLUGIN_CAPABILITY_COST_PARSE` plus `cfnparse.ParseMetadata()` in `internal/plugin/plugin.go` and `cmd/finfocus-plugin-aws-public/main.go` per `specs/037-cloudformation-parsing/contracts/cost-parse-cfn.md`
- [X] T030 [P] [US5] Implement `router.Plugin.Parse` directly in-process (no child binary launch) in `internal/router/parse.go`, and advertise `PLUGIN_CAPABILITY_COST_PARSE` plus `cfnparse.ParseMetadata()` in `internal/router/router.go` and `cmd/finfocus-plugin-aws-public-router/main.go` per `specs/037-cloudformation-parsing/contracts/cost-parse-cfn.md`
- [X] T031 [P] [US5] Add `SOURCE_FORMAT_CLOUDFORMATION` type-resolution tests covering standard AWS and SAM types in `pkg/typeregistry/typeregistry_test.go`
- [X] T032 [P] [US5] Add SDK `plugintesting.RunCostParseConformance` and regional plugin `Parse` tests in `internal/plugin/parse_test.go`
- [X] T033 [P] [US5] Add SDK `plugintesting.RunCostParseConformance` (verifying direct handling without spawning child binaries) and router `Parse` tests in `internal/router/parse_test.go`
- [X] T034 [P] [US5] Create YAML/JSON CloudFormation and SAM fixtures covering every entry in `cfnparse.CloudFormationMappings` under `internal/plugin/testdata/cfn/`
- [X] T035 [US5] Implement end-to-end CFN fixture-to-pricing parity test (`TestCFNFixtures` and `TestCFNMappingsHaveFixtures`) parsing every fixture via `Parse()` and asserting `GetProjectedCost()` routes to the expected estimator in `internal/plugin/cfn_fixture_test.go`
- [X] T036 [US5] Verify all US5 conformance, type-registry, and fixture tests pass (`go test -v ./pkg/typeregistry/... ./internal/plugin -run "TestCostParse|TestCFN" && go test -v ./internal/router -run "TestCostParse|TestResolveResourceTypes"`)

**Checkpoint**: Both single-region and multi-region deployments advertise, resolve, parse, and price CloudFormation resources identically and deterministically

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Performance benchmarking, documentation, architectural boundary checks, and final validation

- [X] T037 [P] Add benchmark verifying 50-resource / <100 KB templates parse in <100 ms (`SC-004`) in `pkg/cfnparse/parser_bench_test.go`
- [X] T038 [P] Document `pkg/cfnparse`, `CostParseService` (`format: "cfn"`), and `SOURCE_FORMAT_CLOUDFORMATION` in `CLAUDE.md` and `README.md`
- [X] T039 Verify zero `internal/*` imports inside `pkg/cfnparse` (`go list -f '{{.Imports}}' ./pkg/cfnparse`) and verify cross-platform compilation (`GOOS=windows GOARCH=amd64 go build ./cmd/finfocus-plugin-aws-public ./cmd/finfocus-plugin-aws-public-router`)
- [X] T040 Run `make lint`, `make test`, `markdownlint-cli2`, and validate end-to-end scenarios in `specs/037-cloudformation-parsing/quickstart.md`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately (`T001`–`T002`)
- **Foundational (Phase 2)**: Depends on Setup (`T001`–`T002`) — BLOCKS all user stories (`T003`–`T008`)
- **US1 (Phase 3, P1 🎯 MVP)**: Depends on Foundational (`T003`–`T008`)
- **US2 (Phase 4, P1)**: Depends on US1 (`T010`–`T012`) to wire evaluation into resource property mappers and `Parse()`
- **US3 (Phase 5, P2)**: Depends on US2 (`T015`–`T017`) so cross-referenced companion resources evaluate parameters/conditions first
- **US4 (Phase 6, P2)**: Depends on Foundational (`T003`–`T006`) and US1 `Parse()` (`T012`); can run in parallel with US3
- **US5 (Phase 7, P3)**: Integration wiring (`T029`–`T033`) can begin once US1 (`T012`) and `T008` are ready; final conformance & full fixture parity (`T034`–`T036`) run after US2–US4 complete
- **Polish (Phase 8)**: Depends on all desired user stories (`T009`–`T036`) being complete

### User Story Dependencies

- **User Story 1 (P1)**: Independent MVP slice delivering declared YAML/JSON resource parsing
- **User Story 2 (P1)**: Extends US1 with static parameters, mappings, conditions, intrinsics, and `unknown_properties`
- **User Story 3 (P2)**: Extends US2 with per-file companion resource sizing lookups
- **User Story 4 (P2)**: Adds `path` mode, root containment, and full partial-result diagnostics (parallelizable with US3)
- **User Story 5 (P3)**: Exposes `pkg/cfnparse` across regional plugin, multi-region router, `ResolveResourceTypes`, and E2E pricing fixtures

### Within Each User Story

- Unit/conformance test tasks (`[P]`) are authored first and verified after story implementation completes
- Pure helpers and models (`limits`, `options`, `warnings`, `mappings`, `open_*`) before orchestrators (`loader`, `parser`, `rootread`)
- Core `pkg/cfnparse` features before `internal/plugin` and `internal/router` wiring

### Parallel Opportunities

- **Phase 2**: `T003`, `T004`, `T005` can run in parallel; `T006` and `T007` can proceed right after
- **Phase 3 (US1)**: `T009`, `T010`, `T011` can all run in parallel
- **Phase 4 (US2)**: `T014`, `T015`, `T016` can all run in parallel
- **Phase 6 (US4)**: `T023`, `T024`, `T025` can all run in parallel; US4 overall can run alongside US3
- **Phase 7 (US5)**: `T029`, `T030`, `T031`, `T032`, `T033`, `T034` touch separate files and can run in parallel

---

## Parallel Examples

### Parallel Example: User Story 1

```bash
# Launch US1 test suite and both property translator files together:
Task: "T009 [P] [US1] Write unit tests ... in pkg/cfnparse/parser_test.go"
Task: "T010 [P] [US1] Implement billable compute, container, and SAM function translators in pkg/cfnparse/mapper_compute.go"
Task: "T011 [P] [US1] Implement storage, database, networking, SAM table, and zero-cost translators in pkg/cfnparse/mapper.go"
```

### Parallel Example: User Story 2

```bash
# Launch US2 unit tests, 3-state expression evaluator, and conditions evaluator together:
Task: "T014 [P] [US2] Write unit tests ... in pkg/cfnparse/eval_test.go"
Task: "T015 [P] [US2] Implement 3-state static expression evaluator in pkg/cfnparse/eval.go"
Task: "T016 [P] [US2] Implement 3-state Conditions evaluator in pkg/cfnparse/conditions.go"
```

### Parallel Example: User Story 5

```bash
# Wire regional plugin, router, type-registry tests, conformance tests, and CFN fixtures in parallel:
Task: "T029 [P] [US5] Implement AWSPublicPlugin.Parse and metadata in internal/plugin/"
Task: "T030 [P] [US5] Implement router.Plugin.Parse and metadata in internal/router/"
Task: "T031 [P] [US5] Add SOURCE_FORMAT_CLOUDFORMATION tests in pkg/typeregistry/typeregistry_test.go"
Task: "T032 [P] [US5] Add plugin RunCostParseConformance tests in internal/plugin/parse_test.go"
Task: "T033 [P] [US5] Add router RunCostParseConformance tests in internal/router/parse_test.go"
Task: "T034 [P] [US5] Create YAML/JSON fixtures in internal/plugin/testdata/cfn/"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (`T001`–`T002`)
2. Complete Phase 2: Foundational (`T003`–`T008`)
3. Complete Phase 3: User Story 1 (`T009`–`T013`)
4. **STOP and VALIDATE**: Run `go test -v ./pkg/cfnparse -run TestParse` to validate declared CloudFormation/SAM extraction independently

### Incremental Delivery

1. Setup + Foundational → `pkg/cfnparse` AST loader, limits, options, warnings, and type registry ready
2. Add US1 (`T009`–`T013`) → Declared YAML/JSON CloudFormation parsing MVP
3. Add US2 (`T014`–`T018`) → Parameters, Mappings, Conditions, short/long intrinsics, and `unknown_properties`
4. Add US3 (`T019`–`T022`) & US4 (`T023`–`T028`) in parallel → Same-template cross-resource references + root-confined `path` mode & full untrusted safety
5. Add US5 (`T029`–`T036`) → Regional binary + multi-region router `CostParseService`, SDK conformance, and E2E pricing parity
6. Polish (`T037`–`T040`) → Benchmarks, docs, Windows cross-compile, `make lint && make test`

### Parallel Team Strategy

With multiple developers:

1. Complete Phase 1 + Phase 2 together (`T001`–`T008`)
2. Complete US1 (`T009`–`T013`) and US2 (`T014`–`T018`) sequentially for the core evaluator
3. Split into parallel streams:
   - Developer A: US3 cross-resource references (`T019`–`T022`)
   - Developer B: US4 `path` mode & adversarial safety (`T023`–`T028`)
   - Developer C: US5 plugin/router wiring & fixtures (`T029`–`T034`)
4. Converge on `T035`–`T040` for full E2E parity, lint, and cross-platform validation

---

## Notes

- `[P]` tasks operate on separate files with no unmet dependencies
- `[US#]` labels map every story task to its user story in `spec.md`
- `pkg/cfnparse` MUST NOT import any `internal/*` package (`T039` enforces this)
- Every constrained entity field in `data-model.md` is cited explicitly in the implementing tasks above
- Do not run git commit/stage commands automatically; leave changes ready for manual review and commit
