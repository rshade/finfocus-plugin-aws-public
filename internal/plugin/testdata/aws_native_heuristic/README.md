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

The instance pair prices disks. The native instance maps five devices: a 100
GB gp3 and a 50 GB gp2 EBS volume, an EBS volume with neither size nor type,
an instance store device and a `noDevice` entry. Its classic twin has the 100
GB gp3 `rootBlockDevice` and the 50 GB disk as `ebsBlockDevices`, which classic
does not price.

`unsupported.txt` lists the aws-native tokens that must stay unsupported. Each
one is refused by every cost RPC, which `TestAWSNativeTokens_EveryRPCRefusesUnsupported`
checks. It is data, not code, so removing the strict classic path or an entry
from `awsNativeDeclines` makes that test fail.

Regenerate the descriptors when core changes how it builds them. Do not edit
`core_descriptors.json` by hand.
