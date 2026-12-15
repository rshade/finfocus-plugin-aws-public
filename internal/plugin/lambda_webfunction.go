package plugin

import (
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

// lambdaWebFunctionDetail explains why a Lambda web function is $0 without
// usage. It bills active CPU and requests, not the GB-seconds of a function,
// and the plan carries no usage figures to price or to estimate carbon from.
const lambdaWebFunctionDetail = "Lambda web functions are usage-based: they bill active CPU time and requests. " +
	"No usage is known at plan time, so the estimate is $0/month until actual cost is available. " +
	"Carbon estimate not available."

// estimateLambdaWebFunction returns the $0 usage row for a Lambda web function.
// It never reads the Lambda function rate card, because that rate is per GB-second.
func (p *AWSPublicPlugin) estimateLambdaWebFunction(
	traceID string,
	resource *pbc.ResourceDescriptor,
) *pbc.GetProjectedCostResponse {
	p.logger.Debug().
		Str(pluginsdk.FieldTraceID, traceID).
		Str("original_resource_type", resource.GetResourceType()).
		Msg("Lambda web function estimated as usage-based")

	return &pbc.GetProjectedCostResponse{
		CostPerMonth:  0,
		UnitPrice:     0,
		Currency:      currencyUSD,
		BillingDetail: lambdaWebFunctionDetail,
	}
}

// lambdaWebFunctionPricingSpec describes how a Lambda web function is billed.
// The rate is 0 because the billed usage is unknown at plan time.
func lambdaWebFunctionPricingSpec(resource *pbc.ResourceDescriptor) *pbc.PricingSpec {
	return &pbc.PricingSpec{
		Provider:     resource.GetProvider(),
		ResourceType: resource.GetResourceType(),
		Sku:          resource.GetSku(),
		Region:       resource.GetRegion(),
		BillingMode:  billingModeUsageBased,
		RatePerUnit:  0,
		Currency:     currencyUSD,
		Description:  lambdaWebFunctionDetail,
		Source:       sourceAWSPublic,
		Assumptions:  []string{"Active CPU time and request charges depend on usage, which is not known at plan time"},
	}
}
