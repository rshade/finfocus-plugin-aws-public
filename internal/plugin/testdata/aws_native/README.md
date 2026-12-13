# aws-native fixtures

`core_descriptors.json` holds the `ResourceDescriptor` that FinFocus core sends
for each resource in a genuine `pulumi preview --json` of the two projects
here. It is keyed by resource type, with the `id` field removed.

- `native.Pulumi.yaml`: aws-native v1.89.0.
- `classic.Pulumi.yaml`: aws v7.51.1. Same configuration as the native
  project, so each priced resource has a twin.

Produced on 2026-12-13 with Pulumi CLI v3.272.0, a local file backend and fake
credentials (create previews make no priced AWS call). Provider settings:
`skipCredentialsValidation`, `skipMetadataApiCheck` and `skipRegionValidation`
on both, plus `skipGetEc2Platforms` (aws-native) and `skipRequestingAccountId`
(classic; aws-native rejects it as not implemented). Region `us-east-1`.

The previews were converted with core `main` at 545e2da:
`ingest.LoadPulumiPlan`, `ingest.MapResources`, then
`proto.PrepareProjectedDescriptor` with `engine.ConvertToProto` and
`engine.BuildAttributes`, which is what core sends to `Supports` and
`GetProjectedCost`. `AWS_REGION=us-east-1` was set for that run.

The probe projects ran with a different fake database password; it was
replaced with `example-not-a-secret` here afterwards. Core drops secret
properties, so no descriptor carries a password and the edit does not affect
`core_descriptors.json`.

Regenerate both when core changes how it builds descriptors. Do not edit
`core_descriptors.json` by hand. The finfocus-pm `runs/aws-public/` folder for
this fixture keeps the descriptor dumper and the commands.
