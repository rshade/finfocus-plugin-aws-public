# Feature Specification: CloudFormation Template Parsing

**Feature Branch**: `037-cloudformation-parsing`

**Created**: 2026-12-09

**Status**: Draft

**Input**: User description: "Add CloudFormation template parsing to extract priceable AWS resources for cost estimation"

## Clarifications

### Session 2026-12-09

- Q: When parsing a local directory (`path` mode), how should the parser handle non-CloudFormation YAML and JSON files alongside templates? → A: Scan `.yaml`, `.yml`, `.json`, and `.template` files under the root, parse only files containing a CloudFormation marker (`AWSTemplateFormatVersion` or a `Resources` map with typed entries), and ignore unrelated files.
- Q: When a resource's `Condition` cannot be statically evaluated because it depends on a parameter with no default or caller override, should the parser include or skip that resource? → A: Include the resource in parsed output and emit a source-linked `WARNING` (`condition_unresolved`) noting that its condition could not be evaluated.
- Q: How should v1 handle AWS SAM (`Transform: AWS::Serverless-2016-10-31`) shorthand resources such as `AWS::Serverless::Function` and `AWS::Serverless::SimpleTable`? → A: Map directly priceable SAM shorthands (`AWS::Serverless::Function` to Lambda, `AWS::Serverless::SimpleTable` to DynamoDB) while warning-and-skipping other SAM types (`Api`, `HttpApi`, `StateMachine`, `LayerVersion`) and unexpanded transforms.
- Q: When multiple template files are submitted in one request, how should evaluation scope and source identifiers work across files? → A: Treat each template file as an independent stack (isolated parameters, mappings, conditions, and cross-resource references); use `<LogicalID>` for single-file requests and `<path>:<LogicalID>` for multi-file requests.
- Q: How should callers supply the target AWS region when a template does not hardcode one, and what should happen if no region is provided? → A: Require `AWS::Region` (via `parameters`) whenever a template contains regional resources, rejecting the parse request with a validation error if omitted.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Parse Declared CloudFormation Templates into Priceable Resources (Priority: P1)

A FinOps engineer or CI pipeline submits a declared AWS CloudFormation template (in YAML or JSON, as a single file or a set of template files) to extract normalized, priceable AWS resource definitions without requiring AWS credentials, network access, or live stack deployment. Every supported billable and zero-cost AWS resource in the template is returned with a unique source identifier, canonical AWS resource type, and pricing-relevant properties ready for cost estimation.

**Why this priority**: Converting raw CloudFormation templates into canonical priceable resources is the core capability of this feature; without it, CloudFormation users cannot obtain pre-deployment cost estimates.

**Independent Test**: Submit representative YAML and JSON CloudFormation templates containing supported compute, storage, database, networking, serverless, container, and zero-cost resources, and verify that each resource is extracted with the expected canonical resource type, unique source identifier, and pricing properties while no cost calculations or external calls occur.

**Acceptance Scenarios**:

1. **Given** a valid YAML or JSON CloudFormation template defining supported AWS resources (such as compute instances, block volumes, relational databases, tables, load balancers, serverless functions, container services, file systems, and zero-cost networking/IAM resources), **When** the template is parsed, **Then** each supported resource is emitted as a normalized resource definition with provider `aws`, its canonical resource type, a unique source identifier based on its Logical ID, and its pricing-relevant properties.
2. **Given** a CloudFormation template whose properties use CloudFormation naming and structure (for example, block device mappings for root volumes, database engine/class/storage/Multi-AZ settings, DynamoDB billing mode and throughput, ElastiCache node counts, load balancer type, or ECS task CPU/memory), **When** the template is parsed, **Then** those properties are translated into the canonical attribute shape and SKU expectations used by downstream cost estimation.
3. **Given** an air-gapped environment with no AWS credentials and no network connectivity, **When** a valid CloudFormation template is submitted for parsing, **Then** parsing succeeds offline and returns resource definitions with zero cost calculations performed.

---

### User Story 2 - Evaluate Template Parameters, Mappings, Conditions, and Intrinsics (Priority: P1)

