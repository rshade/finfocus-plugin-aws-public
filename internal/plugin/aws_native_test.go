package plugin

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
)

// awsNativeDescriptorsFile holds the descriptors FinFocus core sends for a
// genuine pulumi preview of testdata/aws_native/native.Pulumi.yaml
// (aws-native v1.89.0) and classic.Pulumi.yaml (aws v7.51.1). Core maps the
// aws-native provider to "aws" but keeps the aws-native type token, so this
// plugin receives the token unchanged. Do not hand-edit: regenerate from a
// preview (see testdata/aws_native/README.md).
const awsNativeDescriptorsFile = "testdata/aws_native/core_descriptors.json"

func loadAWSNativeDescriptors(t *testing.T) map[string]*pbc.ResourceDescriptor {
	t.Helper()
	raw, err := os.ReadFile(awsNativeDescriptorsFile)
	require.NoError(t, err)
	var byType map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &byType))
	out := make(map[string]*pbc.ResourceDescriptor, len(byType))
	for resourceType, body := range byType {
		d := &pbc.ResourceDescriptor{}
		require.NoError(t, protojson.Unmarshal(body, d), resourceType)
		out[resourceType] = d
	}
	return out
}

const (
	awsNativeLambdaRequestRate  = 0.0000002
	awsNativeLambdaGBSecondRate = 0.0000166667
)

func newAWSNativePlugin() *AWSPublicPlugin {
	mock := newMockPricingClient("us-east-1", "USD")
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	mock.ebsPrices["gp3"] = 0.08
	// Distinct rates per engine and storage type, so a native path that picks
	// a different default than the classic path cannot match by accident.
	mock.rdsInstancePrices["db.t3.micro/MySQL"] = 0.017
	mock.rdsInstancePrices["db.t3.micro/PostgreSQL"] = 0.018
	mock.rdsStoragePrices["gp2"] = 0.115
	mock.rdsStoragePrices["gp3"] = 0.08
	mock.ebsPrices["gp2"] = 0.10
	// Real Lambda rates, so a WebFunction or IAM role misrouted to Lambda
	// returns a rate instead of hiding behind a pricing-unavailable $0.
	mock.lambdaPrices["request"] = awsNativeLambdaRequestRate
	mock.lambdaPrices["gb-second"] = awsNativeLambdaGBSecondRate
	return NewAWSPublicPlugin("us-east-1", "test", mock, zerolog.Nop())
}

// TestAWSNative_PricesLikeClassicTwin checks that an aws-native resource is
// priced exactly like the classic aws resource with the same configuration.
// The classic half is checked first, so two declines or two zeros cannot
// pass as equal.
func TestAWSNative_PricesLikeClassicTwin(t *testing.T) {
	descriptors := loadAWSNativeDescriptors(t)
	plugin := newAWSNativePlugin()

	twins := []struct{ native, classic string }{
		{"aws-native:ec2:Instance", "aws:ec2/instance:Instance"},
		{"aws-native:ec2:Volume", "aws:ebs/volume:Volume"},
		{"aws-native:rds:DbInstance", "aws:rds/instance:Instance"},
	}
	for _, tc := range twins {
		t.Run(tc.native, func(t *testing.T) {
			classic, native := descriptors[tc.classic], descriptors[tc.native]
			require.NotNil(t, classic)
			require.NotNil(t, native)

			classicSupports, err := plugin.Supports(t.Context(), &pbc.SupportsRequest{Resource: classic})
			require.NoError(t, err)
			require.True(t, classicSupports.GetSupported(), "guard: classic twin %s must be supported: %s",
				tc.classic, classicSupports.GetReason())
			classicCost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: classic})
			require.NoError(t, err)
			require.Positive(t, classicCost.GetCostPerMonth(),
				"guard: classic twin %s must price above zero", tc.classic)

			nativeSupports, err := plugin.Supports(t.Context(), &pbc.SupportsRequest{Resource: native})
			require.NoError(t, err)
			require.True(t, nativeSupports.GetSupported(), "%s: %s", tc.native, nativeSupports.GetReason())
			nativeCost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: native})
			require.NoError(t, err)

			assert.InDelta(t, classicCost.GetCostPerMonth(), nativeCost.GetCostPerMonth(), 1e-9)
			assert.InDelta(t, classicCost.GetUnitPrice(), nativeCost.GetUnitPrice(), 1e-9)
			assert.Equal(t, classicCost.GetCurrency(), nativeCost.GetCurrency())
		})
	}
}

// TestAWSNative_IAMRoleIsZeroCost checks that aws-native IAM takes the same
// zero-cost path as classic IAM instead of being declined. Matching the
// classic billing detail rules out any other supported $0, such as a role
// misrouted to Lambda.
func TestAWSNative_IAMRoleIsZeroCost(t *testing.T) {
	descriptors := loadAWSNativeDescriptors(t)
	plugin := newAWSNativePlugin()

	classic, native := descriptors["aws:iam/role:Role"], descriptors["aws-native:iam:Role"]
	require.NotNil(t, classic)
	require.NotNil(t, native)

	classicCost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: classic})
	require.NoError(t, err)
	require.Contains(t, classicCost.GetBillingDetail(), "IAM", "guard: classic role must take the IAM path")

	supports, err := plugin.Supports(t.Context(), &pbc.SupportsRequest{Resource: native})
	require.NoError(t, err)
	require.True(t, supports.GetSupported(), supports.GetReason())
	nativeCost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: native})
	require.NoError(t, err)
	assert.Zero(t, nativeCost.GetCostPerMonth())
	assert.Zero(t, nativeCost.GetUnitPrice())
	assert.Equal(t, classicCost.GetBillingDetail(), nativeCost.GetBillingDetail())
}

// TestAWSNative_WebFunctionIsAZeroUsageRow checks that a Lambda web
// function, which has no classic twin, is reported the way classic Lambda is
// without usage: supported, $0 a month, with a detail that says it is
// usage-based. It bills active CPU plus requests, not Lambda's GB-seconds,
// so no RPC may hand it a Lambda function rate.
func TestAWSNative_WebFunctionIsAZeroUsageRow(t *testing.T) {
	d := loadAWSNativeDescriptors(t)["aws-native:lambda:WebFunction"]
	require.NotNil(t, d)
	plugin := newAWSNativePlugin()

	supports, err := plugin.Supports(t.Context(), &pbc.SupportsRequest{Resource: d})
	require.NoError(t, err)
	require.True(t, supports.GetSupported(), supports.GetReason())

	lambdaRates := []float64{awsNativeLambdaRequestRate, awsNativeLambdaGBSecondRate}
	cost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: d})
	require.NoError(t, err)
	assert.Zero(t, cost.GetCostPerMonth())
	assert.Contains(t, strings.ToLower(cost.GetBillingDetail()), "usage-based")
	assert.NotContains(t, cost.GetBillingDetail(), "not supported")
	assert.NotContains(t, lambdaRates, cost.GetUnitPrice(), "projected cost must not use a Lambda function rate")

	spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: d})
	require.NoError(t, err)
	assert.NotContains(t, spec.GetSpec().GetDescription(), "not supported")
	assert.NotContains(t, lambdaRates, spec.GetSpec().GetRatePerUnit(),
		"pricing spec must not use a Lambda function rate")
}
