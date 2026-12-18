# Research: Extended-Support Policy Source

## R1. Keeping "off" unobservable

- **Decision**: Serve a wrapper type that embeds the plugin and adds
  `EvaluatePolicies` and a `GetPluginInfo` that appends
  `PLUGIN_CAPABILITY_POLICY_SOURCE`. Each `main.go` serves the wrapper only
  when the setting is on.
- **Rationale**: `pluginsdk` registers `PolicySourceService` (and lists it in
  health and reflection) whenever the served value satisfies
  `PolicySourceProvider`. A method on the plugin type would always be served.
- **Alternatives**: A method that returns `Unimplemented` when off (still
  registered and listed, so not unchanged); a capability flag alone (the
  service would still be registered).

## R2. Router path

- **Decision**: The router wrapper calls the exported evaluator in
  `internal/plugin` in its own process.
- **Rationale**: Core installs the router (`finfocus-plugin-aws-public`, no
  region suffix). Support dates are the same in every region and the rule
  takes no prices. Measured cost: the router binary grows about 0.2 MB and
  no pricing data is linked.
- **Alternatives**: Forward to region children (launches or downloads
  binaries, no answer for regionless resources, breaks offline); extract a
  pricing-free classification package (large refactor). Owner chose the
  in-process import on 2026-12-17.

## R3. Phase source and horizon

- **Decision**: Use `newSupportQuote` and `rdsSupportQuote` and the quote's
  `CurrentPhase`. Move the horizon boundary
  (`!end.After(at + horizon days)`) into one helper used by both the
  recommendation and the rule.
- **Rationale**: FR-010 and FR-011; the `estimate*` path needs SKUs and
  rates, which a policy check must not depend on.

## R4. Outcomes for missing or unrecognized inputs

- **Decision**: No result when the engine or version is absent, the Pulumi
  unknown placeholder, unparseable, or has no calendar row; also when the
  RDS engine string is not one the plugin recognizes. NOT_APPLICABLE when
  the engine is recognized and has no AWS extended support.
- **Rationale**: The proto forbids PASS for a resource that was not
  evaluated. NOT_APPLICABLE removes a resource from the compliance total,
  so it is only safe when the plugin knows the rule cannot apply.
- **Detail**: `pricingTags` skips a placeholder attribute and falls back to
  a tag, so the evaluator reads its inputs with `resourceInputs` instead,
  where an unknown attribute stays unknown. A malformed Aurora MySQL version
  maps to no calendar major.

## R5. aws-native tokens

- **Decision**: Classify with the same normalization as the cost RPCs, after
  mapping `aws-native:rds:DbCluster`, `aws-native:elasticache:CacheCluster`,
  and `aws-native:elasticache:ReplicationGroup` to their classic types. The
  cost RPCs refuse or decline those tokens, but the rule reads only engine
  and version, which their schemas carry. (Review changed the first plan,
  which left the replication group with no result and the other two
  NOT_APPLICABLE.) aws-native has no cluster-instance token, so a
  `DbInstance` with an Aurora engine and a `dbClusterIdentifier` is judged as
  `aws:rds/clusterInstance:ClusterInstance`. Without the identifier it gets no
  result, like a classic `rds/instance` with an Aurora engine.
- **Rationale**: NOT_APPLICABLE would hide a Redis replication group on an
  old version.

## R6. Pricing overrides and upgrade policy

- **Decision**: The rule judges the version phase only. `support_type` and
  the EKS `upgradePolicy` do not change the outcome.
- **Rationale**: `support_type` is a pricing scenario. Exemptions are out
  of scope. An EKS cluster with a standard upgrade policy still faces a
  forced upgrade at the same deadline.

## R7. Setting name and parsing

- **Decision**: `FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY`, ENUM
  `off|advisory|mandatory`, default `off`, trimmed and case-insensitive,
  listed in both binaries' settings. Invalid values stop startup.
- **Rationale**: The name matches the Azure sibling issue
  (finfocus-plugin-azure-public#126). Children inherit it from the router
  environment, which is harmless because the router answers in-process.
