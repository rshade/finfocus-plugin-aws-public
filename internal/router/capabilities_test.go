package router

import (
	"context"
	"slices"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1/pbcconnect"
	"github.com/stretchr/testify/require"

	"github.com/rshade/finfocus-plugin-aws-public/internal/plugin"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pluginserver"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

type supportsChild struct {
	pbcconnect.UnimplementedCostSourceServiceHandler
}

// Supports simulates an older child that still advertises a stub.
func (supportsChild) Supports(context.Context, *pbc.SupportsRequest) (*pbc.SupportsResponse, error) {
	return &pbc.SupportsResponse{Supported: true, CapabilitiesEnum: []pbc.PluginCapability{
		pbc.PluginCapability_PLUGIN_CAPABILITY_PROJECTED_COSTS,
		pbc.PluginCapability_PLUGIN_CAPABILITY_BUDGETS,
	}}, nil
}

// TestServedCapabilities checks both production server configurations and the
// router's forwarding path, including a child with a different capability list.
func TestServedCapabilities(t *testing.T) {
	logger := zerolog.Nop()
	prices, err := pricing.NewClient(logger)
	require.NoError(t, err)
	region := plugin.NewAWSPublicPlugin("us-east-1", "test", prices, logger)
	router := NewPlugin("test", logger, t.TempDir(), true, nil)
	router.registry.children["us-east-1"] = &ChildProcess{
		region: "us-east-1", state: ChildStateReady, client: newTestChildClient(t, supportsChild{}),
	}
	const advisory = pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY
	for name, served := range map[string]pluginserver.Plugin{
		"region":        region,
		"router":        router,
		"region-policy": plugin.NewSupportPolicySource(region, advisory),
		"router-policy": NewPolicySource(router, advisory, 90),
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := pluginserver.Config(t.Context(), served)
			require.NoError(t, err)
			server := pluginsdk.NewServerWithOptions(cfg.Plugin, nil, &logger, cfg.PluginInfo)
			info, err := server.GetPluginInfo(t.Context(), &pbc.GetPluginInfoRequest{})
			require.NoError(t, err)
			require.ElementsMatch(t, info.GetCapabilities(), cfg.PluginInfo.Capabilities)
			require.Implements(t, (*pluginsdk.CostParseProvider)(nil), cfg.Plugin)
			require.Contains(t, cfg.PluginInfo.Capabilities, pbc.PluginCapability_PLUGIN_CAPABILITY_COST_PARSE)
			limits, err := pluginsdk.ParseParseLimits(cfg.PluginInfo.Metadata)
			require.NoError(t, err)
			require.Equal(t, cfnparse.Limits(), limits)
			_, policy := served.(pluginsdk.PolicySourceProvider)
			hasPolicy := slices.Contains(info.GetCapabilities(), pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)
			require.Equal(t, policy, hasPolicy)
			for provider, want := range map[string]bool{"aws": true, "azure": false} {
				t.Run(provider, func(t *testing.T) {
					resp, err := server.Supports(t.Context(), &pbc.SupportsRequest{Resource: &pbc.ResourceDescriptor{
						Provider: provider, ResourceType: "ec2", Sku: "t3.micro", Region: "us-east-1",
					}})
					require.NoError(t, err)
					require.Equal(t, want, resp.GetSupported())
					require.ElementsMatch(t, info.GetCapabilities(), resp.GetCapabilitiesEnum())
					require.NotContains(t, resp.GetCapabilitiesEnum(), pbc.PluginCapability_PLUGIN_CAPABILITY_BUDGETS)
					require.NotContains(
						t,
						resp.GetCapabilitiesEnum(),
						pbc.PluginCapability_PLUGIN_CAPABILITY_DISMISS_RECOMMENDATIONS,
					)
					require.True(t, resp.GetCapabilities()["supports_projected_costs"])
					require.NotContains(t, resp.GetCapabilities(), "supports_budgets")
					require.NotContains(t, resp.GetCapabilities(), "supports_dismiss_recommendations")
				})
			}
		})
	}
}
