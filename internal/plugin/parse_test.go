package plugin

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
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

func newTestConformanceCFNRequests(t *testing.T) (*pbc.ParseRequest, *pbc.ParseRequest) {
	t.Helper()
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
	return contentReq, pathReq
}

// TestCostParse_PluginConformance runs the finfocus-spec CostParse conformance
// suite against the region plugin, in content and path input modes.
func TestCostParse_PluginConformance(t *testing.T) {
	p := NewAWSPublicPlugin("us-east-1", "test", newMockPricingClient("us-east-1", currencyUSD), zerolog.Nop())
	contentReq, pathReq := newTestConformanceCFNRequests(t)

	plugintesting.RunCostParseConformance(t, p, plugintesting.CostParseConformanceConfig{
		Limits:         *cfnparse.Limits(),
		ValidRequest:   contentReq,
		ContentRequest: contentReq,
		PathRequest:    pathReq,
	})
}

// TestCostParse_PluginGetPluginInfoAdvertisesCapability verifies that the region
// plugin advertises the CostParse capability with the cfn format, both input
// modes, and the parser's input size limit.
func TestCostParse_PluginGetPluginInfoAdvertisesCapability(t *testing.T) {
	p := NewAWSPublicPlugin("us-east-1", "test", newMockPricingClient("us-east-1", currencyUSD), zerolog.Nop())
	resp, err := p.GetPluginInfo(context.Background(), &pbc.GetPluginInfoRequest{})
	require.NoError(t, err)

	assert.Contains(t, resp.GetCapabilities(), pbc.PluginCapability_PLUGIN_CAPABILITY_COST_PARSE)
	limits, err := pluginsdk.ParseParseLimits(resp.GetMetadata())
	require.NoError(t, err)
	require.NotNil(t, limits)
	assert.Equal(t, []string{cfnparse.FormatCFN}, limits.Formats)
	assert.Equal(t, []string{cfnparse.InputModeContent, cfnparse.InputModePath}, limits.InputModes)
	assert.Equal(t, cfnparse.DefaultMaxInputBytes, limits.MaxInputBytes)
}
