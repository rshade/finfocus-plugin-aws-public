package router

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// TestCostParse_RouterConformanceAndLocalExecution verifies that the router
// parses templates in process, with no region binary available, and passes the
// CostParse conformance suite.
func TestCostParse_RouterConformanceAndLocalExecution(t *testing.T) {
	// Empty binaryDir + offline=true proves Parse executes in-process without launching a child binary.
	r := NewPlugin("1.0.0", zerolog.Nop(), t.TempDir(), true, nil)

	tmpl := `
AWSTemplateFormatVersion: "2010-09-09"
Resources:
  WebServer:
    Type: AWS::EC2::Instance
    Properties:
      InstanceType: t3.micro
      Tenancy: !ImportValue SharedTenancy
  AppBucket:
    Type: AWS::S3::Bucket
`
	opts, err := structpb.NewStruct(map[string]any{
		"parameters": map[string]any{
			"AWS::Region": "us-east-1",
		},
	})
	require.NoError(t, err)

	contentReq := &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input: &pbc.ParseRequest_Files{
			Files: &pbc.ParseFileSet{
				Files: []*pbc.ParseFile{
					{Path: "stack.yaml", Content: []byte(tmpl)},
				},
			},
		},
		Options: opts,
	}

	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "stack.yaml"), []byte(tmpl), 0o600))
	pathReq := &pbc.ParseRequest{
		Format:  cfnparse.FormatCFN,
		Input:   &pbc.ParseRequest_RootPath{RootPath: root},
		Options: opts,
	}

	plugintesting.RunCostParseConformance(t, r, plugintesting.CostParseConformanceConfig{
		Limits:         *cfnparse.Limits(),
		ValidRequest:   contentReq,
		ContentRequest: contentReq,
		PathRequest:    pathReq,
	})
}

// TestCostParse_RouterGetPluginInfoAdvertisesCapability verifies that the router
// advertises the CostParse capability with the cfn format, both input modes,
// and the parser's input size limit.
func TestCostParse_RouterGetPluginInfoAdvertisesCapability(t *testing.T) {
	r := NewPlugin("1.0.0", zerolog.Nop(), t.TempDir(), true, nil)
	resp, err := r.GetPluginInfo(context.Background(), &pbc.GetPluginInfoRequest{})
	require.NoError(t, err)

	assert.Contains(t, resp.GetCapabilities(), pbc.PluginCapability_PLUGIN_CAPABILITY_COST_PARSE)
	limits, err := pluginsdk.ParseParseLimits(resp.GetMetadata())
	require.NoError(t, err)
	require.NotNil(t, limits)
	assert.Equal(t, []string{cfnparse.FormatCFN}, limits.Formats)
	assert.Equal(t, []string{cfnparse.InputModeContent, cfnparse.InputModePath}, limits.InputModes)
	assert.Equal(t, cfnparse.DefaultMaxInputBytes, limits.MaxInputBytes)
}

// TestCostParse_RouterPlacesGlobalAndZeroCostResources verifies that resources
// the parser classifies as global or zero-cost still reach a region child.
//
// The regional binary falls back to its own region for S3, IAM, and zero-cost
// types, but the router has no such fallback and declines any descriptor
// without a region. Parsing a template with AWS::Region must therefore stamp
// that region on every resource, or a CloudFormation stack prices on a
// single-region deployment but not through the router.
//
// Test workflow:
//  1. Parses S3, VPC, and IAM resources with AWS::Region set to us-east-1
//  2. Asserts every parsed descriptor carries us-east-1
//  3. Calls Supports on each and asserts it is routed to the us-east-1 child
//     (Unavailable, since offline mode has no child binary) rather than
//     declined with the "region required" reason
func TestCostParse_RouterPlacesGlobalAndZeroCostResources(t *testing.T) {
	r := NewPlugin("1.0.0", zerolog.Nop(), t.TempDir(), true, nil)

	tmpl := `
Resources:
  AppBucket:
    Type: AWS::S3::Bucket
  Net:
    Type: AWS::EC2::VPC
  Role:
    Type: AWS::IAM::Role
`
	opts, err := structpb.NewStruct(map[string]any{
		"parameters": map[string]any{"AWS::Region": "us-east-1"},
	})
	require.NoError(t, err)

	resp, err := r.Parse(t.Context(), &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input: &pbc.ParseRequest_Files{
			Files: &pbc.ParseFileSet{
				Files: []*pbc.ParseFile{{Path: "stack.yaml", Content: []byte(tmpl)}},
			},
		},
		Options: opts,
	})
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 3)

	for _, parsed := range resp.GetResources() {
		assert.Equal(t, "us-east-1", parsed.GetResource().GetRegion(), parsed.GetSourceId())

		supportsResp, supportsErr := r.Supports(t.Context(), &pbc.SupportsRequest{Resource: parsed.GetResource()})
		assert.NotEqual(t, regionRequiredReason, supportsResp.GetReason(), parsed.GetSourceId())
		assert.Equal(t, codes.Unavailable, status.Code(supportsErr), parsed.GetSourceId())
	}
}
