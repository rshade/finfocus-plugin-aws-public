# Contract: CloudFormation Resource & Property Mappings

**Feature**: `037-cloudformation-parsing` | **Date**: 2026-12-09 | **Spec**: [../spec.md](../spec.md)

All CloudFormation resource types below are exported in `pkg/cfnparse` (`CloudFormationMappings`), map to the canonical Pulumi tokens handled by `internal/plugin/normalizeResourceType`, and are registered identically in `pkg/typeregistry` under `SOURCE_FORMAT_CLOUDFORMATION`.

## 1. Billable AWS Resources (18 CFN Types + 2 SAM Shorthands)

| CloudFormation Type | Canonical Pulumi Type (`resource_type`) | `sku` Derivation | Pricing Attributes (`resource.attributes`) | Regional? |
| --- | --- | --- | --- | --- |
| `AWS::EC2::Instance` | `aws:ec2/instance:Instance` | `InstanceType` | `instanceType`, `tenancy` (`Tenancy`), `platform` (if Windows/RHEL/SUSE hint present), `rootBlockDevice.{volumeType, volumeSize}` (from root `BlockDeviceMappings[].Ebs`) | Yes |
| `AWS::AutoScaling::AutoScalingGroup` | `aws:autoscaling/group:Group` | `""` (or from `LaunchTemplate`/`LaunchConfiguration` via ref) | `desiredCapacity`, `minSize`, `mixedInstancesPolicy` (bool/presence), `ref.launchTemplate.{type,sku}`, `ref.launchConfiguration.{type,sku}` | Yes |
| `AWS::EC2::Volume` | `aws:ebs/volume:Volume` | `VolumeType` | `volumeType`, `size` (`Size`) | Yes |
| `AWS::S3::Bucket` | `aws:s3/bucket:Bucket` | `""` (or `storageClass` if set) | `storageClass` (if statically specified) | No (Global) |
| `AWS::EFS::FileSystem` | `aws:efs/fileSystem:FileSystem` | `""` | `throughputMode`, `provisionedThroughputInMibps`, `availabilityZoneName` | Yes |
| `AWS::RDS::DBInstance` | `aws:rds/instance:Instance` | `DBInstanceClass` | `instanceClass`, `engine`, `engineVersion`, `licenseModel`, `storageType`, `allocatedStorage`, `multiAz` (`MultiAZ`) | Yes |
| `AWS::DynamoDB::Table` | `aws:dynamodb/table:Table` | Normalized `BillingMode` (`on-demand` / `provisioned`) | `billingMode`, `readCapacity` (`ProvisionedThroughput.ReadCapacityUnits`), `writeCapacity` (`ProvisionedThroughput.WriteCapacityUnits`) | Yes |
| `AWS::Serverless::SimpleTable` | `aws:dynamodb/table:Table` | Normalized (`provisioned` if `ProvisionedThroughput` set, else `on-demand`) | `billingMode`, `readCapacity`, `writeCapacity` | Yes |
| `AWS::ElastiCache::CacheCluster` | `aws:elasticache/cluster:Cluster` | `CacheNodeType` | `nodeType` (`CacheNodeType`), `numCacheNodes` (`NumCacheNodes`), `engine`, `engineVersion` | Yes |
| `AWS::ElastiCache::ReplicationGroup` | `aws:elasticache/cluster:Cluster` | `CacheNodeType` | `nodeType` (`CacheNodeType`), `numCacheNodes` (`NumNodeGroups * (1 + ReplicasPerNodeGroup)` or `NumCacheClusters`), `engine`, `engineVersion` | Yes |
| `AWS::ElasticLoadBalancingV2::LoadBalancer` | `aws:lb/loadBalancer:LoadBalancer` | Normalized `Type` (`alb` / `nlb` / `gwlb`, default `alb`) | `loadBalancerType` (`Type`) | Yes |
| `AWS::EC2::NatGateway` | `aws:ec2/natGateway:NatGateway` | `""` | — | Yes |
| `AWS::EC2::EIP` | `aws:ec2/eip:Eip` | `""` | `instance` (`InstanceId` if set, triggers in-use vs. idle check) | Yes |
| `AWS::Lambda::Function` | `aws:lambda/function:Function` | `MemorySize` (string) | `memorySize`, `architectures` (list of strings) | Yes |
| `AWS::Serverless::Function` | `aws:lambda/function:Function` | `MemorySize` (falls back to `Globals.Function.MemorySize`) | `memorySize`, `architectures` (falls back to `Globals.Function.Architectures`) | Yes |
| `AWS::EKS::Cluster` | `aws:eks/cluster:Cluster` | `"cluster"` | `version`, `supportType` (`UpgradePolicy.SupportType`) | Yes |
| `AWS::EKS::Nodegroup` | `aws:eks/nodeGroup:NodeGroup` | `""` | `instanceTypes`, `instanceType` (from `LaunchTemplate` cross-ref when `InstanceTypes` absent), `scalingConfig.desiredSize`, `amiType`, `capacityType` | Yes |
| `AWS::ECS::Service` | `aws:ecs/service:Service` | `""` | `desiredCount`, `launchType`, `capacityProviderStrategy`, plus from `TaskDefinition` cross-ref: `cpu`, `memory`, `runtimePlatform.{cpuArchitecture, operatingSystemFamily}`, `ephemeralStorage.sizeInGib` | Yes |
| `AWS::Logs::LogGroup` | `aws:cloudwatch/logGroup:LogGroup` | `""` | — | Yes |
| `AWS::CloudWatch::Alarm` | `aws:cloudwatch/metricAlarm:MetricAlarm` | `""` | — (routes through regional `serviceCloudWatch` to unsupported-alarm billing detail; requires `AWS::Region`) | Yes |

