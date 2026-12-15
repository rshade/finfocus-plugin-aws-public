package plugin

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/rs/zerolog"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
)

const awsNativeHeuristicDescriptorsFile = "testdata/aws_native_heuristic/core_descriptors.json"

func loadDescriptorFixture(t *testing.T, path string) map[string]*pbc.ResourceDescriptor {
	t.Helper()
	raw, err := os.ReadFile(path)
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

// TestClassicAWSType checks the token rewrite: an aws-native token becomes its
// aws form, or its listed classic twin, while service overrides, declined
// tokens, classic tokens, and malformed tokens are returned unchanged.
func TestClassicAWSType(t *testing.T) {
	tests := []struct {
		name  string
		token string
		want  string
	}{
		{"generic rewrite", "aws-native:ec2:Instance", "aws:ec2/instance:Instance"},
		{
			"lowers only the first rune",
			"aws-native:ec2:VPCGatewayAttachment",
			"aws:ec2/vPCGatewayAttachment:VPCGatewayAttachment",
		},
		{"classic override renames the module", "aws-native:logs:LogGroup", "aws:cloudwatch/logGroup:LogGroup"},
		{"classic override renames the type", "aws-native:cloudwatch:Alarm", "aws:cloudwatch/metricAlarm:MetricAlarm"},
		{"service override keeps the token", "aws-native:lambda:WebFunction", "aws-native:lambda:WebFunction"},
		{"declined token keeps the token", "aws-native:dynamodb:Table", "aws-native:dynamodb:Table"},
		{"rewrite names the classic twin", "aws-native:rds:DbInstance", "aws:rds/instance:Instance"},
		{"volume names its ebs twin", "aws-native:ec2:Volume", "aws:ebs/volume:Volume"},
		{
			"unlisted type rewrites like any other",
			"aws-native:ec2:TransitGateway",
			"aws:ec2/transitGateway:TransitGateway",
		},
		{"classic token is unchanged", "aws:ec2/instance:Instance", "aws:ec2/instance:Instance"},
		{"bare service is unchanged", "ec2", "ec2"},
		{"missing resource is unchanged", "aws-native:ec2", "aws-native:ec2"},
		{"empty module is unchanged", "aws-native::Instance", "aws-native::Instance"},
		{"empty resource is unchanged", "aws-native:ec2:", "aws-native:ec2:"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, classicAWSType(tc.token))
		})
	}
}

// TestAWSNativeHeuristic_PricesLikeClassicTwin checks that each newly priced
// aws-native type costs exactly what its classic twin costs. The classic half
// is checked first. Hourly twins must price above zero; usage-based twins
// must name their billing detail, so a pair of silent zeros cannot match.
func TestAWSNativeHeuristic_PricesLikeClassicTwin(t *testing.T) {
	descriptors := loadDescriptorFixture(t, awsNativeHeuristicDescriptorsFile)
	plugin := newAWSNativeHeuristicPlugin()

	twins := []struct {
		native, classic string
		hourly          bool
	}{
		{"aws-native:ec2:NatGateway", "aws:ec2/natGateway:NatGateway", true},
		{"aws-native:ec2:Eip", "aws:ec2/eip:Eip", false},
		{"aws-native:s3:Bucket", "aws:s3/bucket:Bucket", false},
		{"aws-native:lambda:Function", "aws:lambda/function:Function", false},
		{"aws-native:eks:Cluster", "aws:eks/cluster:Cluster", true},
		{"aws-native:logs:LogGroup", "aws:cloudwatch/logGroup:LogGroup", false},
		{"aws-native:cloudwatch:Alarm", "aws:cloudwatch/metricAlarm:MetricAlarm", false},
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
			if tc.hourly {
				require.Positive(t, classicCost.GetCostPerMonth(),
					"guard: classic twin %s must price above zero", tc.classic)
			} else {
				require.NotEmpty(t, classicCost.GetBillingDetail(),
					"guard: classic twin %s must name its billing detail", tc.classic)
			}

			nativeSupports, err := plugin.Supports(t.Context(), &pbc.SupportsRequest{Resource: native})
			require.NoError(t, err)
			require.True(t, nativeSupports.GetSupported(), "%s: %s", tc.native, nativeSupports.GetReason())
			nativeCost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: native})
			require.NoError(t, err)

			assert.InDelta(t, classicCost.GetCostPerMonth(), nativeCost.GetCostPerMonth(), 1e-9)
			assert.InDelta(t, classicCost.GetUnitPrice(), nativeCost.GetUnitPrice(), 1e-9)
			assert.Equal(t, classicCost.GetCurrency(), nativeCost.GetCurrency())
			assert.Equal(t, classicCost.GetBillingDetail(), nativeCost.GetBillingDetail())
		})
	}
}

