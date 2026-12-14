package cfnparse_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// paramOpts returns parse options with us-east-1 and the given parameter
// overrides.
func paramOpts(t *testing.T, overrides map[string]any) *structpb.Struct {
	t.Helper()
	params := map[string]any{"AWS::Region": "us-east-1"}
	maps.Copy(params, overrides)
	opts, err := structpb.NewStruct(map[string]any{"parameters": params})
	require.NoError(t, err)
	return opts
}

// parseByID parses one template and returns its resources by source ID.
func parseByID(t *testing.T, body string, opts *structpb.Struct) map[string]*pbc.ParsedResource {
	t.Helper()
	if opts == nil {
		opts = regionOpts("us-east-1")
	}
	resp, err := cfnparse.Parse(t.Context(), contentReq("stack.yaml", body, opts))
	require.NoError(t, err)
	out := make(map[string]*pbc.ParsedResource, len(resp.GetResources()))
	for _, r := range resp.GetResources() {
		out[r.GetSourceId()] = r
	}
	return out
}

// TestMapper_DynamoDBDefaultsToProvisioned verifies that a table without
// BillingMode is priced as provisioned, which is CloudFormation's default,
// while an unresolved BillingMode stays unknown.
func TestMapper_DynamoDBDefaultsToProvisioned(t *testing.T) {
	res := parseByID(t, `
Parameters:
  Mode:
    Type: String
Resources:
  Implicit:
    Type: AWS::DynamoDB::Table
    Properties:
      ProvisionedThroughput: {ReadCapacityUnits: 5, WriteCapacityUnits: 7}
  Unresolved:
    Type: AWS::DynamoDB::Table
    Properties:
      BillingMode: !Ref Mode
`, nil)

	implicit := res["Implicit"].GetResource()
	assert.Equal(t, "provisioned", implicit.GetSku())
	assert.Equal(t, map[string]any{
		"billingMode": "PROVISIONED", "readCapacity": int64(5), "writeCapacity": int64(7),
	}, attrsOf(implicit))

	unresolved := res["Unresolved"]
	assert.Empty(t, unresolved.GetResource().GetSku())
	assert.Equal(t, []string{"billingMode"}, unresolved.GetUnknownProperties())
}

// TestMapper_PropertyBlocksFollowFnIf verifies that a property block chosen
// by Fn::If, in short or long form, is read from the selected branch, and
// that a block whose condition cannot be resolved is reported unknown rather
// than dropped.
func TestMapper_PropertyBlocksFollowFnIf(t *testing.T) {
	res := parseByID(t, `
Parameters:
  Env:
    Type: String
Conditions:
  IsProd: !Equals [prod, prod]
  IsDev: !Equals [dev, prod]
  Unresolved: !Equals [!Ref Env, prod]
Resources:
  Short:
    Type: AWS::DynamoDB::Table
    Properties:
      BillingMode: PROVISIONED
      ProvisionedThroughput: !If [IsProd, {ReadCapacityUnits: 50, WriteCapacityUnits: 70}, {ReadCapacityUnits: 1, WriteCapacityUnits: 1}]
  Long:
    Type: AWS::DynamoDB::Table
    Properties:
      BillingMode: PROVISIONED
      ProvisionedThroughput:
        Fn::If: [IsDev, {ReadCapacityUnits: 1, WriteCapacityUnits: 1}, {ReadCapacityUnits: 9, WriteCapacityUnits: 8}]
  NoValue:
    Type: AWS::DynamoDB::Table
    Properties:
      BillingMode: PAY_PER_REQUEST
      ProvisionedThroughput: !If [IsDev, {ReadCapacityUnits: 1, WriteCapacityUnits: 1}, !Ref AWS::NoValue]
  Unknown:
    Type: AWS::DynamoDB::Table
    Properties:
      BillingMode: PROVISIONED
      ProvisionedThroughput: !If [Unresolved, {ReadCapacityUnits: 1, WriteCapacityUnits: 1}, {ReadCapacityUnits: 2, WriteCapacityUnits: 2}]
  Cluster:
    Type: AWS::EKS::Cluster
    Properties:
      UpgradePolicy: !If [IsProd, {SupportType: STANDARD}, !Ref AWS::NoValue]
  Nodes:
    Type: AWS::EKS::Nodegroup
    Properties:
      InstanceTypes: [m5.large]
      ScalingConfig: {"Fn::If": [IsProd, {DesiredSize: 4}, {DesiredSize: 1}]}
`, nil)

	assert.Equal(t, int64(50), attrsOf(res["Short"].GetResource())["readCapacity"])
	assert.Equal(t, int64(70), attrsOf(res["Short"].GetResource())["writeCapacity"])
	assert.Equal(t, int64(9), attrsOf(res["Long"].GetResource())["readCapacity"])
	assert.Equal(t, map[string]any{"billingMode": "PAY_PER_REQUEST"}, attrsOf(res["NoValue"].GetResource()))
	assert.Empty(t, res["NoValue"].GetUnknownProperties())
	assert.Equal(t, []string{"readCapacity", "writeCapacity"}, res["Unknown"].GetUnknownProperties())
	assert.Equal(t, "STANDARD", attrsOf(res["Cluster"].GetResource())["supportType"])
	assert.Equal(t, map[string]any{"desiredSize": int64(4)}, attrsOf(res["Nodes"].GetResource())["scalingConfig"])
}

