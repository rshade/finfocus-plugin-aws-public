package plugin

import (
	"strings"
	"testing"
	"time"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TestAWSNativeTokens_EveryRPCAcceptsTheTable checks that each aws-native token
// in awsNativeServices is supported by every cost RPC, so no RPC can disagree
// with normalizeResourceType about whether a token is priced.
func TestAWSNativeTokens_EveryRPCAcceptsTheTable(t *testing.T) {
	descriptors := loadAWSNativeDescriptors(t)
	plugin := newAWSNativePlugin()
	from := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	for token := range awsNativeServices {
		t.Run(token, func(t *testing.T) {
			d := descriptors[token]
			require.NotNil(t, d, "fixture must carry every mapped token")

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
			require.Len(t, actual.GetResults(), 1)
			assert.False(t, strings.Contains(actual.GetResults()[0].GetSource(), "not supported"),
				actual.GetResults()[0].GetSource())
		})
	}
}
