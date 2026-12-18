# Feature Specification: Extended-Support Policy Source

**Feature Branch**: `038-support-policy-source`

**Created**: 2026-12-17

**Status**: Draft

**Input**: GitHub issue #538. Serve an optional extended-support policy
rule through the finfocus-spec `PolicySourceService`. Off by default.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Fail a deploy check on extended support (Priority: P1)

A team running managed databases and EKS on AWS turns the rule on. When a
planned RDS, Aurora, ElastiCache, or EKS resource runs a version that is in
extended support, past it, or leaving standard support soon, the FinFocus
policy check reports a failure for that resource with the configured
severity. The extended-support fee gets a decision before it starts.

**Why this priority**: This is the reason for the feature. Without it the
fee is only visible as a recommendation that nobody acts on.

**Independent Test**: Enable the rule, send resources with known versions
at fixed dates, and check each outcome and message.

**Acceptance Scenarios**:

1. **Given** the rule set to `mandatory`, **When** an RDS PostgreSQL 11
   instance is evaluated after its standard support ended, **Then** the
   rule fails with mandatory severity and the message names the product,
   version, phase, and the date standard support ended.
2. **Given** the rule set to `advisory`, **When** an EKS cluster's standard
   support ends within the horizon, **Then** the rule fails with advisory
   severity and the message names the deadline.
3. **Given** the rule on, **When** a version is in standard support past the
   horizon, **Then** the rule passes.
4. **Given** the rule on, **When** a version is past end of life, **Then**
   the rule fails.

### User Story 2 - Nothing changes until a team opts in (Priority: P1)

Current users who do not set the option see no difference: the plugin does
not advertise or serve a policy source, and every existing response is the
same.

**Why this priority**: The rule can fail deploys. Turning it on must be a
deliberate choice.

**Independent Test**: Start each binary with the option unset and with
`off`, and compare capabilities and responses with the previous release.

**Acceptance Scenarios**:

1. **Given** the option unset or `off`, **When** the host asks for plugin
   information, **Then** the capability list has no policy source entry.
2. **Given** the option unset or `off`, **When** the host calls the policy
   evaluation, **Then** the call is reported as not implemented.
3. **Given** an invalid option value, **When** a binary starts, **Then** it
   exits with a message that names the option.

### User Story 3 - Never pass what could not be checked (Priority: P2)

During a preview, the version may not be known yet. The rule must not
report a pass for such a resource.

**Why this priority**: A false pass would hide exactly the resources the
rule exists to catch.

**Independent Test**: Send resources whose version or engine is missing,
unknown at preview, unparseable, or not in the support calendar, and check
that no outcome is reported.

**Acceptance Scenarios**:

1. **Given** the rule on, **When** a resource's version is unknown at
   preview, **Then** the result is unknown (no evaluation, no error).
2. **Given** the rule on, **When** an RDS or ElastiCache resource names no
   engine, **Then** the result is unknown.

### User Story 4 - Same answers through the router (Priority: P2)

FinFocus installs the multi-region router by default. With the option on,
the router answers the policy evaluation itself, with the same outcomes as
a region binary, without starting a region binary.

**Why this priority**: Without it, the default install cannot use the rule.

**Independent Test**: Evaluate the same batch through the router and a
region binary and compare results.

**Acceptance Scenarios**:

1. **Given** the router with the option on, **When** a batch is evaluated,
   **Then** results match the region binary and no region binary starts.

### Edge Cases

- A resource of another cloud provider: not applicable.
- An AWS type the rule does not cover (EC2, S3, EKS node groups): not
  applicable.
- An engine without AWS extended support (Oracle, SQL Server, Memcached,
  Valkey): not applicable.
- A resource with no region: evaluated, because support dates do not vary
  by region.
- A standard support deadline exactly at the horizon: fails (the same
  boundary the upgrade recommendations use).
- An empty batch, more than 100 resources, or a resource with no provider
  or type: rejected as an invalid request.
- An explicit pricing override (`support_type`) or an EKS upgrade policy:
  ignored by the rule, which judges the version only.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The option `FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY` MUST
  accept `off`, `advisory`, and `mandatory`, case-insensitively, and default
  to `off`.
- **FR-002**: An invalid value MUST stop the binary at startup with a
  message that names the option and the valid values.
- **FR-003**: With `off`, the region binary and the router MUST NOT
  advertise or serve the policy source, and all other responses MUST be
  unchanged.
- **FR-004**: With `advisory` or `mandatory`, both binaries MUST advertise
  and serve the policy source. Both binaries MUST list the option in their
  advertised settings.
- **FR-005**: The plugin MUST evaluate one rule, `aws-extended-support`,
  for RDS MySQL and PostgreSQL instances, Aurora MySQL and PostgreSQL
  clusters and cluster instances, ElastiCache Redis OSS clusters, and EKS
  clusters.
- **FR-006**: The rule MUST fail, with the configured severity, when the
  version is in extended support, past end of life, or in standard support
  that ends on or before the evaluation time plus the horizon.
- **FR-007**: The rule MUST pass when the version is in standard support
  that ends after the evaluation time plus the horizon.
- **FR-008**: The rule MUST report not applicable for every other resource
  type, every other provider, and engines without AWS extended support.
- **FR-009**: The rule MUST report no result when the engine or version is
  absent, unknown at preview, unparseable, or not in the support calendar.
- **FR-010**: The horizon MUST be the existing
  `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` setting (default 90 days), with
  the same boundary as the version upgrade recommendations.
- **FR-011**: Phases MUST come from the embedded support calendar that the
  cost estimates already use. No second phase calculation.
- **FR-012**: Each message MUST name the product, version, phase, and the
  relevant date.
- **FR-013**: The router MUST evaluate in its own process and MUST NOT
  start or download a region binary for this call.
- **FR-014**: Results MUST be one per resource, in request order, and MUST
  pass the finfocus-spec policy-source conformance suite.

### Key Entities

- **Policy rule** `aws-extended-support`: one rule, one outcome per
  resource.
- **Severity**: advisory or mandatory, set by the option, used on failure.
- **Support phase**: standard, extended, or end of life, from the embedded
  support calendar.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: With the option off, the capability list and every existing
  test result are identical to the previous release.
- **SC-002**: Every phase boundary (standard end, billing start, end of
  life) and the horizon boundary has a test that fixes its outcome.
- **SC-003**: No test case with an unknown, missing, or unrecognized
  version or engine produces a pass.
- **SC-004**: Both binaries pass the policy-source conformance suite.
- **SC-005**: A batch of 100 resources is answered by the router without
  starting any region binary.

## Assumptions

- AWS support dates are the same in every region, so the region binary
  evaluates resources of any region.
- A missing engine is treated as unknown, not as the cost estimate's
  default engine, so a default never decides a compliance outcome.
- Exemptions, other rules, and AKS or GKE lifecycles are out of scope.
- The router links the plugin's evaluation code (owner decision,
  2026-12-17). The rule needs no pricing data.
