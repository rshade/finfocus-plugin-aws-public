package router

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"

	"github.com/rshade/finfocus-plugin-aws-public/internal/plugin"
)

// newOfflineRouter returns a router with no region binaries on disk and
// downloads disabled, so any attempt to launch a child fails.
func newOfflineRouter(t *testing.T) *Plugin {
	t.Helper()
	return NewPlugin("test", zerolog.Nop(), t.TempDir(), true, nil)
}

// TestPolicySource_OffIsUnchanged verifies that the plain router, which main
// serves when FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY is unset or off,
// neither implements pluginsdk.PolicySourceProvider nor advertises
// PLUGIN_CAPABILITY_POLICY_SOURCE.
func TestPolicySource_OffIsUnchanged(t *testing.T) {
	r := newOfflineRouter(t)

	_, served := any(r).(pluginsdk.PolicySourceProvider)
	assert.False(t, served)

	info, err := r.GetPluginInfo(context.Background(), &pbc.GetPluginInfoRequest{})
	require.NoError(t, err)
	assert.NotContains(t, info.GetCapabilities(), pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)
}

// TestPolicySource_AdvertisesCapability verifies the wrapper adds
// PLUGIN_CAPABILITY_POLICY_SOURCE once, after the router's own list.
func TestPolicySource_AdvertisesCapability(t *testing.T) {
	r := newOfflineRouter(t)
	base, err := r.GetPluginInfo(context.Background(), &pbc.GetPluginInfoRequest{})
	require.NoError(t, err)

	info, err := NewPolicySource(r, pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY, 90).
		GetPluginInfo(context.Background(), &pbc.GetPluginInfoRequest{})
	require.NoError(t, err)
	want := append(slices.Clone(base.GetCapabilities()), pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)
	assert.Equal(t, want, info.GetCapabilities())
}

// TestPolicySource_MatchesRegionEvaluation verifies the router answers a mixed
// batch exactly as plugin.EvaluateSupportPolicies does, including resources in
// several regions, a resource with no region, a foreign provider, and an
// unknown version. The versions are past end of life, so the answer does not
// depend on the date the test runs.
func TestPolicySource_MatchesRegionEvaluation(t *testing.T) {
	req := &pbc.EvaluatePoliciesRequest{Resources: []*pbc.ResourceDescriptor{
		{Provider: "aws", ResourceType: "aws:eks/cluster:Cluster", Region: "us-east-1",
			Tags: map[string]string{"version": "1.31"}},
		{Provider: "aws", ResourceType: "aws:rds/instance:Instance", Region: "eu-west-1",
			Tags: map[string]string{"engine": "postgres", "engineVersion": "9.6.24"}},
		{Provider: "aws", ResourceType: "aws:rds/instance:Instance",
			Tags: map[string]string{"engine": "mysql"}},
		{Provider: "aws", ResourceType: "aws:s3/bucket:Bucket", Region: "us-west-2"},
		{Provider: "kubernetes", ResourceType: "kubernetes:apps/v1:Deployment"},
	}}
	severity := pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY

	got, err := NewPolicySource(newOfflineRouter(t), severity, 90).EvaluatePolicies(context.Background(), req)
	require.NoError(t, err)
	want, err := plugin.EvaluateSupportPolicies(req, time.Now(), 90, severity)
	require.NoError(t, err)
	assert.True(t, proto.Equal(want, got), "router %v\nregion %v", got, want)
}

// TestPolicySource_FullBatchLaunchesNoChild verifies that a 100-resource AWS
// batch across regions is answered in process. The router has no region
// binaries and downloads are off, so a child launch would fail the call.
func TestPolicySource_FullBatchLaunchesNoChild(t *testing.T) {
	r := newOfflineRouter(t)
	regions := []string{"us-east-1", "us-west-2", "eu-west-1", "ap-south-1"}
	resources := make([]*pbc.ResourceDescriptor, 100)
	for i := range resources {
		resources[i] = &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:eks/cluster:Cluster",
			Region:       regions[i%len(regions)],
			Tags:         map[string]string{"version": "1.31"},
		}
	}

	resp, err := NewPolicySource(r, pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY, 90).
		EvaluatePolicies(context.Background(), &pbc.EvaluatePoliciesRequest{Resources: resources})
	require.NoError(t, err)
	require.Len(t, resp.GetResults(), 100)
	for i, result := range resp.GetResults() {
		outcomes := result.GetEvaluation().GetOutcomes()
		require.Len(t, outcomes, 1, fmt.Sprintf("result %d", i))
		assert.Equal(t, pbc.PolicyOutcome_POLICY_OUTCOME_FAIL, outcomes[0].GetOutcome())
	}
	assert.Empty(t, r.registry.children)
}

// TestPolicySource_Conformance runs the finfocus-spec policy source
// conformance suite against the router's wrapper.
func TestPolicySource_Conformance(t *testing.T) {
	plugintesting.RunPolicySourceConformance(t,
		NewPolicySource(newOfflineRouter(t), pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY, 90))
}