The **Regional?** column decides only whether `AWS::Region` is required. When
`AWS::Region` is supplied, it is set as `region` on every emitted resource,
global and zero-cost types included (see `Resource.Region` in
[data-model.md](../data-model.md)).

## 2. Zero-Cost AWS Resources (25 CFN Types)

These types are mapped directly to zero-cost canonical tokens so templates emit full topology without false `resource_skipped` warnings, and never require `AWS::Region` on their own:

| Category | CloudFormation Type | Canonical Pulumi Type (`resource_type`) |
| --- | --- | --- |
| Networking | `AWS::EC2::VPC` | `aws:ec2/vpc:Vpc` |
| Networking | `AWS::EC2::Subnet` | `aws:ec2/subnet:Subnet` |
| Networking | `AWS::EC2::SecurityGroup` | `aws:ec2/securityGroup:SecurityGroup` |
| Networking | `AWS::EC2::InternetGateway` | `aws:ec2/internetGateway:InternetGateway` |
| Networking | `AWS::EC2::RouteTable` | `aws:ec2/routeTable:RouteTable` |
| Networking | `AWS::EC2::SubnetRouteTableAssociation` | `aws:ec2/routeTableAssociation:RouteTableAssociation` |
| Networking | `AWS::EC2::Route` | `aws:ec2/route:Route` |
| Networking | `AWS::EC2::EIPAssociation` | `aws:ec2/eipAssociation:EipAssociation` |
| Compute Config | `AWS::EC2::LaunchTemplate` | `aws:ec2/launchTemplate:LaunchTemplate` |
| Compute Config | `AWS::AutoScaling::LaunchConfiguration` | `aws:ec2/launchConfiguration:LaunchConfiguration` |
| ECS Config | `AWS::ECS::Cluster` | `aws:ecs/cluster:Cluster` |
| ECS Config | `AWS::ECS::TaskDefinition` | `aws:ecs/taskDefinition:TaskDefinition` |
| EFS Config | `AWS::EFS::MountTarget` | `aws:efs/mountTarget:MountTarget` |
| EFS Config | `AWS::EFS::AccessPoint` | `aws:efs/accessPoint:AccessPoint` |
| EKS Config | `AWS::EKS::Addon` | `aws:eks/addon:Addon` |
| EKS Config | `AWS::EKS::AccessEntry` | `aws:eks/accessEntry:AccessEntry` |
| EKS Config | `AWS::EKS::PodIdentityAssociation` | `aws:eks/podIdentityAssociation:PodIdentityAssociation` |
| EKS Config | `AWS::EKS::IdentityProviderConfig` | `aws:eks/identityProviderConfig:IdentityProviderConfig` |
| EKS Config | `AWS::EKS::FargateProfile` | `aws:eks/fargateProfile:FargateProfile` |
| IAM | `AWS::IAM::Role` | `aws:iam/role:Role` |
| IAM | `AWS::IAM::Policy` | `aws:iam/policy:Policy` |
| IAM | `AWS::IAM::ManagedPolicy` | `aws:iam/managedPolicy:ManagedPolicy` |
| IAM | `AWS::IAM::InstanceProfile` | `aws:iam/instanceProfile:InstanceProfile` |
| IAM | `AWS::IAM::User` | `aws:iam/user:User` |
| IAM | `AWS::IAM::Group` | `aws:iam/group:Group` |