// TestMapper_RuntimeValuesStayUnknown verifies that values CloudFormation
// resolves only at deploy time are reported unknown and never priced: a
// dynamic reference built by Fn::Sub or Fn::Join, a Systems Manager
// parameter's default, and a list where a scalar is required.
func TestMapper_RuntimeValuesStayUnknown(t *testing.T) {
	body := `
Parameters:
  Env:
    Type: String
    Default: prod
  SizeFromSSM:
    Type: AWS::SSM::Parameter::Value<String>
    Default: /app/instance-type
Mappings:
  Sizes:
    App: {Choices: [m5.large, m5.xlarge]}
Resources:
  Sub:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: !Sub '{{resolve:ssm:/${Env}/instance-type}}'
  Join:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: !Join ['', ['{{resolve:ssm:/', !Ref Env, '/type}}']]
  SSM:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: !Ref SizeFromSSM
  List:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: !FindInMap [Sizes, App, Choices]
`
	res := parseByID(t, body, nil)
	for _, id := range []string{"Sub", "Join", "SSM", "List"} {
		t.Run(id, func(t *testing.T) {
			assert.Empty(t, res[id].GetResource().GetSku())
			assert.Nil(t, res[id].GetResource().GetAttributes())
			assert.Equal(t, []string{"instanceType"}, res[id].GetUnknownProperties())
		})
	}

	overridden := parseByID(t, body, paramOpts(t, map[string]any{"SizeFromSSM": "c5.large"}))
	assert.Equal(t, "c5.large", overridden["SSM"].GetResource().GetSku(),
		"an override supplies the value Systems Manager would resolve")
}

// TestMapper_ListParametersResolveToLists verifies that a list-typed
// parameter resolves to a list, from its default or an override, so
// Fn::Select can pick an element.
func TestMapper_ListParametersResolveToLists(t *testing.T) {
	body := `
Parameters:
  Sizes:
    Type: CommaDelimitedList
    Default: t3.micro, m5.large
  Classes:
    Type: List<String>
    Default: db.t3.micro
Resources:
  Web:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: !Select [1, !Ref Sizes]
  DB:
    Type: AWS::RDS::DBInstance
    Properties:
      DBInstanceClass: !Select [0, !Ref Classes]
      Engine: mysql
`
	res := parseByID(t, body, nil)
	assert.Equal(t, "m5.large", res["Web"].GetResource().GetSku())
	assert.Equal(t, "db.t3.micro", res["DB"].GetResource().GetSku())

	overridden := parseByID(t, body, paramOpts(t, map[string]any{"Sizes": "c5.large,c5.xlarge"}))
	assert.Equal(t, "c5.xlarge", overridden["Web"].GetResource().GetSku())
}

// attrsOf returns a descriptor's attributes as a Go map, with whole numbers
// as int64 so tests can compare them directly.
func attrsOf(desc *pbc.ResourceDescriptor) map[string]any {
	out := desc.GetAttributes().AsMap()
	normalizeNumbers(out)
	return out
}

func normalizeNumbers(m map[string]any) {
	for k, v := range m {
		switch val := v.(type) {
		case float64:
			if val == float64(int64(val)) {
				m[k] = int64(val)
			}
		case map[string]any:
			normalizeNumbers(val)
		}
	}
}

