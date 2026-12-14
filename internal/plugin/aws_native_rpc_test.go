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

const awsNativeDeclinedTokensFile = "testdata/aws_native_heuristic/declined.txt"

// awsNativePricedFixtureTokens are the aws-native tokens with a genuine
// descriptor in testdata/aws_native or testdata/aws_native_heuristic. Every
// RPC must price each one. aws-native:cloudwatch:Alarm is absent: its classic
// twin is deliberately declined with a "not supported" detail, and the twin
// parity test covers it.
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

// loadAWSNativeDeclinedTokens reads the declined tokens recorded in testdata.
// It is independent of awsNativeDeclines, so removing a decline from the code
// fails the RPC test instead of silently pricing the token.
func loadAWSNativeDeclinedTokens(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(awsNativeDeclinedTokensFile)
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

// TestAWSNativeTokens_EveryRPCDeclinesTheDeclined checks that every declined
// token is refused by every cost RPC. The request carries only the type, since a
// declined token must be refused without any attribute.
func TestAWSNativeTokens_EveryRPCDeclinesTheDeclined(t *testing.T) {
	plugin := newAWSNativeHeuristicPlugin()
	from := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, token := range loadAWSNativeDeclinedTokens(t) {
		t.Run(token, func(t *testing.T) {
			d := &pbc.ResourceDescriptor{Provider: "aws", ResourceType: token, Region: "us-east-1"}

			supports, err := plugin.Supports(t.Context(), &pbc.SupportsRequest{Resource: d})
			require.NoError(t, err)
			assert.False(t, supports.GetSupported(), "declined token %s must be unsupported", token)

			cost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: d})
			if err == nil {
				assert.Zero(t, cost.GetCostPerMonth())
				assert.Contains(t, cost.GetBillingDetail(), "not supported")
			}

			spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: d})
			if err == nil {
				assert.Contains(t, spec.GetSpec().GetDescription(), "not supported")
			}

			actual, err := plugin.GetActualCost(t.Context(), &pbc.GetActualCostRequest{
				ResourceId: token,
				Start:      timestamppb.New(from),
				End:        timestamppb.New(from.Add(HoursPerMonthProd * time.Hour)),
				Resource:   d,
			})
			if err == nil {
				for _, r := range actual.GetResults() {
					assert.Zero(t, r.GetCost())
				}
			}
		})
	}
}
