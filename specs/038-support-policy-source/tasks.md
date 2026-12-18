# Tasks: Extended-Support Policy Source

**Input**: Design documents from `specs/038-support-policy-source/`

**Tests**: Required (pick-issue TDD rule): each story writes failing tests
first.

## Phase 1: Setup

- [x] T001 Bump finfocus-spec to v0.8.3 in go.mod and go.sum; build and run `make test`

## Phase 2: Foundational

- [x] T002 Write failing tests for `ParseSupportPolicy` (unset, `off`, `advisory`, `mandatory`, case and spaces, invalid with an error naming the variable and the valid values) and add `FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY` to `TestSettingsEnvNames` in internal/pluginsettings/settings_test.go
- [x] T003 Add `SupportPolicyEnv`, the ENUM setting in `shared()`, and `ParseSupportPolicy` returning a `pbc.PolicySeverity` in internal/pluginsettings/settings.go
- [x] T004 Extract the horizon boundary into `withinSupportHorizon(end, at, days)` and use it in `supportUpgradeWindows`; export `SupportUpgradeHorizonDays(logger)` in internal/plugin/recommendations_support.go

## Phase 3: User Story 1 - Fail a deploy check on extended support (P1)

**Goal**: The pure evaluator answers PASS or FAIL for covered resources.

**Independent Test**: `go test ./internal/plugin -run SupportPolicy`

- [x] T005 [US1] Write failing table tests for `EvaluateSupportPolicies` at fixed dates covering RDS MySQL and PostgreSQL, Aurora cluster and cluster instance, ElastiCache Redis, and EKS: extended, grace period, end of life, standard within and beyond the horizon, the exact horizon and standard-end boundaries, message content, and severity in internal/plugin/support_policy_test.go
- [x] T006 [US1] Implement `SupportPolicyRuleID`, `EvaluateSupportPolicies`, and the per-resource outcome function using `pricingTags`, `rdsSupportQuote`, `newSupportQuote`, and `withinSupportHorizon` in internal/plugin/support_policy.go

## Phase 4: User Story 3 - Never pass what could not be checked (P2)

**Goal**: Unknown inputs give no result; uncovered inputs give NOT_APPLICABLE.

**Independent Test**: `go test ./internal/plugin -run SupportPolicy`

- [x] T007 [US3] Add failing cases for absent, Pulumi-unknown (tag and attribute), unparseable, and uncalendared versions; absent, unknown, and unrecognized engines; NOT_APPLICABLE for EC2, EKS node group, foreign provider, Oracle, SQL Server, MariaDB, Memcached, Valkey; aws-native Aurora cluster and ElastiCache tokens judged like their classic types; `support_type` and EKS `upgradePolicy` not changing the outcome; request validation errors; result order in internal/plugin/support_policy_test.go
- [x] T008 [US3] Handle those cases in internal/plugin/support_policy.go

## Phase 5: User Story 2 - Nothing changes until a team opts in (P1)

**Goal**: Region binary serves the rule only when enabled.

**Independent Test**: `go test ./internal/plugin -run SupportPolicySource`

- [x] T009 [US2] Write failing tests: `*AWSPublicPlugin` does not implement `pluginsdk.PolicySourceProvider` and its capabilities omit POLICY_SOURCE; `SupportPolicySource` adds it, answers with the configured severity, and passes `plugintesting.RunPolicySourceConformance` in internal/plugin/support_policy_test.go
- [x] T010 [US2] Implement `SupportPolicySource` (embeds `*AWSPublicPlugin`; `EvaluatePolicies` and `GetPluginInfo`) and `NewSupportPolicySource` in internal/plugin/support_policy.go
- [x] T011 [US2] Parse the setting in cmd/finfocus-plugin-aws-public/main.go, exit with a message naming the variable and the valid values on an invalid value, and serve the wrapper only when enabled

## Phase 6: User Story 4 - Same answers through the router (P2)

**Goal**: The router serves the rule in-process when enabled.

**Independent Test**: `go test ./internal/router -run Policy`

- [x] T012 [US4] Write failing tests: router without the wrapper omits POLICY_SOURCE and does not implement the provider; `router.PolicySource` advertises it, matches `plugin.EvaluateSupportPolicies` for a mixed batch, answers a 100-AWS-resource batch with an empty binary directory and no child launched, and passes `RunPolicySourceConformance` in internal/router/policy_test.go
- [x] T013 [US4] Implement `PolicySource` and `NewPolicySource` in internal/router/policy.go
- [x] T014 [US4] Parse the setting and the horizon in cmd/finfocus-plugin-aws-public-router/main.go, exit with a message naming the variable and the valid values on an invalid value, and serve the wrapper only when enabled

## Phase 7: Polish

- [x] T015 [P] Document the setting, rule, outcomes, and covered types in README.md
- [x] T016 [P] Add a policy-source section to CLAUDE.md and the interaction model line in CONTEXT.md
- [x] T017 [P] Move #538 to Completed Milestones (2026-Q4) in ROADMAP.md
- [x] T018 Start both binaries with the setting on and off; confirm the capability, the RPC, and no SDK inferred-capability warning
- [x] T019 Run `make lint`, `make test`, markdownlint, and `make lint-prose`

## Dependencies

- T002-T004 block every story.
- US1 (T005-T006) blocks US3, US2, and US4, which all use the evaluator.
- US2 and US4 are independent of each other.

## Parallel Example

- T015, T016, T017 touch different files and can run together.
- T009-T011 (region) and T012-T014 (router) can proceed in parallel after US3.

## Implementation Strategy

MVP is US1 plus US2: the region binary serves a correct rule behind the
setting. US3 hardens unknown inputs; US4 makes it reachable from the
default router install.
