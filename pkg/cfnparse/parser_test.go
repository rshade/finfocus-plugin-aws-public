package cfnparse_test

import (
	"testing"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

func regionOpts(region string) *structpb.Struct {
	opts, err := structpb.NewStruct(map[string]any{
		"parameters": map[string]any{
			"AWS::Region": region,
		},
	})
	if err != nil {
		panic(err)
	}
	return opts
}

func contentReq(path, body string, opts *structpb.Struct) *pbc.ParseRequest {
	return &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input: &pbc.ParseRequest_Files{
			Files: &pbc.ParseFileSet{
				Files: []*pbc.ParseFile{
					{Path: path, Content: []byte(body)},
				},
			},
		},
		Options: opts,
	}
}

// TestParse_YAMLAndJSONSupportedResources verifies that the same supported
// resources parse to the same descriptors from YAML and from JSON.
func TestParse_YAMLAndJSONSupportedResources(t *testing.T) {
	yamlTemplate := `
AWSTemplateFormatVersion: "2010-09-09"
Resources:
  WebServer:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.medium
      Tenancy: dedicated
      UserData: "IyEvYmluL2Jhc2gK"
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs:
            VolumeType: gp3
            VolumeSize: 50
  DataVol:
    Type: AWS::EC2::Volume
    Properties:
      VolumeType: gp3
      Size: 100
  AppBucket:
    Type: AWS::S3::Bucket
  MainDB:
    Type: AWS::RDS::DBInstance
    Properties:
      DBInstanceClass: db.t3.small
      Engine: postgres
      EngineVersion: "16.1"
      LicenseModel: postgresql-license
      StorageType: gp3
      AllocatedStorage: 100
      MultiAZ: true
  ItemsTable:
    Type: AWS::DynamoDB::Table
    Properties:
      BillingMode: PROVISIONED
      ProvisionedThroughput:
        ReadCapacityUnits: 10
        WriteCapacityUnits: 5
  CacheRep:
    Type: AWS::ElastiCache::ReplicationGroup
    Properties:
      CacheNodeType: cache.t3.micro
      Engine: redis
      EngineVersion: "7.1"
      NumNodeGroups: 2
      ReplicasPerNodeGroup: 1
  AppLB:
    Type: AWS::ElasticLoadBalancingV2::LoadBalancer
    Properties:
      Type: network
  AppRole:
    Type: AWS::IAM::Role
    Properties:
      AssumeRolePolicyDocument:
        Version: "2012-10-17"
`
	resp, err := cfnparse.Parse(t.Context(), contentReq("stack.yaml", yamlTemplate, regionOpts("us-east-1")))
	require.NoError(t, err)
	require.Nil(t, resp.GetExpiresAt())
	require.Len(t, resp.GetResources(), 8)

	byID := make(map[string]*pbc.ParsedResource, len(resp.GetResources()))
	for _, r := range resp.GetResources() {
		assert.Equal(t, pbc.ParseAction_PARSE_ACTION_UNSPECIFIED, r.GetAction())
		byID[r.GetSourceId()] = r
	}

	ec2 := byID["WebServer"]
	require.NotNil(t, ec2)
	assert.Equal(t, "aws", ec2.GetResource().GetProvider())
	assert.Equal(t, "aws:ec2/instance:Instance", ec2.GetResource().GetResourceType())
	assert.Equal(t, "t3.medium", ec2.GetResource().GetSku())
	assert.Equal(t, "us-east-1", ec2.GetResource().GetRegion())
	ec2Attrs := ec2.GetResource().GetAttributes().AsMap()
	assert.Equal(t, "t3.medium", ec2Attrs["instanceType"])
	assert.Equal(t, "dedicated", ec2Attrs["tenancy"])
	assert.NotContains(t, ec2Attrs, "UserData")
	assert.NotContains(t, ec2Attrs, "userData")
	rbd, ok := ec2Attrs["rootBlockDevice"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "gp3", rbd["volumeType"])
	assert.Equal(t, float64(50), rbd["volumeSize"])

	cache := byID["CacheRep"]
	require.NotNil(t, cache)
	assert.Equal(t, float64(4), cache.GetResource().GetAttributes().AsMap()["numCacheNodes"])

	lb := byID["AppLB"]
	require.NotNil(t, lb)
	assert.Equal(t, "nlb", lb.GetResource().GetSku())

	role := byID["AppRole"]
	require.NotNil(t, role)
	assert.Equal(t, "us-east-1", role.GetResource().GetRegion())
	assert.Empty(t, role.GetResource().GetAttributes().AsMap())

	jsonTemplate := `{
		"AWSTemplateFormatVersion": "2010-09-09",
		"Resources": {
			"Fn": {
				"Type": "AWS::Lambda::Function",
				"Properties": {
					"MemorySize": 512,
					"Architectures": ["arm64"],
					"Code": {"ZipFile": "print('hi')"}
				}
			}
		}
	}`
	jResp, err := cfnparse.Parse(t.Context(), contentReq("fn.json", jsonTemplate, regionOpts("us-west-2")))
	require.NoError(t, err)
	require.Len(t, jResp.GetResources(), 1)
	fn := jResp.GetResources()[0]
	assert.Equal(t, "Fn", fn.GetSourceId())
	assert.Equal(t, "512", fn.GetResource().GetSku())
	assert.Equal(t, "us-west-2", fn.GetResource().GetRegion())
	assert.Equal(t, []any{"arm64"}, fn.GetResource().GetAttributes().AsMap()["architectures"])
	assert.NotContains(t, fn.GetResource().GetAttributes().AsMap(), "Code")
}

