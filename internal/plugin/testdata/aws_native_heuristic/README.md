# aws-native heuristic fixtures

`core_descriptors.json` holds the `ResourceDescriptor` that FinFocus core sends
for each resource in a genuine `pulumi preview --json` of the two projects
here. It is keyed by resource type, with the `id` field removed. The native
keys are the aws-native tokens, and the classic keys are their aws twins.

- `native.Pulumi.yaml`: aws-native v1.89.0, the new types the heuristic prices.
- `classic.Pulumi.yaml`: aws v7.51.1, the same configuration with classic
  names (`alarmName` becomes `name` on `MetricAlarm`). `classic-fn/` holds the
  handler the classic Lambda archive points at.

The previews used a local file backend, fake credentials and the provider
skip settings (`skipCredentialsValidation`, `skipMetadataApiCheck`,
`skipRegionValidation`; `skipGetEc2Platforms` for aws-native and
`skipRequestingAccountId` for aws). Descriptors were dumped by core's
`engine.ConvertToProto` and `engine.BuildAttributes` at core commit d000816.

`declined.txt` lists the aws-native tokens that the heuristic declines on
purpose. It is a separate record from `awsNativeDeclines`, so removing an entry
from the code fails `TestAWSNativeTokens_EveryRPCDeclinesTheDeclined`.

Regenerate the descriptors when core changes how it builds them. Do not edit
`core_descriptors.json` by hand.