// TestAWSNativeHeuristic_EstimateCostMatchesClassicTwin checks that EstimateCost
// prices each native token like its classic twin. EstimateCost prices only EC2
// instances and EBS volumes; every other type returns $0 on both sides, so only
// those two can tell a missing rewrite apart. The Lambda web function has no
// classic twin and must be refused rather than priced.
func TestAWSNativeHeuristic_EstimateCostMatchesClassicTwin(t *testing.T) {
	plugin := newAWSNativeHeuristicPlugin()
	twins := []struct {
		native, classic string
		attrs           map[string]any
	}{
		{"aws-native:ec2:Instance", "aws:ec2/instance:Instance", map[string]any{"instanceType": "t3.micro"}},
		{"aws-native:ec2:Volume", "aws:ebs/volume:Volume", map[string]any{"volumeType": "gp3", "size": 100}},
	}
	for _, tc := range twins {
		t.Run(tc.native, func(t *testing.T) {
			attrs, err := structpb.NewStruct(tc.attrs)
			require.NoError(t, err)
			classic, err := plugin.EstimateCost(t.Context(),
				&pbc.EstimateCostRequest{ResourceType: tc.classic, Attributes: attrs})
			require.NoError(t, err)
			require.Positive(t, classic.GetCostMonthly(), "guard: classic twin %s must price above zero", tc.classic)
			native, err := plugin.EstimateCost(t.Context(),
				&pbc.EstimateCostRequest{ResourceType: tc.native, Attributes: attrs})
			require.NoError(t, err)
			assert.InDelta(t, classic.GetCostMonthly(), native.GetCostMonthly(), 1e-9)
			assert.Equal(t, classic.GetCurrency(), native.GetCurrency())
		})
	}

	_, err := plugin.EstimateCost(t.Context(), &pbc.EstimateCostRequest{ResourceType: "aws-native:lambda:WebFunction"})
	assert.Error(t, err, "the web function must not reach a Lambda estimator through EstimateCost")
}

// TestAWSNativeHeuristic_EIPAssociatedByInstanceID checks that an aws-native
// Elastic IP attached through instanceId takes the in-use rate, like a classic
// one attached through instance. The rates differ so an idle quote cannot match.
func TestAWSNativeHeuristic_EIPAssociatedByInstanceID(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	mock.eipInUsePrice = 0.005
	mock.eipIdlePrice = 0.007
	plugin := NewAWSPublicPlugin("us-east-1", "test", mock, zerolog.Nop())

	cost := func(resourceType, key string) *pbc.GetProjectedCostResponse {
		resp, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{
			Resource: &pbc.ResourceDescriptor{
				Provider:     "aws",
				ResourceType: resourceType,
				Region:       "us-east-1",
				Tags:         map[string]string{"domain": "vpc", key: "i-0123456789abcdef0"},
			},
		})
		require.NoError(t, err)
		return resp
	}
	classic := cost("aws:ec2/eip:Eip", "instance")
	require.Contains(t, classic.GetBillingDetail(), "in-use")
	native := cost("aws-native:ec2:Eip", "instanceId")
	assert.Equal(t, classic.GetBillingDetail(), native.GetBillingDetail())
	assert.InDelta(t, classic.GetCostPerMonth(), native.GetCostPerMonth(), 1e-9)
}

func newAWSNativeHeuristicPlugin() *AWSPublicPlugin {
	mock := newMockPricingClient("us-east-1", "USD")
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	mock.ebsPrices["gp3"] = 0.08
	mock.rdsInstancePrices["db.t3.micro/MySQL"] = 0.017
	mock.rdsInstancePrices["db.t3.micro/PostgreSQL"] = 0.018
	mock.rdsStoragePrices["gp2"] = 0.115
	mock.rdsStoragePrices["gp3"] = 0.08
	mock.ebsPrices["gp2"] = 0.10
	mock.lambdaPrices["request"] = awsNativeLambdaRequestRate
	mock.lambdaPrices["gb-second"] = awsNativeLambdaGBSecondRate
	mock.natgwHourlyPrice = 0.045
	mock.natgwDataPrice = 0.045
	mock.eipInUsePrice = 0.005
	mock.eipIdlePrice = 0.005
	mock.eksStandardPrice = 0.10
	mock.eksExtendedPrice = 0.60
	return NewAWSPublicPlugin("us-east-1", "test", mock, zerolog.Nop())
}

// TestAWSNativeHeuristic_UnsupportedReasonMatchesClassicTwin checks that a native
// token with no estimator gives the same unsupported reason as its classic twin,
// so the reason cannot diverge for a token the rewrite recognizes.
func TestAWSNativeHeuristic_UnsupportedReasonMatchesClassicTwin(t *testing.T) {
	plugin := newAWSNativeHeuristicPlugin()
	reason := func(resourceType string) string {
		resp, err := plugin.Supports(t.Context(), &pbc.SupportsRequest{Resource: &pbc.ResourceDescriptor{
			Provider: "aws", ResourceType: resourceType, Region: "us-east-1",
		}})
		require.NoError(t, err)
		require.False(t, resp.GetSupported(), resourceType)
		return resp.GetReason()
	}
	classic := reason("aws:eks/capability:Capability")
	require.Contains(t, classic, "EKS Capabilities")
	assert.Equal(t, classic, reason("aws-native:eks:Capability"))
}

// TestAWSNativeHeuristic_WebFunctionStatesNoCarbon checks that the web function,
// which returns no impact metrics, says so in its billing detail and pricing spec.
func TestAWSNativeHeuristic_WebFunctionStatesNoCarbon(t *testing.T) {
	plugin := newAWSNativeHeuristicPlugin()
	resource := &pbc.ResourceDescriptor{
		Provider:     "aws",
		ResourceType: "aws-native:lambda:WebFunction",
		Region:       "us-east-1",
	}
	cost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: resource})
	require.NoError(t, err)
	assert.Empty(t, cost.GetImpactMetrics())
	assert.Contains(t, cost.GetBillingDetail(), "Carbon estimate not available")

	spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: resource})
	require.NoError(t, err)
	assert.Contains(t, spec.GetSpec().GetDescription(), "Carbon estimate not available")
}
