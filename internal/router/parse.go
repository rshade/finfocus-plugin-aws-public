package router

import (
	"context"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// Compile-time check that Plugin implements pluginsdk.CostParseProvider.
var _ pluginsdk.CostParseProvider = (*Plugin)(nil)

// Parse parses CloudFormation and supported AWS SAM templates directly in the
// router without launching or delegating to any region-specific child binary.
func (r *Plugin) Parse(ctx context.Context, req *pbc.ParseRequest) (*pbc.ParseResponse, error) {
	return cfnparse.Parse(ctx, req)
}