## 3. Structural & Exclusion Rules

- **Excluded non-pricing fields**: `UserData`, `Code.ZipFile`, `InlineCode`, `AssumeRolePolicyDocument`, `PolicyDocument`, `Policies`, `Environment.Variables`, and `ContainerDefinitions[].Environment` are never copied into `resource.attributes` so `MaxAttributesBytes` (64 KiB) is preserved and secrets are never echoed.
- **Root EBS extraction (`AWS::EC2::Instance`)**: Scans `BlockDeviceMappings` for a device matching `/dev/xvda`, `/dev/sda1`, or the first entry with an `Ebs` block, mapping `Ebs.VolumeType` -> `rootBlockDevice.volumeType` and `Ebs.VolumeSize` -> `rootBlockDevice.volumeSize`. If `Ebs` contains an unresolvable intrinsic on `VolumeType` or `VolumeSize`, omit that leaf and record `rootBlockDevice.volumeType` / `rootBlockDevice.volumeSize` in `unknown_properties`.
- **Cross-resource reference extraction**:
  - `AWS::AutoScaling::AutoScalingGroup`: Inspects `LaunchTemplate.LaunchTemplateId` / `LaunchTemplateName` or `LaunchConfigurationName` (`!Ref` or `!GetAtt` targeting a logical ID in the same template) and populates `ref.launchTemplate.{type,sku}` or `ref.launchConfiguration.{type,sku}`.
  - `AWS::ECS::Service`: Inspects `TaskDefinition` (`!Ref` targeting an `AWS::ECS::TaskDefinition` in the same template) and populates `cpu`, `memory`, `runtimePlatform.{cpuArchitecture, operatingSystemFamily}`, and `ephemeralStorage.sizeInGib` unless directly overridden.
  - `AWS::EKS::Nodegroup`: Inspects `LaunchTemplate.Id` / `LaunchTemplate.Name` (`!Ref` or `!GetAtt` targeting an `AWS::EC2::LaunchTemplate` in the same template) and populates `instanceType` when `InstanceTypes` is absent.
- **Unmapped types & nested stacks** (`source_id` uses `<LogicalID>` for single-file requests and `<path>:<LogicalID>` for multi-file requests):
  - `AWS::CloudFormation::Stack` -> skipped with `WARNING` (dedicated code `nested_stack_skipped`, `source_id: <LogicalID>` or `<path>:<LogicalID>`).
  - Unsupported `AWS::Serverless::*`, `Custom::*`, or other unmapped `AWS::*` types -> skipped with `WARNING` (`resource_skipped`, `source_id: <LogicalID>` or `<path>:<LogicalID>`).