// TestMapper_RootVolumeFollowsFnIf verifies that the root EBS volume is read
// through Fn::If on the mapping list, on an entry, and on its Ebs block; that
// a root device without an Ebs block is not priced from a data disk; and that
// a root volume that cannot be identified, because any entry or device name
// is unresolved, is reported unknown instead of guessed.
func TestMapper_RootVolumeFollowsFnIf(t *testing.T) {
	res := parseByID(t, `
Parameters:
  Env:
    Type: String
Conditions:
  IsDev: !Equals [dev, dev]
  Unset: !Equals [dev, prod]
  Unresolved: !Equals [!Ref Env, prod]
Resources:
  EbsIf:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs: !If [IsDev, {VolumeSize: 100, VolumeType: gp3}, {VolumeSize: 8, VolumeType: gp2}]
        - DeviceName: /dev/sdf
          Ebs: {VolumeSize: 2000, VolumeType: st1}
  ListIf:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings: !If [IsDev, [{DeviceName: /dev/xvda, Ebs: {VolumeSize: 50, VolumeType: gp3}}], !Ref AWS::NoValue]
  EntryIf:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - !If [IsDev, {DeviceName: /dev/xvda, Ebs: {VolumeSize: 30, VolumeType: io2}}, !Ref AWS::NoValue]
  RootUnknown:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs: !If [Unresolved, {VolumeSize: 100, VolumeType: gp3}, {VolumeSize: 8, VolumeType: gp2}]
        - DeviceName: /dev/sdf
          Ebs: {VolumeSize: 2000, VolumeType: st1}
  RootNoEbs:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs: !If [Unset, {VolumeSize: 100, VolumeType: gp3}, !Ref AWS::NoValue]
        - DeviceName: /dev/sdf
          Ebs: {VolumeSize: 2000, VolumeType: st1}
  UnknownBeforeRoot:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - DeviceName: !Ref Env
          Ebs: {VolumeSize: 4000, VolumeType: st1}
        - DeviceName: /dev/xvda
          Ebs: {VolumeSize: 8, VolumeType: gp2}
  SecondRoot:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs: !Ref AWS::NoValue
        - DeviceName: /dev/sda1
          Ebs: {VolumeSize: 40, VolumeType: gp3}
  SecondRootUnknown:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs: !Ref AWS::NoValue
        - DeviceName: /dev/sda1
          Ebs: !If [Unresolved, {VolumeSize: 100, VolumeType: gp3}, {VolumeSize: 8, VolumeType: gp2}]
  UnknownAfterRoot:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs: {VolumeSize: 8, VolumeType: gp2}
        - DeviceName: !Ref Env
          Ebs: {VolumeSize: 4000, VolumeType: st1}
  EntryUnknownAfterRoot:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs: {VolumeSize: 8, VolumeType: gp2}
        - !If [Unresolved, {DeviceName: /dev/sda1, Ebs: {VolumeSize: 100, VolumeType: gp3}}, !Ref AWS::NoValue]
  EntryUnknown:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      BlockDeviceMappings:
        - !If [Unresolved, {DeviceName: /dev/xvda, Ebs: {VolumeSize: 100, VolumeType: gp3}}, !Ref AWS::NoValue]
        - DeviceName: /dev/sdf
          Ebs: {VolumeSize: 2000, VolumeType: st1}
`, nil)

	root := func(id string) any { return attrsOf(res[id].GetResource())["rootBlockDevice"] }
	assert.Equal(t, map[string]any{"volumeSize": int64(100), "volumeType": "gp3"}, root("EbsIf"))
	assert.Equal(t, map[string]any{"volumeSize": int64(50), "volumeType": "gp3"}, root("ListIf"))
	assert.Equal(t, map[string]any{"volumeSize": int64(30), "volumeType": "io2"}, root("EntryIf"))
	for _, id := range []string{"EbsIf", "ListIf", "EntryIf"} {
		assert.Empty(t, res[id].GetUnknownProperties(), id)
	}
	require.Contains(t, res, "RootNoEbs")
	assert.Nil(t, root("RootNoEbs"), "a root without an Ebs block is not priced from a data disk")
	assert.Empty(t, res["RootNoEbs"].GetUnknownProperties())
	assert.Equal(t, map[string]any{"volumeSize": int64(40), "volumeType": "gp3"}, root("SecondRoot"))
	for _, id := range []string{
		"RootUnknown", "EntryUnknown", "UnknownBeforeRoot", "SecondRootUnknown", "UnknownAfterRoot", "EntryUnknownAfterRoot",
	} {
		assert.Nil(t, root(id), id)
		assert.Equal(t, []string{"rootBlockDevice"}, res[id].GetUnknownProperties(), id)
	}
}

