// Package pluginserver configures the SDK for the region and router binaries.
package pluginserver

import (
	"context"
	"fmt"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

// Plugin supplies the metadata for the exact value registered with the SDK.
type Plugin interface {
	pluginsdk.Plugin
	pluginsdk.PluginInfoProvider
}

// Config builds the shared server configuration after optional policy wrapping.
func Config(ctx context.Context, served Plugin) (pluginsdk.ServeConfig, error) {
	info, err := served.GetPluginInfo(ctx, &pbc.GetPluginInfoRequest{})
	if err != nil {
		return pluginsdk.ServeConfig{}, fmt.Errorf("read plugin info: %w", err)
	}
	return pluginsdk.ServeConfig{
		Plugin: served,
		PluginInfo: &pluginsdk.PluginInfo{
			Name:         info.GetName(),
			Version:      info.GetVersion(),
			SpecVersion:  info.GetSpecVersion(),
			Providers:    info.GetProviders(),
			Metadata:     info.GetMetadata(),
			Capabilities: info.GetCapabilities(),
			Settings:     info.GetSettings(),
		},
	}, nil
}
