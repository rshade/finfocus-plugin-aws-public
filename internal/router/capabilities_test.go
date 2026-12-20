package router

import (
	"context"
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
	const dryRun = pbc.PluginCapability_PLUGIN_CAPABILITY_DRY_RUN
	const policy = pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE
	t.Run("region/off", func(t *testing.T) {
		checkCapabilities(t, region)
	})
	t.Run("router/off", func(t *testing.T) {
		checkCapabilities(t, router, dryRun)
	})
	for mode, severity := range map[string]pbc.PolicySeverity{
		"advisory":  pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY,
		"mandatory": pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY,
	} {
		t.Run("region/"+mode, func(t *testing.T) {
			checkCapabilities(t, plugin.NewSupportPolicySource(region, severity), policy)
		})
		t.Run("router/"+mode, func(t *testing.T) {
			checkCapabilities(t, NewPolicySource(router, severity, 90), dryRun, policy)
		})
	}
}

func checkCapabilities(t *testing.T, served pluginserver.Plugin, extra ...pbc.PluginCapability) {
	t.Helper()
	// Keep the expected set independent of the production capability builders.
	want := append([]pbc.PluginCapability{
		pbc.PluginCapability_PLUGIN_CAPABILITY_PROJECTED_COSTS,
		pbc.PluginCapability_PLUGIN_CAPABILITY_ACTUAL_COSTS,
		pbc.PluginCapability_PLUGIN_CAPABILITY_PRICING_SPEC,
		pbc.PluginCapability_PLUGIN_CAPABILITY_ESTIMATE_COST,
		pbc.PluginCapability_PLUGIN_CAPABILITY_RECOMMENDATIONS,
		pbc.PluginCapability_PLUGIN_CAPABILITY_RESOLVE_RESOURCE_TYPES,
		pbc.PluginCapability_PLUGIN_CAPABILITY_COST_PARSE,
	}, extra...)
	legacy := make(map[string]bool, len(want))
	for _, capability := range want {
		key := pluginsdk.CapabilityToLegacyName(capability)
		require.NotEmpty(t, key, capability.String())
		legacy[key] = true
	}
	logger := zerolog.Nop()
	cfg, err := pluginserver.Config(t.Context(), served)
	require.NoError(t, err)
	require.ElementsMatch(
		t,
		want,
		cfg.PluginInfo.Capabilities,
		"expected %v, got %v",
		want,
		cfg.PluginInfo.Capabilities,
	)
	require.Implements(t, (*pluginsdk.CostParseProvider)(nil), cfg.Plugin)
	limits, err := pluginsdk.ParseParseLimits(cfg.PluginInfo.Metadata)
	require.NoError(t, err)
	require.Equal(t, cfnparse.Limits(), limits)

	server := pluginsdk.NewServerWithOptions(cfg.Plugin, nil, &logger, cfg.PluginInfo)
	info, err := server.GetPluginInfo(t.Context(), &pbc.GetPluginInfoRequest{})
	require.NoError(t, err)
	require.ElementsMatch(t, want, info.GetCapabilities(), "expected %v, got %v", want, info.GetCapabilities())
	for provider, supported := range map[string]bool{"aws": true, "azure": false} {
		t.Run(provider, func(t *testing.T) {
			resp, err := server.Supports(t.Context(), &pbc.SupportsRequest{Resource: &pbc.ResourceDescriptor{
				Provider: provider, ResourceType: "ec2", Sku: "t3.micro", Region: "us-east-1",
			}})
			require.NoError(t, err)
			require.Equal(t, supported, resp.GetSupported())
			require.ElementsMatch(
				t,
				want,
				resp.GetCapabilitiesEnum(),
				"expected %v, got %v",
				want,
				resp.GetCapabilitiesEnum(),
			)
			require.Equal(t, legacy, resp.GetCapabilities())
		})
	}
}
