package router

import (
	"context"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-aws-public/internal/plugin"
)

// Compile-time check that the wrapper serves PolicySourceService.
var _ pluginsdk.PolicySourceProvider = (*PolicySource)(nil)

// PolicySource is the router with the aws-extended-support rule turned on.
// main serves it only when FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY is
// advisory or mandatory, so a router with the setting off registers and
// advertises no PolicySourceService.
//
// The rule takes no prices and support dates do not vary by region, so the
// router evaluates every resource in process, like Parse, and never launches
// or downloads a region binary for it.
type PolicySource struct {
	*Plugin

	severity    pbc.PolicySeverity
	horizonDays int
}

// NewPolicySource wraps r so that it serves the aws-extended-support rule,
// failing resources with severity when their standard support ends within
// horizonDays.
func NewPolicySource(r *Plugin, severity pbc.PolicySeverity, horizonDays int) *PolicySource {
	return &PolicySource{Plugin: r, severity: severity, horizonDays: horizonDays}
}

// EvaluatePolicies implements pluginsdk.PolicySourceProvider with
// plugin.EvaluateSupportPolicies at the current time.
func (p *PolicySource) EvaluatePolicies(
	ctx context.Context, req *pbc.EvaluatePoliciesRequest,
) (*pbc.EvaluatePoliciesResponse, error) {
	p.logger.Debug().
		Str("trace_id", p.getTraceID(ctx)).
		Int("resource_count", len(req.GetResources())).
		Msg("evaluating support policy")
	return plugin.EvaluateSupportPolicies(req, time.Now(), p.horizonDays, p.severity)
}

// GetPluginInfo returns the router's info with PLUGIN_CAPABILITY_POLICY_SOURCE
// added to its explicit capability list.
func (p *PolicySource) GetPluginInfo(
	ctx context.Context, req *pbc.GetPluginInfoRequest,
) (*pbc.GetPluginInfoResponse, error) {
	info, err := p.Plugin.GetPluginInfo(ctx, req)
	if err != nil {
		return nil, err
	}
	info.Capabilities = append(info.Capabilities, pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)
	return info, nil
}
