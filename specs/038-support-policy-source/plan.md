# Implementation Plan: Extended-Support Policy Source

**Branch**: `038-support-policy-source` | **Date**: 2026-12-17 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/038-support-policy-source/spec.md`

## Summary

Serve one optional policy rule, `aws-extended-support`, through the
finfocus-spec `PolicySourceService` (v0.8.1+, pinned at v0.8.3). A pure
evaluator in `internal/plugin` reads each descriptor's engine and version,
looks up the phase in the embedded support calendar from #512
(`newSupportQuote`, `rdsSupportQuote`), and maps the phase and the shared
upgrade horizon to PASS, FAIL, NOT_APPLICABLE, or no result. Both binaries
call that evaluator in-process. Each `main.go` serves a wrapper that adds
`EvaluatePolicies` only when `FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY` is
`advisory` or `mandatory`, because the SDK registers the service whenever
the served value has the method.

## Technical Context

**Language/Version**: Go 1.27

**Primary Dependencies**: finfocus-spec v0.8.3 (`pluginsdk`,
`sdk/go/testing` conformance), zerolog

**Storage**: N/A (embedded support calendar CSV)

**Testing**: `go test`, table tests with a fixed clock,
`plugintesting.RunPolicySourceConformance`

**Target Platform**: Region binaries and the multi-region router

**Project Type**: gRPC plugin

**Performance Goals**: A 100-resource batch answers in well under 100 ms;
calendar lookups are map reads

**Constraints**: Air-gapped, stateless; router launches no child for this
RPC; off by default with no observable change

**Scale/Scope**: One rule, four resource families, two binaries

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
| --- | --- | --- |
| I. Simplicity | Pass | One rule, one pure evaluator, two thin wrappers. Reuses calendar and horizon. |
| II. Testing | Pass | Table tests at every phase and horizon boundary; SDK conformance suite. |
| III. Protocol | Pass | Proto types only; SDK request validator; stderr logging; no stdout. |
| IV. Performance | Pass | No pricing lookups; calendar parsed once (`sync.OnceValue`). |
| Air-gapped / stateless (CONTEXT.md) | Pass | No network, no persisted state. |

Post-design re-check: pass. The router importing `internal/plugin` is an
owner decision (2026-12-17), recorded under Complexity Tracking.

## Project Structure

### Documentation (this feature)

```text
specs/038-support-policy-source/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/policy-rule.md
└── tasks.md
```

### Source Code (repository root)

```text
internal/pluginsettings/
  settings.go            # SupportPolicyEnv, ENUM setting, ParseSupportPolicy
  settings_test.go
internal/plugin/
  support_policy.go      # EvaluateSupportPolicies, SupportPolicySource wrapper
  support_policy_test.go # outcome table, boundaries, conformance, off/on
  recommendations_support.go  # shared horizon helper, exported horizon reader
internal/router/
  policy.go              # router PolicySource wrapper (in-process)
  policy_test.go
cmd/finfocus-plugin-aws-public/main.go         # parse setting, wrap when on
cmd/finfocus-plugin-aws-public-router/main.go  # parse setting, wrap when on
README.md, CLAUDE.md, ROADMAP.md
```

**Structure Decision**: Single Go module, existing packages. No new
package: the evaluator lives beside the calendar it reads.

## Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
| --- | --- | --- |
| Router imports `internal/plugin` (links pricing and carbon packages, about 0.2 MB, no pricing data) | Core installs the router; the rule must be served there without a child | Extracting type classification into a pricing-free package is a large refactor; forwarding to children launches or downloads region binaries and cannot answer regionless resources |
