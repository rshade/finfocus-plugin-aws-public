package plugin

import (
	"maps"
	"os"
	"strings"
	"testing"
	"time"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// awsNativeNoActualCostFixtures are fixture tokens whose classic twin returns no
// actual-cost result, so the native twin must not return one either.
var awsNativeNoActualCostFixtures = map[string]bool{
	"aws-native:s3:Bucket": true,
}

const awsNativeUnsupportedTokensFile = "testdata/aws_native_heuristic/unsupported.txt"

// awsNativePricedFixtureTokens are the aws-native tokens with a genuine
// descriptor in testdata/aws_native or testdata/aws_native_heuristic. Every
// RPC must price each one. aws-native:cloudwatch:Alarm is absent: its classic
// twin is deliberately $0 with a "not supported" detail, and the twin parity
// test covers it.
var awsNativePricedFixtureTokens = []string{
	"aws-native:ec2:Instance",
	"aws-native:ec2:Volume",
	"aws-native:rds:DbInstance",
	"aws-native:iam:Role",
	"aws-native:lambda:WebFunction",
	"aws-native:ec2:NatGateway",
	"aws-native:ec2:Eip",
	"aws-native:s3:Bucket",
	"aws-native:lambda:Function",
	"aws-native:eks:Cluster",
	"aws-native:logs:LogGroup",
}

func loadAllAWSNativeFixtureDescriptors(t *testing.T) map[string]*pbc.ResourceDescriptor {
	t.Helper()
	out := loadAWSNativeDescriptors(t)
	maps.Copy(out, loadDescriptorFixture(t, awsNativeHeuristicDescriptorsFile))
	return out
}

// TestAWSNativeTokens_EveryRPCAcceptsTheFixtures checks that each fixture
// token is supported by every cost RPC, so no RPC disagrees with
// normalizeResourceType about whether a token is priced.
func TestAWSNativeTokens_EveryRPCAcceptsTheFixtures(t *testing.T) {
	descriptors := loadAllAWSNativeFixtureDescriptors(t)
	plugin := newAWSNativeHeuristicPlugin()
	from := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, token := range awsNativePricedFixtureTokens {
		t.Run(token, func(t *testing.T) {
			d := descriptors[token]
			require.NotNil(t, d, "fixture must carry every listed token")

			supports, err := plugin.Supports(t.Context(), &pbc.SupportsRequest{Resource: d})
			require.NoError(t, err)
			require.True(t, supports.GetSupported(), supports.GetReason())

			cost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: d})
			require.NoError(t, err)
			assert.False(t, strings.Contains(cost.GetBillingDetail(), "not supported"), cost.GetBillingDetail())

			spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: d})
			require.NoError(t, err)
			assert.False(t, strings.Contains(spec.GetSpec().GetDescription(), "not supported"),
				spec.GetSpec().GetDescription())

			actual, err := plugin.GetActualCost(t.Context(), &pbc.GetActualCostRequest{
				ResourceId: token,
				Start:      timestamppb.New(from),
				End:        timestamppb.New(from.Add(HoursPerMonthProd * time.Hour)),
				Resource:   d,
			})
			require.NoError(t, err)
			if awsNativeNoActualCostFixtures[token] {
				assert.Empty(t, actual.GetResults())
				return
			}
			require.Len(t, actual.GetResults(), 1)
			assert.False(t, strings.Contains(actual.GetResults()[0].GetSource(), "not supported"),
				actual.GetResults()[0].GetSource())
		})
	}
}

// loadAWSNativeUnsupportedTokens reads the tokens that must stay unsupported
// from testdata. It is independent of the code, so loosening the classic path
// or dropping a decline fails the RPC test instead of silently pricing a token.
func loadAWSNativeUnsupportedTokens(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(awsNativeUnsupportedTokensFile)
	require.NoError(t, err)
	var tokens []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		if line != "" {
			tokens = append(tokens, line)
		}
	}
	require.NotEmpty(t, tokens)
	return tokens
}

// TestAWSNativeTokens_EveryRPCRefusesUnsupported checks that every token in the
// unsupported list is refused by every cost RPC. The request carries the type
// and a SKU only: without a SKU, request validation rejects it before the type
// is read, and the refusal would go untested. The SKU prices an EC2 instance,
// so a token that wrongly reaches that path gets a cost.
func TestAWSNativeTokens_EveryRPCRefusesUnsupported(t *testing.T) {
	plugin := newAWSNativeHeuristicPlugin()
	from := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, token := range loadAWSNativeUnsupportedTokens(t) {
		t.Run(token, func(t *testing.T) {
			d := &pbc.ResourceDescriptor{Provider: "aws", ResourceType: token, Region: "us-east-1", Sku: "t3.micro"}

			supports, err := plugin.Supports(t.Context(), &pbc.SupportsRequest{Resource: d})
			require.NoError(t, err)
			assert.False(t, supports.GetSupported(), "unsupported token %s must be refused", token)

			cost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: d})
			require.NoError(t, err)
			assert.Zero(t, cost.GetCostPerMonth())
			assert.Contains(t, cost.GetBillingDetail(), "not supported")

			spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: d})
			require.NoError(t, err)
			assert.Contains(t, spec.GetSpec().GetDescription(), "not supported")

			actual, err := plugin.GetActualCost(t.Context(), &pbc.GetActualCostRequest{
				ResourceId: token,
				Start:      timestamppb.New(from),
				End:        timestamppb.New(from.Add(HoursPerMonthProd * time.Hour)),
				Resource:   d,
			})
			require.NoError(t, err)
			for _, r := range actual.GetResults() {
				assert.Zero(t, r.GetCost())
			}
		})
	}
}

// TestAWSNativeEKSWithoutVersion removes optional inputs from both copies
// of the preview data so neither attributes nor tags supply a version.
func TestAWSNativeEKSWithoutVersion(t *testing.T) {
	p := newAWSNativeHeuristicPlugin()
	d := loadAllAWSNativeFixtureDescriptors(t)["aws-native:eks:Cluster"]
	require.NotNil(t, d)
	for _, key := range []string{"version", "upgradePolicy", "upgradePolicy.supportType"} {
		delete(d.GetAttributes().GetFields(), key)
		delete(d.GetTags(), key)
	}
	require.Empty(t, d.GetSku())
	for _, token := range []string{"aws-native:eks:Cluster", "aws:eks/cluster:Cluster"} {
		t.Run(token, func(t *testing.T) {
			d.ResourceType = token
			cost, err := p.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: d})
			require.NoError(t, err)
			assert.InDelta(t, 73.0, cost.GetCostPerMonth(), 1e-9)
			assert.Nil(t, cost.GetSupportLifecycle())
		})
	}
}
