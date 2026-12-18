package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-aws-public/internal/plugin"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pluginsettings"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

// TestWithSupportPolicy verifies which plugin the region binary serves for
// each FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY value.
//
// The SDK registers PolicySourceService for any served value that implements
// EvaluatePolicies, so "off" must serve the plain plugin and "advisory" or
// "mandatory" the wrapper that advertises PLUGIN_CAPABILITY_POLICY_SOURCE and
// reports the configured severity. An invalid value must fail startup.
func TestWithSupportPolicy(t *testing.T) {
	logger := zerolog.Nop()
	pricingClient, err := pricing.NewClient(logger)
	if err != nil {
		t.Fatalf("pricing.NewClient: %v", err)
	}
	awsPlugin := plugin.NewAWSPublicPlugin("us-east-1", "test", pricingClient, logger)

	tests := []struct {
		value    string
		wantErr  bool
		severity pbc.PolicySeverity
	}{
		{value: "", severity: pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED},
		{value: "off", severity: pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED},
		{value: "advisory", severity: pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY},
		{value: "Mandatory", severity: pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY},
		{value: "bogus", wantErr: true},
	}
	for _, tt := range tests {
		t.Run("value="+tt.value, func(t *testing.T) {
			t.Setenv(pluginsettings.SupportPolicyEnv, tt.value)
			served, err := withSupportPolicy(awsPlugin, logger)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("withSupportPolicy(%q) returned no error", tt.value)
				}
				return
			}
			if err != nil {
				t.Fatalf("withSupportPolicy(%q): %v", tt.value, err)
			}
			assertServedPolicy(t, served, tt.severity)
		})
	}
}

func assertServedPolicy(t *testing.T, served pluginsdk.Plugin, severity pbc.PolicySeverity) {
	t.Helper()
	provider, isPolicySource := served.(pluginsdk.PolicySourceProvider)
	infoProvider, ok := served.(pluginsdk.PluginInfoProvider)
	if !ok {
		t.Fatalf("served %T does not provide plugin info", served)
	}
	info, err := infoProvider.GetPluginInfo(context.Background(), &pbc.GetPluginInfoRequest{})
	if err != nil {
		t.Fatalf("GetPluginInfo: %v", err)
	}
	advertised := slices.Contains(info.GetCapabilities(), pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)

	if severity == pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED {
		if isPolicySource || advertised {
			t.Fatalf("rule off: served %T is a policy source=%v, advertises it=%v", served, isPolicySource, advertised)
		}
		return
	}
	if !isPolicySource || !advertised {
		t.Fatalf("rule on: served %T is a policy source=%v, advertises it=%v", served, isPolicySource, advertised)
	}
	resp, err := provider.EvaluatePolicies(context.Background(), &pbc.EvaluatePoliciesRequest{
		Resources: []*pbc.ResourceDescriptor{{
			Provider:     "aws",
			ResourceType: "aws:eks/cluster:Cluster",
			Region:       "us-east-1",
			Tags:         map[string]string{"version": "1.31"},
		}},
	})
	if err != nil {
		t.Fatalf("EvaluatePolicies: %v", err)
	}
	outcomes := resp.GetResults()[0].GetEvaluation().GetOutcomes()
	if len(outcomes) != 1 {
		t.Fatalf("EKS 1.31 got %d outcomes, want 1", len(outcomes))
	}
	outcome := outcomes[0]
	if outcome.GetRuleId() != plugin.SupportPolicyRuleID || outcome.GetSeverity() != severity {
		t.Fatalf("outcome = %v, want rule %s with severity %v", outcome, plugin.SupportPolicyRuleID, severity)
	}
}

// TestWithSupportPolicy_Horizon verifies that the served rule uses
// FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS. RDS MySQL 9.7 stays in standard
// support until 2031-08-01, so the default 90-day horizon passes it, while a
// 36500-day horizon fails it and names that horizon in the message.
func TestWithSupportPolicy_Horizon(t *testing.T) {
	standardEnd := time.Date(2031, time.August, 1, 0, 0, 0, 0, time.UTC)
	if !time.Now().Before(standardEnd) {
		t.Skip("RDS MySQL 9.7 left standard support; pick a newer calendar version")
	}
	t.Setenv(pluginsettings.SupportPolicyEnv, "advisory")
	t.Setenv(pluginsettings.SupportUpgradeHorizonEnv, "36500")
	logger := zerolog.Nop()
	pricingClient, err := pricing.NewClient(logger)
	if err != nil {
		t.Fatalf("pricing.NewClient: %v", err)
	}
	// The region plugin reads the horizon when it is constructed.
	served, err := withSupportPolicy(plugin.NewAWSPublicPlugin("us-east-1", "test", pricingClient, logger), logger)
	if err != nil {
		t.Fatalf("withSupportPolicy: %v", err)
	}
	provider, ok := served.(pluginsdk.PolicySourceProvider)
	if !ok {
		t.Fatalf("served %T is not a policy source", served)
	}
	resp, err := provider.EvaluatePolicies(context.Background(), &pbc.EvaluatePoliciesRequest{
		Resources: []*pbc.ResourceDescriptor{{
			Provider:     "aws",
			ResourceType: "aws:rds/instance:Instance",
			Region:       "us-east-1",
			Tags:         map[string]string{"engine": "mysql", "engineVersion": "9.7.0"},
		}},
	})
	if err != nil {
		t.Fatalf("EvaluatePolicies: %v", err)
	}
	outcomes := resp.GetResults()[0].GetEvaluation().GetOutcomes()
	if len(outcomes) != 1 {
		t.Fatalf("RDS MySQL 9.7 got %d outcomes, want 1", len(outcomes))
	}
	if outcomes[0].GetOutcome() != pbc.PolicyOutcome_POLICY_OUTCOME_FAIL ||
		!strings.Contains(outcomes[0].GetMessage(), "36500-day") {
		t.Fatalf("outcome = %v, want FAIL within the 36500-day horizon", outcomes[0])
	}
}
