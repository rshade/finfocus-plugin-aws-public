// Package servertest checks SDK configuration shared by the two entry points.
package servertest

import (
	"testing"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/require"

	"github.com/rshade/finfocus-plugin-aws-public/internal/plugin"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pluginserver"
)

// AssertSupportPolicy checks discovery and evaluation after the command has
// applied its environment settings to the plugin.
func AssertSupportPolicy(t *testing.T, served pluginserver.Plugin, severity pbc.PolicySeverity) {
	t.Helper()
	cfg, err := pluginserver.Config(t.Context(), served)
	require.NoError(t, err)
	logger := zerolog.Nop()
	server := pluginsdk.NewServerWithOptions(cfg.Plugin, nil, &logger, cfg.PluginInfo)
	info, err := server.GetPluginInfo(t.Context(), &pbc.GetPluginInfoRequest{})
	require.NoError(t, err)
	// A foreign provider exercises SDK inheritance without launching a router child.
	resp, err := server.Supports(t.Context(), &pbc.SupportsRequest{Resource: &pbc.ResourceDescriptor{
		Provider: "azure", ResourceType: "ec2", Region: "us-east-1",
	}})
	require.NoError(t, err)
	require.False(t, resp.GetSupported())

	const policy = pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE
	provider, enabled := cfg.Plugin.(pluginsdk.PolicySourceProvider)
	if severity == pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED {
		require.False(t, enabled)
		require.NotContains(t, info.GetCapabilities(), policy)
		require.NotContains(t, resp.GetCapabilitiesEnum(), policy)
		require.NotContains(t, resp.GetCapabilities(), "supports_policy_source")
		return
	}
	require.True(t, enabled)
	require.Contains(t, info.GetCapabilities(), policy)
	require.Contains(t, resp.GetCapabilitiesEnum(), policy)
	require.True(t, resp.GetCapabilities()["supports_policy_source"])

	evaluation, err := provider.EvaluatePolicies(t.Context(), &pbc.EvaluatePoliciesRequest{
		Resources: []*pbc.ResourceDescriptor{{
			Provider: "aws", ResourceType: "aws:eks/cluster:Cluster", Region: "us-east-1",
			Tags: map[string]string{"version": "1.31"},
		}},
	})
	require.NoError(t, err)
	require.Len(t, evaluation.GetResults(), 1)
	outcomes := evaluation.GetResults()[0].GetEvaluation().GetOutcomes()
	require.Len(t, outcomes, 1)
	require.Equal(t, plugin.SupportPolicyRuleID, outcomes[0].GetRuleId())
	require.Equal(t, severity, outcomes[0].GetSeverity())
}
