package cfnparse_test

import (
	"testing"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// TestCrossRef_SameTemplateResolutionAndFileIsolation verifies that launch
// templates, launch configurations, and task definitions resolve for resources
// in the same template, and that a reference never resolves across files.
func TestCrossRef_SameTemplateResolutionAndFileIsolation(t *testing.T) {
	stackA := `
Parameters:
  NodeSize:
    Type: String
    Default: m5.large
Resources:
  AppLT:
    Type: AWS::EC2::LaunchTemplate
    Properties:
      LaunchTemplateData:
        InstanceType: !Ref NodeSize
  AppASG:
    Type: AWS::AutoScaling::AutoScalingGroup
    Properties:
      DesiredCapacity: 3
      LaunchTemplate:
        LaunchTemplateId: !Ref AppLT
        Version: "1"
  OldLC:
    Type: AWS::AutoScaling::LaunchConfiguration
    Properties:
      InstanceType: c5.xlarge
  LegacyASG:
    Type: AWS::AutoScaling::AutoScalingGroup
    Properties:
      MinSize: 2
      LaunchConfigurationName: !Ref OldLC
  WebTask:
    Type: AWS::ECS::TaskDefinition
    Properties:
      Cpu: "512"
      Memory: "1024"
      RuntimePlatform:
        CpuArchitecture: ARM64
        OperatingSystemFamily: LINUX
      EphemeralStorage:
        SizeInGiB: 40
  WebSvc:
    Type: AWS::ECS::Service
    Properties:
      DesiredCount: 2
      LaunchType: FARGATE
      TaskDefinition: !Ref WebTask
  EKSNodes:
    Type: AWS::EKS::Nodegroup
    Properties:
      ScalingConfig:
        DesiredSize: 3
      LaunchTemplate:
        Id: !Ref AppLT
`
	// File B references "AppLT" and "WebTask" by name, which only exist in File A -> must NOT leak across files.
	stackB := `
Resources:
  IsolatedASG:
    Type: AWS::AutoScaling::AutoScalingGroup
    Properties:
      DesiredCapacity: 1
      LaunchTemplate:
        LaunchTemplateId: !Ref AppLT
`

	req := &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input: &pbc.ParseRequest_Files{
			Files: &pbc.ParseFileSet{
				Files: []*pbc.ParseFile{
					{Path: "a.yaml", Content: []byte(stackA)},
					{Path: "b.yaml", Content: []byte(stackB)},
				},
			},
		},
		Options: regionOpts("us-east-1"),
	}

	resp, err := cfnparse.Parse(t.Context(), req)
	require.NoError(t, err)

	byID := make(map[string]*pbc.ParsedResource)
	for _, r := range resp.GetResources() {
		byID[r.GetSourceId()] = r
	}

	asg := byID["a.yaml:AppASG"].GetResource().GetAttributes().AsMap()
	assert.Equal(t, "aws:ec2/launchTemplate:LaunchTemplate", asg["ref.launchTemplate.type"])
	assert.Equal(t, "m5.large", asg["ref.launchTemplate.sku"])

	legacy := byID["a.yaml:LegacyASG"].GetResource().GetAttributes().AsMap()
	assert.Equal(t, "aws:ec2/launchConfiguration:LaunchConfiguration", legacy["ref.launchConfiguration.type"])
	assert.Equal(t, "c5.xlarge", legacy["ref.launchConfiguration.sku"])

	svc := byID["a.yaml:WebSvc"].GetResource().GetAttributes().AsMap()
	assert.Equal(t, "512", svc["cpu"])
	assert.Equal(t, "1024", svc["memory"])
	rp, ok := svc["runtimePlatform"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "ARM64", rp["cpuArchitecture"])
	assert.Equal(t, "LINUX", rp["operatingSystemFamily"])
	es, ok := svc["ephemeralStorage"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(40), es["sizeInGib"])

	ng := byID["a.yaml:EKSNodes"].GetResource().GetAttributes().AsMap()
	assert.Equal(t, "m5.large", ng["instanceType"])

	require.Contains(t, byID, "b.yaml:IsolatedASG")
	isolated := byID["b.yaml:IsolatedASG"].GetResource().GetAttributes().AsMap()
	assert.NotContains(t, isolated, "ref.launchTemplate.sku")
}

// TestCrossRef_UnresolvedFieldsAreUnknown verifies that a referenced launch
// template or task definition field that cannot be resolved statically is
// reported unknown on the resource that refers to it, so the estimator does
// not silently apply its own default.
func TestCrossRef_UnresolvedFieldsAreUnknown(t *testing.T) {
	res := parseByID(t, `
Parameters:
  NoDefault:
    Type: String
Resources:
  LT:
    Type: AWS::EC2::LaunchTemplate
    Properties:
      LaunchTemplateData:
        InstanceType: !Ref NoDefault
  ASG:
    Type: AWS::AutoScaling::AutoScalingGroup
    Properties:
      DesiredCapacity: 2
      LaunchTemplate:
        LaunchTemplateId: !Ref LT
  Nodes:
    Type: AWS::EKS::Nodegroup
    Properties:
      LaunchTemplate:
        Id: !Ref LT
  TD:
    Type: AWS::ECS::TaskDefinition
    Properties:
      Cpu: !Ref NoDefault
      Memory: "2048"
      EphemeralStorage:
        SizeInGiB: !Ref NoDefault
  Svc:
    Type: AWS::ECS::Service
    Properties:
      TaskDefinition: !Ref TD
      DesiredCount: 2
`, nil)

	assert.Equal(t, []string{"ref.launchTemplate.sku"}, res["ASG"].GetUnknownProperties())
	assert.Equal(t, []string{"instanceType"}, res["Nodes"].GetUnknownProperties())
	assert.Equal(t, []string{"cpu", "ephemeralStorage.sizeInGib"}, res["Svc"].GetUnknownProperties())
	assert.Equal(t, "2048", attrsOf(res["Svc"].GetResource())["memory"])
}
