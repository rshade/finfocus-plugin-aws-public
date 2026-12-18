# Contract: `aws-extended-support`

Service: `finfocus.v1.PolicySourceService/EvaluatePolicies` (finfocus-spec
v0.8.3), served by the region binaries and the router only when
`FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY` is `advisory` or `mandatory`.

## Request

- 1 to 100 resources, each with a provider and a resource type, within
  `pluginsdk.ValidateResourceDescriptor` limits. Otherwise
  `InvalidArgument` (an oversize batch carries `BATCH_TOO_LARGE`).

## Response

One `PolicyResult` per resource, in order:

| Case | Result |
| --- | --- |
| Covered, phase extended or end of life | evaluation: FAIL, configured severity |
| Covered, standard ending on or before now + horizon | evaluation: FAIL, configured severity |
| Covered, standard ending after now + horizon | evaluation: PASS |
| Not covered, foreign provider, or engine without extended support | evaluation: NOT_APPLICABLE |
| Engine or version absent, unknown, unparseable, or not in the calendar | unset (unknown) |

## Messages

- FAIL, extended: `<product> <version> is in extended support since <date> UTC; standard support ended.`
- FAIL, end of life: `<product> <version> reached end of extended support on <date> UTC.`
- FAIL, horizon: `<product> <version> leaves standard support on <date> UTC, within the <n>-day horizon.`
- PASS: `<product> <version> is in standard support until <date> UTC.`
- NOT_APPLICABLE: names why (type, provider, or engine).

## Capability

`GetPluginInfo.capabilities` includes `PLUGIN_CAPABILITY_POLICY_SOURCE`
only when served.