A practitioner submits a realistic CloudFormation template that relies on `Parameters` (with defaults or caller-supplied overrides), `Mappings`, `Conditions`, pseudo-parameters, and CloudFormation intrinsic functions (in either YAML short-form tags such as `!Ref` and `!Sub` or JSON/YAML long-form syntax). The parser evaluates everything that is statically knowable from the template and caller options, excludes resources disabled by false conditions, and explicitly omits and reports any property that depends on runtime deployment values rather than guessing or substituting null.

**Why this priority**: Real-world CloudFormation templates rarely hardcode all instance types, regions, or sizes as plain literals; static evaluation of parameters, mappings, conditions, and intrinsics is essential for accurate extraction on production templates.

**Independent Test**: Submit templates exercising parameter overrides, parameter defaults, `Mappings`, `Conditions`, pseudo-parameters (`AWS::Region`, `AWS::NoValue`), statically resolvable intrinsics, and runtime intrinsics (`Fn::GetAtt`, `Fn::ImportValue`, resource-to-resource `Ref`, dynamic references), and verify resolved values, omitted false-condition resources, absent unresolved properties, and accurate unresolved property path reporting.

**Acceptance Scenarios**:

1. **Given** a template with `Parameters` having `Default` values and caller-provided parameter overrides in parsing options, **When** the template is parsed, **Then** caller-supplied parameter values take precedence over defaults, parameter defaults are used when no override is supplied, and `AWS::Region` resolves from the caller-provided `parameters` option (which is required whenever the template contains regional resources).
2. **Given** a template using `Mappings`, `Conditions` (`Fn::Equals`, `Fn::And`, `Fn::Or`, `Fn::Not`, `Fn::If`), `AWS::NoValue`, and statically known `Ref`, `Fn::FindInMap`, `Fn::Sub`, `Fn::Join`, `Fn::Select`, `Fn::Split`, and `Fn::If` expressions (in short-form YAML tags or long-form syntax), **When** the template is parsed, **Then** statically resolvable expressions evaluate to concrete values, `AWS::NoValue` removes the enclosing property, resources whose `Condition` evaluates to false are excluded from parsed resources with a source-linked `resource_skipped` warning, and resources whose `Condition` cannot be statically evaluated are included with a source-linked `WARNING` (`condition_unresolved`).
3. **Given** a resource property whose value depends on a runtime-only intrinsic (such as `Fn::GetAtt`, `Fn::ImportValue`, a `Ref` to another resource's physical ID, a dynamic SSM/Secrets reference, or a parameter with neither a default nor an override), **When** the template is parsed, **Then** that property is omitted from the resource's attributes (never emitted as `null`), its dot-separated attribute path (or containing property path when inside a list or literal-dot key) is listed as an unresolved property, and any legitimate resolved `0`, `false`, or empty-string (`""`) sibling properties remain preserved.

---

### User Story 3 - Resolve Same-Template Cross-Resource Pricing References (Priority: P2)

A template defines composite compute or container workloads where sizing and launch configuration live in a companion resource within the same template—such as an Auto Scaling Group referencing a Launch Template or Launch Configuration, an ECS Service referencing a Task Definition, or an EKS Managed Node Group referencing a Launch Template. The parser carries the referenced sizing and configuration attributes onto the dependent resource so downstream cost estimation has complete inputs.

**Why this priority**: CloudFormation separates compute sizing from scaling/orchestration across linked resources (especially ECS Services + Task Definitions and Auto Scaling Groups + Launch Templates); without cross-resource resolution, those primary compute workloads would lack instance type, vCPU, or memory data.

**Independent Test**: Submit templates pairing an Auto Scaling Group with a Launch Template or Launch Configuration, an ECS Service with a Task Definition, and an EKS Managed Node Group with a Launch Template, and verify that the dependent resource receives the referenced instance type, CPU, memory, runtime platform, and storage properties.

**Acceptance Scenarios**:

1. **Given** a template containing an `AWS::AutoScaling::AutoScalingGroup` referencing an `AWS::EC2::LaunchTemplate` or `AWS::AutoScaling::LaunchConfiguration` in the same template, **When** the template is parsed, **Then** the Auto Scaling Group resource includes the referenced launch-template or launch-configuration instance type metadata needed for cost estimation.
2. **Given** a template containing an `AWS::ECS::Service` referencing an `AWS::ECS::TaskDefinition` in the same template, **When** the template is parsed, **Then** the ECS Service resource carries the Task Definition's vCPU, memory, operating system/architecture, and ephemeral storage attributes.
3. **Given** a template containing an `AWS::EKS::Nodegroup` referencing an `AWS::EC2::LaunchTemplate` in the same template, **When** the template is parsed, **Then** the Node Group resource reflects the Launch Template's instance type when not directly overridden on the Node Group.

---

### User Story 4 - Enforce Untrusted Input Safety and Emit Partial Results with Diagnostics (Priority: P2)

A caller submits arbitrary or user-supplied templates, multi-file sets, or a local directory path. The parser treats all inputs as untrusted—enforcing strict path, size, option, symlink, and structural-safety limits—while returning useful partial results with structured, non-fatal warnings whenever valid resources coexist with unsupported resource types, transforms, macros, or nested stacks.

**Why this priority**: Parsing arbitrary templates from repositories or CI pipelines exposes the plugin to malformed syntax, oversized payloads, path traversal, and partially supported CloudFormation features; safe failure and diagnostic transparency protect both stability and user trust.

**Independent Test**: Submit both adversarial inputs (malformed YAML/JSON, path traversal, symlink escapes, conflicting input modes, unknown option keys, excessive byte counts, YAML alias bombs) and mixed templates (supported resources alongside unsupported custom/third-party types, SAM transforms, or nested stacks), verifying clear errors for invalid inputs and valid partial outputs with structured warnings for mixed templates.

**Acceptance Scenarios**:

1. **Given** a template with invalid YAML or JSON syntax, **When** parsing is requested, **Then** the request is rejected with a clear validation error identifying the file path and physical line number when known.
2. **Given** a request with conflicting input modes (both file contents and directory path provided, or neither), an unknown option key, an unsafe or duplicate relative file path, a symlink escaping a submitted root directory, a YAML alias-expansion bomb, or input bytes exceeding the advertised limit, **When** parsing is requested, **Then** the parser rejects the request before exceeding resource bounds and reports the specific violation.
3. **Given** a valid template containing supported AWS resources alongside unsupported resource types, a `Transform` / macro declaration, or an `AWS::CloudFormation::Stack` nested stack, **When** parsing is requested, **Then** the supported resources are returned successfully and each skipped resource or unexpanded construct is accompanied by a structured warning carrying a stable code, human-readable explanation, and source identifier where resource-scoped.

---

### User Story 5 - Consistent Discovery and Deterministic Output Across Deployment Modes (Priority: P3)

An orchestrator or user runs either a single-region plugin deployment or the multi-region router deployment. Both modes advertise CloudFormation parsing capability, supported input modes, and maximum input byte limits during discovery, respond identically to standalone resource-type resolution requests for CloudFormation types, and produce byte-for-byte deterministic output across repeated invocations.

**Why this priority**: FinFocus orchestrators select parsers dynamically from advertised metadata and cache results by content hash; consistent advertisement across deployment modes and strict determinism are required for reliable integration and caching.

**Independent Test**: Query plugin discovery metadata, standalone type resolution, and repeated `Parse` calls across both a single-region instance and the multi-region router, confirming identical discovery limits, consistent type mappings, and identical outputs across repeated runs.

**Acceptance Scenarios**:

1. **Given** either a single-region deployment or a multi-region router deployment, **When** a caller queries plugin capabilities and metadata, **Then** both report support for cost parsing with format `cfn`, supported input modes (`content` and `path`), and the configured raw byte cap, and the multi-region router handles CloudFormation parsing directly without requiring a region-specific child process.
2. **Given** identical template inputs, format, and options submitted repeatedly, **When** parsing executes multiple times, **Then** the ordering and contents of all returned resources, attributes, unresolved property lists, and warnings are strictly identical every time.
3. **Given** a standalone resource-type resolution query for CloudFormation resource types, **When** queried against either deployment mode, **Then** all supported CloudFormation resource types resolve consistently to the same canonical AWS type tokens used by template parsing.

---

### Edge Cases

- **Empty files or templates with zero priceable resources**: A syntactically valid template with no supported resources (or where all resources are skipped or conditioned out) returns a successful response with an empty resource list and structured warnings explaining any skips.
- **Logical ID collisions across multiple files**: Each template file is evaluated as an independent stack. Single-file requests emit `<LogicalID>`, while multi-file requests always qualify source identifiers as `<path>:<LogicalID>` (even when no collision occurs) so identifiers remain stable and response-unique.
- **Mixed known falsy/zero values vs. unresolved properties**: A resource with known `0`, `false`, or `""` properties alongside an unresolved intrinsic preserves the known values in its attributes while listing only the unresolved property path as unknown—never substituting `null` or dropping the whole resource.
- **Oversized non-pricing CloudFormation properties**: Large non-pricing blobs (such as EC2 `UserData` scripts, Lambda inline `ZipFile` code, or large IAM policy documents) are excluded from emitted resource attributes so per-resource attribute size limits and tag count limits are never exceeded.
- **YAML short-form tags vs. long-form intrinsic maps**: Equivalent expressions such as `!Ref MyParam` and `{"Ref": "MyParam"}`, or `!Sub "arn:aws:..."` and `{"Fn::Sub": ...}`, produce identical evaluation results.
- **Symlinks, non-regular files, and non-template files in directory mode**: Symlinks pointing outside the submitted root directory and non-regular files (such as named pipes or devices) are rejected without blocking or leaking host filesystem contents outside the root. Unrelated `.yaml`, `.yml`, `.json`, and `.template` files that lack a CloudFormation marker (`AWSTemplateFormatVersion` or a `Resources` map with typed entries) are ignored rather than failing the directory parse, while their read bytes still count toward the cumulative raw input byte limit.
- **Missing `AWS::Region` parameter**: Templates containing only global or zero-cost resources parse cleanly without `AWS::Region`. Whenever a template contains regional resources and `AWS::Region` is not supplied via the `parameters` option, the parser rejects the request with a clear validation error identifying the missing `AWS::Region` parameter.
- **Duplicate unknown property paths**: If an unresolved expression affects multiple nested elements or list items where dot-paths with list indexing are not supported, the parser reports the containing property path once without duplicates.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Both single-region and multi-region plugin deployments MUST advertise CloudFormation parsing support (`cfn` format, `content` and `path` input modes, and a positive maximum raw input byte cap) in plugin discovery metadata, and the multi-region router MUST serve parsing requests directly without launching region-specific child instances.
- **FR-002**: The parser MUST accept CloudFormation templates encoded in both YAML (including CloudFormation YAML short-form intrinsic tags) and JSON.
- **FR-003**: The parser MUST accept input submitted either as a named collection of in-memory file contents or as a local directory root path, and MUST reject requests supplying both or neither. In directory (`path`) mode, the parser MUST scan `.yaml`, `.yml`, `.json`, and `.template` files under the root in deterministic lexical order, parse only files containing a CloudFormation marker (`AWSTemplateFormatVersion` or a `Resources` map with typed resource entries), and ignore unrelated files (while still counting raw bytes read against the byte limit).
- **FR-004**: The parser MUST treat all inputs as untrusted and enforce: portable relative path validation (rejecting empty, absolute, backslash, colon, NUL-byte, `.` / `..` segments, and duplicate file paths), strict directory-root containment (rejecting symlinks escaping the root and non-regular files), YAML alias/depth bounds to prevent expansion bombs, and cumulative raw input byte accounting that halts before exceeding the advertised byte limit.
- **FR-005**: The parser MUST enforce a strict options allowlist accepting only `parameters` for CloudFormation template parameter overrides (including `AWS::Region`) and MUST reject any unknown option key or malformed option structure.
- **FR-006**: The parser MUST remain completely stateless, offline, and credential-free, and MUST NOT calculate costs or make external network calls during parsing.
- **FR-007**: The parser MUST map all CloudFormation AWS resource types corresponding to the billable and zero-cost AWS services supported by the plugin's cost estimators—plus the directly priceable AWS SAM shorthand types `AWS::Serverless::Function` (Lambda) and `AWS::Serverless::SimpleTable` (DynamoDB)—to their canonical AWS resource type tokens.
- **FR-008**: The parser MUST translate CloudFormation resource properties and structural layouts (including EC2 instance types and `BlockDeviceMappings` root EBS volumes, EBS volume type/size, S3 storage class, RDS instance class/engine/edition/license/storage/Multi-AZ, DynamoDB billing mode and provisioned throughput as well as `AWS::Serverless::SimpleTable` provisioned throughput and on-demand defaults, ElastiCache cache cluster and replication group sizing, ELBv2 load balancer type, Lambda memory/architecture as well as `AWS::Serverless::Function` memory/architecture including `Globals.Function` defaults where declared, Auto Scaling Group capacity, EFS throughput/storage, and EKS managed node group sizing) into canonical attributes and SKUs, while excluding non-pricing oversized blobs (such as `UserData`, inline Lambda code, and IAM policy documents).
- **FR-009**: Every parsed resource MUST carry a non-empty, response-unique source identifier: bare `<LogicalID>` when parsing a single template file, and `<path>:<LogicalID>` (using the template's portable relative path) when a request contains multiple template files.
- **FR-010**: The parser MUST resolve template `Parameters` (caller-supplied `parameters` option overriding parameter `Default` values) and pseudo-parameters (`AWS::Region` from `parameters`, and `AWS::NoValue` removing the enclosing property or list item). Whenever a template contains any regional resource and `AWS::Region` is not supplied via the `parameters` option, the parser MUST reject the request with a validation error identifying the missing `AWS::Region` parameter; templates containing only global or zero-cost resources MUST succeed without `AWS::Region`.
- **FR-011**: The parser MUST evaluate `Mappings` and `Conditions` (`Fn::Equals`, `Fn::And`, `Fn::Or`, `Fn::Not`, `Fn::If`). When a resource's `Condition` evaluates to false, the parser MUST omit that resource and emit a non-fatal, source-linked `resource_skipped` warning. When a resource's `Condition` cannot be statically evaluated (for example, it references a parameter with neither a default nor an override), the parser MUST include the resource and emit a source-linked `WARNING` (`condition_unresolved`) noting that the condition could not be evaluated.
- **FR-012**: The parser MUST statically evaluate `Ref`, `Fn::FindInMap`, `Fn::Sub`, `Fn::Join`, `Fn::Select`, `Fn::Split`, and `Fn::If` whenever all referenced operands are statically known.
- **FR-013**: When a property depends on a runtime or unresolvable expression (such as resource-to-resource `Ref`, `Fn::GetAtt`, `Fn::ImportValue`, `Fn::Cidr`, dynamic `{{resolve:...}}` references, or parameters lacking both override and default), the parser MUST omit that property from emitted resource attributes (never emitting `null`) and record its unique dot-separated path (or containing property path where list indexing or literal dots would be needed) in the resource's unknown properties list.
- **FR-014**: The parser MUST preserve legitimate resolved `0`, `false`, and `""` attribute values as known values distinct from absent or unresolved properties.
- **FR-015**: Within each individual template file (treated as an independent stack with isolated parameters, mappings, conditions, and resources), the parser MUST resolve cross-resource sizing references for Auto Scaling Groups referencing Launch Templates or Launch Configurations, ECS Services referencing Task Definitions, and EKS Managed Node Groups referencing Launch Templates.
- **FR-016**: The parser MUST emit partial results alongside structured non-fatal warnings (each with severity `INFO` or `WARNING`, a stable machine-readable code such as `resource_skipped`, a human-readable explanation, and a non-empty source identifier when resource-scoped) for unsupported standard resource types, false-condition resources, unsupported AWS SAM resource types (`AWS::Serverless::Api`, `AWS::Serverless::HttpApi`, `AWS::Serverless::StateMachine`, `AWS::Serverless::LayerVersion`, etc.), unexpanded template `Transform` / macro blocks (beyond directly mapped SAM shorthands), and nested `AWS::CloudFormation::Stack` resources.
- **FR-017**: The parser MUST reject unparseable YAML or JSON content with a validation error identifying the offending file path and physical line number when known.
- **FR-018**: The parser MUST produce strictly deterministic output (identical resource order, attributes, unresolved property lists, and warning order) for identical inputs across repeated invocations.
- **FR-019**: The parser MUST leave per-resource change action unspecified for declared CloudFormation templates.
- **FR-020**: Standalone resource-type resolution MUST also register and return the supported CloudFormation-to-canonical-type mappings consistently with the template parser.

### Key Entities

- **CloudFormation Template Input**: One or more YAML or JSON CloudFormation template documents (submitted either as in-memory named files or under a confined local root path) accompanied by optional template parameter overrides.
- **Template Evaluation Context**: The per-template resolution state holding parameter values, mappings, evaluated conditions, pseudo-parameters, and same-template resource definitions used to statically evaluate properties and cross-resource references.
- **Parsed Resource**: A canonical priceable AWS resource descriptor linked to a unique CloudFormation source identifier, populated with pricing-relevant attributes and SKU, an optional list of absent unresolved property dot-paths, and an unspecified change action.
- **Parse Diagnostic (Warning)**: A non-fatal structured notice (`INFO` or `WARNING`) carrying a stable machine-readable code, human-readable message, and optional source identifier explaining skipped resources, false conditions, or unexpanded template constructs.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of AWS resource types currently supported by the plugin's cost estimators (both billable and zero-cost) have verified CloudFormation-to-canonical mappings and end-to-end fixture coverage showing parsed outputs pass downstream validation and trigger the expected cost estimator.
- **SC-002**: Parsing mixed CloudFormation templates containing both supported and unsupported resources completes without failing the request, returning 100% of valid supported resources and emitting a source-linked warning for 100% of skipped resources.
- **SC-003**: Repeatedly parsing identical CloudFormation templates (including multi-file templates, conditions, mappings, and warnings) produces byte-identical results across 100 consecutive invocations.
- **SC-004**: Typical CloudFormation templates (up to 50 resources and under 100 KB) parse in under 100 ms in an air-gapped environment with zero AWS credentials and zero outbound network calls.
- **SC-005**: 100% of safety and contract violation test cases—malformed syntax (with file/line detail), path traversal, symlink escapes, conflicting input modes, unknown option keys, oversized inputs beyond the advertised cap, and YAML alias expansion bombs—are rejected cleanly without panicking, hanging, or leaking host filesystem data.
- **SC-006**: 100% of statically unresolvable intrinsic properties are omitted from emitted resource attributes (with zero `null` placeholders) and recorded in the resource's unresolved properties list, while 100% of known `0`, `false`, and `""` values are retained.

## Assumptions

- **Declared templates only in v1**: Parsing targets declared CloudFormation templates (YAML and JSON), leaving per-resource change actions unspecified. CloudFormation Change Set artifacts (with create/update/delete/replace actions) are out of scope for v1.
- **Both `content` and `path` input modes**: The parser supports both in-memory file submissions and strictly root-confined local directory traversal, with the maximum raw input byte limit sized conservatively (defaulting to 1 MiB) to fit transport limits safely.
- **Explicit region via `AWS::Region` parameter**: Callers supply the target AWS region via `AWS::Region` inside the `parameters` option whenever a template contains regional resources (missing `AWS::Region` for regional resources fails validation); templates containing only global or zero-cost resources may omit it.
- **SAM transforms, Macros, and external nested stacks**: Directly priceable AWS SAM shorthands (`AWS::Serverless::Function` and `AWS::Serverless::SimpleTable`) are mapped directly offline without calling AWS APIs. Other SAM shorthand types (`Api`, `HttpApi`, `StateMachine`, `LayerVersion`), custom macros/transforms, and external `AWS::CloudFormation::Stack` resources are not dynamically expanded and emit structured non-fatal warnings so all directly priceable resources in the template are still extracted.
- **Per-file independent stack evaluation scope**: Each submitted template file is evaluated as an independent stack (isolated parameters, mappings, conditions, and cross-resource references such as ASG to Launch Template/Configuration, ECS Service to Task Definition, and EKS Node Group to Launch Template) without querying live AWS accounts or external stacks.
