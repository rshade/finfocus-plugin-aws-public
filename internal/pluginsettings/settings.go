// Package pluginsettings declares the environment variables this plugin reads,
// so GetPluginInfo can advertise them to the host as PluginSetting entries.
//
// Each entry names the variable the host injects and mirrors the default the
// reading code applies. The plugin reads no credentials, so no entry is
// required or secret.
package pluginsettings

import (
	"fmt"
	"strconv"
	"strings"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

// defaultOff is the default for boolean settings that are disabled unless set.
const defaultOff = "false"

// SupportUpgradeHorizonEnv configures when to recommend a support upgrade.
const SupportUpgradeHorizonEnv = "FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS"

// DefaultSupportUpgradeHorizonDays is the default lookahead for standard support deadlines.
const DefaultSupportUpgradeHorizonDays = 90

// SupportPolicyEnv turns on the extended-support policy rule and sets the
// severity of a failure. It is off by default.
const SupportPolicyEnv = "FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY"

// Support policy values, in the order the setting advertises them.
const (
	SupportPolicyOff       = "off"
	SupportPolicyAdvisory  = "advisory"
	SupportPolicyMandatory = "mandatory"
)

// ParseSupportPolicy reads a SupportPolicyEnv value, trimmed and in any case.
// An empty value and "off" return POLICY_SEVERITY_UNSPECIFIED, which means the
// policy source is not served. Any other unknown value is an error naming the
// variable and the valid values, so a misspelled value never silently turns
// the rule off.
func ParseSupportPolicy(raw string) (pbc.PolicySeverity, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", SupportPolicyOff:
		return pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, nil
	case SupportPolicyAdvisory:
		return pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY, nil
	case SupportPolicyMandatory:
		return pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY, nil
	default:
		return pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, fmt.Errorf(
			"%s=%q is not valid; use one of: %s, %s, %s",
			SupportPolicyEnv, raw, SupportPolicyOff, SupportPolicyAdvisory, SupportPolicyMandatory)
	}
}

// Region returns the settings read by a region-specific plugin binary.
// Every call returns fresh messages, so callers may keep or modify the result.
func Region() []*pbc.PluginSetting {
	settings := []*pbc.PluginSetting{
		{
			Key:          "max_batch_size",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_INT,
			DefaultValue: "100",
			Env:          "FINFOCUS_MAX_BATCH_SIZE",
			Description:  "Maximum resources per GetRecommendations batch. Values above 100 are capped to 100.",
		},
		{
			Key:          "strict_validation",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_BOOL,
			DefaultValue: defaultOff,
			Env:          "FINFOCUS_STRICT_VALIDATION",
			Description:  "Fail a recommendations batch on the first invalid resource instead of skipping it.",
		},
	}
	return append(settings, shared()...)
}

// Router returns the settings read by the multi-region router binary.
// Every call returns fresh messages, so callers may keep or modify the result.
func Router() []*pbc.PluginSetting {
	settings := []*pbc.PluginSetting{
		{
			Key:          "offline",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_BOOL,
			DefaultValue: defaultOff,
			Env:          "FINFOCUS_PLUGIN_OFFLINE",
			Description:  "Disable runtime download of region binaries. Only region binaries already on disk are used.",
		},
		{
			Key:          "eager_warmup",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_BOOL,
			DefaultValue: "true",
			Env:          "FINFOCUS_PLUGIN_EAGER_WARMUP",
			Description:  "Start every available region binary at launch instead of on first request.",
		},
	}
	return append(settings, shared()...)
}

// shared returns settings available through either binary. The router passes
// the support upgrade horizon to its region children in their environment.
// Both binaries evaluate the support policy rule in their own process.
func shared() []*pbc.PluginSetting {
	return []*pbc.PluginSetting{
		{
			Key:          "log_level",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_ENUM,
			DefaultValue: "info",
			Env:          "FINFOCUS_LOG_LEVEL",
			EnumValues:   []string{"trace", "debug", "info", "warn", "error"},
			Description:  "Minimum severity written to the plugin's stderr log.",
		},
		{
			Key:          "web_enabled",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_BOOL,
			DefaultValue: defaultOff,
			Env:          "FINFOCUS_PLUGIN_WEB_ENABLED",
			Description:  "Serve gRPC-Web and Connect protocols for browser clients alongside gRPC.",
		},
		{
			Key:         "cors_allowed_origins",
			Type:        pbc.PluginSettingType_PLUGIN_SETTING_TYPE_STRING,
			Env:         "FINFOCUS_CORS_ALLOWED_ORIGINS",
			Description: "Comma-separated CORS origins, or * for all. Applies only when web serving is enabled.",
		},
		{
			Key:          "cors_allow_credentials",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_BOOL,
			DefaultValue: defaultOff,
			Env:          "FINFOCUS_CORS_ALLOW_CREDENTIALS",
			Description:  "Allow credentialed CORS requests. Startup fails if combined with a * origin.",
		},
		{
			Key:          "cors_max_age",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_INT,
			DefaultValue: "86400",
			Env:          "FINFOCUS_CORS_MAX_AGE",
			Description:  "CORS preflight cache duration in seconds. Applies only when web serving is enabled.",
		},
		{
			Key:          "health_endpoint",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_BOOL,
			DefaultValue: defaultOff,
			Env:          "FINFOCUS_PLUGIN_HEALTH_ENDPOINT",
			Description:  "Expose an HTTP health endpoint. Applies only when web serving is enabled.",
		},
		{
			Key:          "support_upgrade_horizon_days",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_INT,
			DefaultValue: strconv.Itoa(DefaultSupportUpgradeHorizonDays),
			Env:          SupportUpgradeHorizonEnv,
			Description:  "Lookahead in days for support upgrade recommendations and the extended-support policy rule. Zero limits both to resources already in extended support.",
		},
		{
			Key:          "support_policy",
			Type:         pbc.PluginSettingType_PLUGIN_SETTING_TYPE_ENUM,
			DefaultValue: SupportPolicyOff,
			Env:          SupportPolicyEnv,
			EnumValues:   []string{SupportPolicyOff, SupportPolicyAdvisory, SupportPolicyMandatory},
			Description:  "Serve the aws-extended-support policy rule with this failure severity. Off serves no policy source.",
		},
	}
}
