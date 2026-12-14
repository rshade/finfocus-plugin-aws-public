package plugin

import (
	"context"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// Compile-time check that AWSPublicPlugin implements pluginsdk.CostParseProvider.
var _ pluginsdk.CostParseProvider = (*AWSPublicPlugin)(nil)

// Parse parses CloudFormation and supported AWS SAM templates into canonical
// ResourceDescriptor entries and structured warnings without calculating costs.
func (p *AWSPublicPlugin) Parse(
	ctx context.Context,
	req *pbc.ParseRequest,
) (*pbc.ParseResponse, error) {
	start := time.Now()
	traceID := p.getTraceID(ctx)

	resp, err := cfnparse.Parse(ctx, req)
	if err != nil {
		p.logErrorWithID(traceID, "Parse", err, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
		return nil, err
	}

	p.traceLogger(traceID, "Parse").Info().
		Str("format", req.GetFormat()).
		Int("resources", len(resp.GetResources())).
		Int("warnings", len(resp.GetWarnings())).
		Int64(pluginsdk.FieldDurationMs, time.Since(start).Milliseconds()).
		Msg("template parsed")

	return resp, nil
}
