package cfnparse_test

import (
	"testing"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// TestEval_ParametersMappingsConditionsAndIntrinsics verifies that parameters,
// mappings, conditions, and the supported intrinsics resolve to the values
// CloudFormation would deploy, and that unresolvable conditions are warned.
func TestEval_ParametersMappingsConditionsAndIntrinsics(t *testing.T) {
	tmpl := `
AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Env:
    Type: String
    Default: dev
  InstanceFamily:
    Type: String
    Default: t3
  RuntimeParam:
    Type: String
Mappings:
  SizeByEnv:
    dev:
      size: micro
    prod:
      size: large
Conditions:
  IsProd: !Equals [!Ref Env, "prod"]
  IsNotProd: !Not [!Condition IsProd]
  BothTrue: !And [!Condition IsNotProd, !Equals ["x", "x"]]
  EitherTrue: !Or [!Condition IsProd, !Equals [!Ref Env, "dev"]]
  UnknownCond: !Equals [!Ref RuntimeParam, "yes"]
  CyclicA: !Condition CyclicB
  CyclicB: !Condition CyclicA
Resources:
  Primary:
    Type: AWS::EC2::Instance
    Condition: BothTrue
    Properties:
      InstanceType: !Sub
        - "${Fam}.${Sz}"
        - Fam: !Ref InstanceFamily
          Sz: !FindInMap [SizeByEnv, !Ref Env, size]
      Tenancy: !If [IsProd, "dedicated", !Ref "AWS::NoValue"]
      BlockDeviceMappings:
        - DeviceName: /dev/xvda
          Ebs:
            VolumeType: !Select [1, !Split [",", !Join [",", ["io2", "gp3"]]]]
            VolumeSize: !GetAtt OtherRes.Size
  DisabledReplica:
    Type: AWS::EC2::Instance
    Condition: IsProd
    Properties:
      InstanceType: t3.large
  ConditionalUnknown:
    Type: AWS::EC2::Volume
    Condition: UnknownCond
    Properties:
      VolumeType: gp3
      Size: 0
  CyclicCondVol:
    Type: AWS::EC2::Volume
    Condition: CyclicA
    Properties:
      VolumeType: gp2
      Size: 10
  OtherRes:
    Type: AWS::S3::Bucket
    Condition: EitherTrue
`
	opts, err := structpb.NewStruct(map[string]any{
		"parameters": map[string]any{
			"AWS::Region":    "us-east-1",
			"InstanceFamily": "t3a",
		},
	})
	require.NoError(t, err)

	resp, err := cfnparse.Parse(t.Context(), contentReq("eval.yaml", tmpl, opts))
	require.NoError(t, err)

	byID := make(map[string]*pbc.ParsedResource)
	for _, r := range resp.GetResources() {
		byID[r.GetSourceId()] = r
	}

	// Primary is included; DisabledReplica (Condition: IsProd -> false) is omitted.
	assert.NotContains(t, byID, "DisabledReplica")
	require.Contains(t, byID, "Primary")
	require.Contains(t, byID, "ConditionalUnknown")
	require.Contains(t, byID, "CyclicCondVol")
	require.Contains(t, byID, "OtherRes")

	primary := byID["Primary"]
	assert.Equal(t, "t3a.micro", primary.GetResource().GetSku())
	attrs := primary.GetResource().GetAttributes().AsMap()
	assert.Equal(t, "t3a.micro", attrs["instanceType"])
	// AWS::NoValue omitted tenancy without marking it unknown.
	assert.NotContains(t, attrs, "tenancy")
	assert.NotContains(t, primary.GetUnknownProperties(), "tenancy")
	// rootBlockDevice.volumeType resolved via Join+Split+Select; volumeSize was Fn::GetAtt -> unknown & absent.
	rbd, ok := attrs["rootBlockDevice"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "gp3", rbd["volumeType"])
	assert.NotContains(t, rbd, "volumeSize")
	assert.Equal(t, []string{"rootBlockDevice.volumeSize"}, primary.GetUnknownProperties())

	// Legitimate zero size is preserved on ConditionalUnknown.
	condVol := byID["ConditionalUnknown"]
	assert.Equal(t, float64(0), condVol.GetResource().GetAttributes().AsMap()["size"])

	// Verify warnings: resource_skipped for DisabledReplica, condition_unresolved for ConditionalUnknown and CyclicCondVol.
	warnCodes := make(map[string]string)
	for _, w := range resp.GetWarnings() {
		warnCodes[w.GetSourceId()] = w.GetCode()
	}
	assert.Equal(t, cfnparse.WarningResourceSkipped, warnCodes["DisabledReplica"])
	assert.Equal(t, cfnparse.WarningConditionUnresolved, warnCodes["ConditionalUnknown"])
	assert.Equal(t, cfnparse.WarningConditionUnresolved, warnCodes["CyclicCondVol"])
}

// TestEval_PreservesZeroFalseEmptyAndRejectsDynamicRefs verifies that zero,
// false, and empty values are kept as given, while dynamic references and
// imports are reported unknown instead of priced.
func TestEval_PreservesZeroFalseEmptyAndRejectsDynamicRefs(t *testing.T) {
	tmpl := `
Resources:
  DB:
    Type: AWS::RDS::DBInstance
    Properties:
      DBInstanceClass: db.t3.micro
      Engine: ""
      MultiAZ: false
      AllocatedStorage: 0
      EngineVersion: "{{resolve:ssm:/app/pg-version:1}}"
      LicenseModel: !ImportValue SharedLicense
  EIP:
    Type: AWS::EC2::EIP
    Properties:
      InstanceId: !Ref MissingParam
  Bucket:
    Type: AWS::S3::Bucket
    Properties:
      StorageClass: !Sub "STAND${MissingVar}"
Parameters:
  MissingParam:
    Type: String
`
	resp, err := cfnparse.Parse(t.Context(), contentReq("falsy.yaml", tmpl, regionOpts("us-east-1")))
	require.NoError(t, err)

	byID := make(map[string]*pbc.ParsedResource)
	for _, r := range resp.GetResources() {
		byID[r.GetSourceId()] = r
	}

	db := byID["DB"]
	require.NotNil(t, db)
	dbAttrs := db.GetResource().GetAttributes().AsMap()
	assert.Equal(t, "", dbAttrs["engine"])
	assert.Equal(t, false, dbAttrs["multiAz"])
	assert.Equal(t, float64(0), dbAttrs["allocatedStorage"])
	assert.NotContains(t, dbAttrs, "engineVersion")
	assert.NotContains(t, dbAttrs, "licenseModel")
	assert.Equal(t, []string{"engineVersion", "licenseModel"}, db.GetUnknownProperties())

	eip := byID["EIP"]
	assert.Equal(t, []string{"instance"}, eip.GetUnknownProperties())
	assert.Empty(t, eip.GetResource().GetAttributes().AsMap())

	bucket := byID["Bucket"]
	assert.Equal(t, []string{"storageClass"}, bucket.GetUnknownProperties())
	assert.Empty(t, bucket.GetResource().GetAttributes().AsMap())
}
