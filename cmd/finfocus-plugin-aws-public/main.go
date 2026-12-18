package main

import (
	"context"
	"flag"
	"maps"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-aws-public/internal/plugin"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pluginid"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pluginsettings"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// version is the plugin version, set at build time via ldflags.
var version = "0.0.3"

// main is the entry point that delegates to run() and handles exit codes.
// This pattern ensures all defer statements execute properly before process exit.
func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

// run contains the main application logic, returning an error on failure.
// This function configures logging, initializes the pricing client and plugin instance,
// and runs the plugin server until a shutdown signal is received.
// It reads LOG_LEVEL and PORT from the environment, validates test-mode configuration,
// logs the AWS region returned by the pricing client, and performs a graceful shutdown on
// os.Interrupt or syscall.SIGTERM.
func run() error {
	// Parse CLI flags (registers SDK's --port flag and populates it)
	flag.Parse()

	// Parse log level from environment using SDK (FINFOCUS_LOG_LEVEL > LOG_LEVEL > info)
	level := zerolog.InfoLevel
	if lvl := pluginsdk.GetLogLevel(); lvl != "" {
		if parsed, err := zerolog.ParseLevel(lvl); err == nil {
			level = parsed
		}
	}

	// Create logger using SDK utility (outputs JSON to stderr)
	logger := pluginsdk.NewPluginLogger(pluginid.Name, version, level, nil)

	// Validate test mode env var at startup (logs warning for invalid values)
	plugin.ValidateTestModeEnv(logger)

	// Initialize pricing client
	pricingClient, err := pricing.NewClient(logger)
	if err != nil {
		logger.Error().Err(err).Msg("failed to initialize pricing client")
		return err
	}
	region := pricingClient.Region()

	// Log startup with region info (US3: Plugin Startup Logging)
	logger.Info().
		Str("aws_region", region).
		Msg("plugin started")

	// Determine port with SDK fallback (CLI --port > FINFOCUS_PLUGIN_PORT > PORT > ephemeral)
	// Priority 1: --port CLI flag
	port := pluginsdk.ParsePortFlag()

	if port == 0 {
		// Priority 2: FINFOCUS_PLUGIN_PORT environment variable
		port = pluginsdk.GetPort()
	}

	if port == 0 {
		// Priority 3: Backward compatibility Generic PORT environment variable
		port = parseDeprecatedPort(logger)
	}

	// Log port source for troubleshooting
	if port > 0 {
		logger.Debug().Int("port", port).Msg("using configured port")
	} else {
		logger.Debug().Msg("using ephemeral port")
	}

	// Create plugin instance with logger
	awsPlugin := plugin.NewAWSPublicPlugin(region, version, pricingClient, logger)

	served, err := withSupportPolicy(awsPlugin, logger)
	if err != nil {
		return err
	}

	// Setup context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		logger.Info().Msg("received shutdown signal")
		cancel()
	}()

	// Check if web serving is enabled (for browser/testing access)
	webEnabled := strings.ToLower(os.Getenv("FINFOCUS_PLUGIN_WEB_ENABLED")) == "true"

	baseMeta := map[string]string{
		"region": region,
		"type":   "public-pricing-fallback",
	}
	maps.Copy(baseMeta, cfnparse.ParseMetadata())

	// Serve using pluginsdk
	config := pluginsdk.ServeConfig{
		Plugin: served,
		Port:   port, // Use determined port (0 for ephemeral)
		// PluginInfo enables GetPluginInfo RPC for version negotiation with Core
		PluginInfo: &pluginsdk.PluginInfo{
			Name:        pluginid.Name,
			Version:     version, // Injected by GoReleaser via -X main.version
			SpecVersion: pluginsdk.SpecVersion,
			Providers:   []string{"aws"},
			Metadata:    plugin.PricingInfoMetadata(pricingClient, baseMeta),
			Settings:    pluginsettings.Region(),
		},
	}

	// Enable web serving if requested (supports browser access via connect-go)
	webConfig, err := parseWebConfig(webEnabled, logger)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to parse web configuration")
	}
	if webConfig.Enabled {
		config.Web = webConfig
		logger.Info().Msg("web serving enabled with multi-protocol support")
	}
	err = pluginsdk.Serve(ctx, config)
	if err != nil {
		logger.Error().Err(err).Msg("server error")
		return err
	}

	return nil
}

// parseDeprecatedPort reads the deprecated PORT environment variable and returns a valid port
// or 0 if not set / invalid. Logs appropriate deprecation and validation warnings.
func parseDeprecatedPort(logger zerolog.Logger) int {
	portStr := os.Getenv("PORT")
	if portStr == "" {
		return 0
	}

	logger.Warn().
		Str("env_var", "PORT").
		Str("replacement", "FINFOCUS_PLUGIN_PORT").
		Str("deprecated_since", "v0.0.8").
		Str("removal_version", "v0.1.0").
		Msg("PORT environment variable is deprecated since v0.0.8 and will be removed in v0.1.0. Please use FINFOCUS_PLUGIN_PORT instead.")

	portVal, err := strconv.Atoi(portStr)
	switch {
	case err == nil && portVal > 0 && portVal <= 65535:
		return portVal
	case err == nil:
		logger.Warn().
			Int("port", portVal).
			Msg("PORT environment variable value is out of valid range (1-65535), ignoring")
	default:
		logger.Warn().
			Str("port_raw", portStr).
			Err(err).
			Msg("failed to parse PORT environment variable, falling back to ephemeral mode")
	}

	return 0
}

// withSupportPolicy reads FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY and returns
// the value to serve. With the rule off it is awsPlugin itself, because the SDK
// registers PolicySourceService for any served value that implements
// EvaluatePolicies. With advisory or mandatory it is the wrapper that serves
// and advertises the rule. An invalid value is logged and returned, so startup
// fails instead of a typo silently turning the rule off.
func withSupportPolicy(awsPlugin *plugin.AWSPublicPlugin, logger zerolog.Logger) (pluginsdk.Plugin, error) {
	severity, err := pluginsettings.ParseSupportPolicy(os.Getenv(pluginsettings.SupportPolicyEnv))
	if err != nil {
		logger.Error().Err(err).Str("variable", pluginsettings.SupportPolicyEnv).Msg("invalid support policy setting")
		return nil, err
	}
	if severity == pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED {
		return awsPlugin, nil
	}
	logger.Info().
		Str("rule_id", plugin.SupportPolicyRuleID).
		Str("severity", severity.String()).
		Msg("support policy rule enabled")
	return plugin.NewSupportPolicySource(awsPlugin, severity), nil
}