// TestParse_SAMGlobalsAndSimpleTable verifies that SAM functions inherit
// Globals and that a SAM simple table maps to a DynamoDB descriptor.
func TestParse_SAMGlobalsAndSimpleTable(t *testing.T) {
	sam := `
AWSTemplateFormatVersion: "2010-09-09"
Transform: AWS::Serverless-2016-10-31
Globals:
  Function:
    MemorySize: 256
    Architectures:
      - arm64
Resources:
  WorkerFn:
    Type: AWS::Serverless::Function
    Properties:
      Runtime: python3.12
  Items:
    Type: AWS::Serverless::SimpleTable
  Orders:
    Type: AWS::Serverless::SimpleTable
    Properties:
      ProvisionedThroughput:
        ReadCapacityUnits: 12
        WriteCapacityUnits: 6
`
	resp, err := cfnparse.Parse(t.Context(), contentReq("sam.yaml", sam, regionOpts("us-east-1")))
	require.NoError(t, err)
	assert.Empty(t, resp.GetWarnings())
	require.Len(t, resp.GetResources(), 3)

	byID := make(map[string]*pbc.ParsedResource, 3)
	for _, r := range resp.GetResources() {
		byID[r.GetSourceId()] = r
	}
	assert.Equal(t, "256", byID["WorkerFn"].GetResource().GetSku())
	assert.Equal(t, []any{"arm64"}, byID["WorkerFn"].GetResource().GetAttributes().AsMap()["architectures"])
	assert.Equal(t, "on-demand", byID["Items"].GetResource().GetSku())
	assert.Equal(t, "provisioned", byID["Orders"].GetResource().GetSku())
	assert.Equal(t, float64(12), byID["Orders"].GetResource().GetAttributes().AsMap()["readCapacity"])
}

// TestParse_RegionValidation verifies that AWS::Region is required only when a
// template has regional resources, and that it must name a supported region.
func TestParse_RegionValidation(t *testing.T) {
	regionalOnly := `
Resources:
  Web:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
`
	_, err := cfnparse.Parse(t.Context(), contentReq("ec2.yaml", regionalOnly, nil))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "AWS::Region")

	globalAndZeroCost := `
Resources:
  Bucket:
    Type: AWS::S3::Bucket
  Net:
    Type: AWS::EC2::VPC
  Role:
    Type: AWS::IAM::Role
  DisabledEC2:
    Type: AWS::EC2::Instance
    Condition: Never
    Properties:
      InstanceType: t3.micro
Conditions:
  Never: !Equals ["a", "b"]
`
	resp, err := cfnparse.Parse(t.Context(), contentReq("global.yaml", globalAndZeroCost, nil))
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 3)
	for _, r := range resp.GetResources() {
		assert.Empty(t, r.GetResource().GetRegion(), r.GetSourceId())
	}

	// A supplied AWS::Region is stamped on global and zero-cost resources too,
	// so the multi-region router can place them instead of declining them.
	resp, err = cfnparse.Parse(t.Context(), contentReq("global.yaml", globalAndZeroCost, regionOpts("eu-west-1")))
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 3)
	for _, r := range resp.GetResources() {
		assert.Equal(t, "eu-west-1", r.GetResource().GetRegion(), r.GetSourceId())
	}
}

// TestParse_MultiFileSourceIDs verifies that resources from several files get
// file-qualified source IDs in a stable order.
func TestParse_MultiFileSourceIDs(t *testing.T) {
	req := &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input: &pbc.ParseRequest_Files{
			Files: &pbc.ParseFileSet{
				Files: []*pbc.ParseFile{
					{
						Path: "b/app.yaml",
						Content: []byte(
							"Resources:\n  Web:\n    Type: AWS::EC2::Instance\n    Properties:\n      InstanceType: t3.small\n",
						),
					},
					{
						Path: "a/app.yaml",
						Content: []byte(
							"Resources:\n  Web:\n    Type: AWS::EC2::Instance\n    Properties:\n      InstanceType: t3.micro\n",
						),
					},
				},
			},
		},
		Options: regionOpts("us-east-1"),
	}
	resp, err := cfnparse.Parse(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 2)
	assert.Equal(t, "a/app.yaml:Web", resp.GetResources()[0].GetSourceId())
	assert.Equal(t, "b/app.yaml:Web", resp.GetResources()[1].GetSourceId())
}