// TestMapper_SimpleTableBillingFollowsThroughput verifies that a SAM simple
// table is provisioned only when ProvisionedThroughput resolves to a block:
// AWS::NoValue means on-demand, and an unresolvable block leaves the billing
// mode unknown.
func TestMapper_SimpleTableBillingFollowsThroughput(t *testing.T) {
	res := parseByID(t, `
Transform: AWS::Serverless-2016-10-31
Parameters:
  Env:
    Type: String
Conditions:
  IsProd: !Equals [dev, prod]
  Unresolved: !Equals [!Ref Env, prod]
Resources:
  NoValue:
    Type: AWS::Serverless::SimpleTable
    Properties:
      ProvisionedThroughput: !If [IsProd, {ReadCapacityUnits: 5, WriteCapacityUnits: 5}, !Ref AWS::NoValue]
  Unknown:
    Type: AWS::Serverless::SimpleTable
    Properties:
      ProvisionedThroughput: !If [Unresolved, {ReadCapacityUnits: 5, WriteCapacityUnits: 5}, !Ref AWS::NoValue]
`, nil)

	assert.Equal(t, "on-demand", res["NoValue"].GetResource().GetSku())
	assert.Equal(t, "PAY_PER_REQUEST", attrsOf(res["NoValue"].GetResource())["billingMode"])
	assert.Empty(t, res["Unknown"].GetResource().GetSku())
	assert.Equal(t, []string{"billingMode", "readCapacity", "writeCapacity"}, res["Unknown"].GetUnknownProperties())
}

// TestMapper_ReferencesFollowFnIf verifies that a launch template or task
// definition chosen by Fn::If is followed to the referenced resource, that an
// unresolved choice is reported unknown, and that AWS::NoValue counts as an
// absent property.
func TestMapper_ReferencesFollowFnIf(t *testing.T) {
	res := parseByID(t, `
Parameters:
  Env:
    Type: String
Conditions:
  UseA: !Equals [a, a]
  Unset: !Equals [a, b]
  Unresolved: !Equals [!Ref Env, prod]
Resources:
  AppLT:
    Type: AWS::EC2::LaunchTemplate
    Properties:
      LaunchTemplateData:
        InstanceType: m5.large
  TaskA:
    Type: AWS::ECS::TaskDefinition
    Properties:
      Cpu: "1024"
      Memory: "2048"
  TaskB:
    Type: AWS::ECS::TaskDefinition
    Properties:
      Cpu: "256"
      Memory: "512"
  IfBlockASG:
    Type: AWS::AutoScaling::AutoScalingGroup
    Properties:
      MinSize: 1
      LaunchTemplate: !If [UseA, {LaunchTemplateId: !Ref AppLT, Version: "1"}, !Ref AWS::NoValue]
  IfIdASG:
    Type: AWS::AutoScaling::AutoScalingGroup
    Properties:
      MinSize: 1
      LaunchTemplate:
        LaunchTemplateId: !If [UseA, !Ref AppLT, lt-0123456789abcdef0]
        Version: "1"
  MixedIfASG:
    Type: AWS::AutoScaling::AutoScalingGroup
    Properties:
      MinSize: 1
      MixedInstancesPolicy:
        LaunchTemplate: !If
          - UseA
          - LaunchTemplateSpecification: {LaunchTemplateId: !Ref AppLT, Version: "1"}
          - !Ref AWS::NoValue
  UnknownBlockASG:
    Type: AWS::AutoScaling::AutoScalingGroup
    Properties:
      MinSize: 1
      LaunchTemplate: !If [Unresolved, {LaunchTemplateId: !Ref AppLT, Version: "1"}, !Ref AWS::NoValue]
  IfSvc:
    Type: AWS::ECS::Service
    Properties:
      LaunchType: FARGATE
      TaskDefinition: !If [UseA, !Ref TaskA, !Ref TaskB]
  UnknownSvc:
    Type: AWS::ECS::Service
    Properties:
      LaunchType: FARGATE
      TaskDefinition: !If [Unresolved, !Ref TaskA, !Ref TaskB]
  NoValueTypes:
    Type: AWS::EKS::Nodegroup
    Properties:
      InstanceTypes: !If [UseA, !Ref AWS::NoValue, [c5.large]]
      LaunchTemplate:
        Id: !Ref AppLT
  ExternalLT:
    Type: AWS::EKS::Nodegroup
    Properties:
      LaunchTemplate:
        Id: lt-0123456789abcdef0
        Version: "3"
  NoTemplateID:
    Type: AWS::EKS::Nodegroup
    Properties:
      LaunchTemplate:
        Id: !If [Unset, !Ref AppLT, !Ref AWS::NoValue]
        Version: !If [Unset, "1", !Ref AWS::NoValue]
  UnresolvedTemplateID:
    Type: AWS::EKS::Nodegroup
    Properties:
      LaunchTemplate:
        Id: !Ref Env
  Replicas:
    Type: AWS::ElastiCache::ReplicationGroup
    Properties:
      CacheNodeType: cache.r6g.large
      Engine: redis
      NumNodeGroups: 2
      ReplicasPerNodeGroup: !If [Unresolved, 1, 2]
  ReplicasNoValue:
    Type: AWS::ElastiCache::ReplicationGroup
    Properties:
      CacheNodeType: cache.r6g.large
      Engine: redis
      NumNodeGroups: 2
      ReplicasPerNodeGroup: !If [UseA, !Ref AWS::NoValue, 2]
`, nil)

	for _, id := range []string{"IfBlockASG", "IfIdASG", "UnknownBlockASG", "IfSvc", "NoValueTypes", "ExternalLT", "ReplicasNoValue"} {
		require.Contains(t, res, id)
	}
	assert.Equal(t, "m5.large", attrsOf(res["IfBlockASG"].GetResource())["ref.launchTemplate.sku"])
	assert.Equal(t, "m5.large", attrsOf(res["IfIdASG"].GetResource())["ref.launchTemplate.sku"])
	assert.Equal(t, "m5.large", attrsOf(res["MixedIfASG"].GetResource())["ref.launchTemplate.sku"])
	assert.Equal(t, []string{"ref.launchTemplate.sku"}, res["UnknownBlockASG"].GetUnknownProperties())

	svc := attrsOf(res["IfSvc"].GetResource())
	assert.Equal(t, "1024", svc["cpu"])
	assert.Equal(t, "2048", svc["memory"])
	assert.Equal(t, []string{"cpu", "memory"}, res["UnknownSvc"].GetUnknownProperties())

	assert.Equal(t, "m5.large", attrsOf(res["NoValueTypes"].GetResource())["instanceType"])
	assert.NotContains(t, attrsOf(res["NoValueTypes"].GetResource()), "instanceTypes")

	external := attrsOf(res["ExternalLT"].GetResource())
	assert.Equal(t, map[string]any{"id": "lt-0123456789abcdef0", "version": "3"}, external["launchTemplate"],
		"a launch template the parser cannot read still tells the estimator one exists")

	require.Contains(t, res, "NoTemplateID")
	assert.NotContains(t, attrsOf(res["NoTemplateID"].GetResource()), "launchTemplate",
		"a launch template with no ID or name is absent, so the estimator applies its default")
	assert.Empty(t, res["NoTemplateID"].GetUnknownProperties())
	require.Contains(t, res, "UnresolvedTemplateID")
	assert.NotContains(t, attrsOf(res["UnresolvedTemplateID"].GetResource()), "launchTemplate")
	assert.Contains(t, res["UnresolvedTemplateID"].GetUnknownProperties(), "instanceType")

	assert.Equal(t, []string{"numCacheNodes"}, res["Replicas"].GetUnknownProperties())
	assert.EqualValues(t, 2, attrsOf(res["ReplicasNoValue"].GetResource())["numCacheNodes"],
		"an omitted ReplicasPerNodeGroup means one primary per node group")
}

// TestMapper_DepthCutConditionsAreNotCached verifies that a condition cut
// short by the nesting limit while evaluating a deep chain is evaluated again
// when a resource uses it directly, so a false condition still skips that
// resource.
func TestMapper_DepthCutConditionsAreNotCached(t *testing.T) {
	var b strings.Builder
	b.WriteString("Conditions:\n")
	for i := 1; i <= 32; i++ {
		fmt.Fprintf(&b, "  C%d: !Not [{Condition: C%d}]\n", i, i+1)
	}
	b.WriteString("  C33: !Equals [a, b]\nResources:\n")
	b.WriteString("  AChain:\n    Type: AWS::EC2::VPC\n    Condition: C1\n")
	b.WriteString("  ZLeaf:\n    Type: AWS::EC2::VPC\n    Condition: C33\n")

	res := parseByID(t, b.String(), nil)
	assert.NotContains(t, res, "ZLeaf", "C33 is false, so ZLeaf is skipped")
}
