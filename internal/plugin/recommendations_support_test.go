package plugin

import (
	"testing"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rshade/finfocus-plugin-aws-public/internal/pluginsettings"
)

func TestSupportUpgradeRecommendationsByService(t *testing.T) {
	p := newExtendedSupportPlugin()
	prices, ok := p.pricing.(*mockPricingClient)
	require.True(t, ok)
	prices.eksStandardPrice, prices.eksExtendedPrice = 0.10, 0.60
	delete(prices.elasticachePrices, "cache.r6g.large:Valkey")
	prices.rdsInstancePrices["db.r6g.large/Aurora PostgreSQL"] = 0.29
	prices.rdsInstanceVCPUs["db.r6g.large/Aurora PostgreSQL"] = 2
	prices.rdsExtendedRates["Aurora PostgreSQL/13/1-2"] = 0.10

	aurora := goldenRDS(map[string]string{"engine": "aurora-postgresql", "engine_version": "13.23"}, nil)
	aurora.ResourceType, aurora.Sku = "aws:rds/cluster:Cluster", "db.r6g.large"
	cache := goldenElastiCache(map[string]string{"engine": "redis", "engineVersion": "5.0.6", "numCacheNodes": "2"})
	cases := []struct {
		name, version, deadline string
		resource                *pbc.ResourceDescriptor
		savings                 float64
	}{
		{"RDS", "11.22", "2024-03-01",
			goldenRDS(map[string]string{"engine": "postgres", "engineVersion": "11.22"}, nil), 292},
		{"Aurora", "13.23", "2026-03-01", aurora, 146},
		{"ElastiCache", "5.0.6", "2026-02-01", cache, 240.90},
		{"EKS", "1.34", "2026-12-02", eksUpgradeTestResource("1.34"), 365},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.resource.Id = "test-resource"
			result, err := p.getRecommendationsAt(t.Context(), &pbc.GetRecommendationsRequest{
				TargetResources: []*pbc.ResourceDescriptor{tc.resource, tc.resource},
				Filter:          &pbc.RecommendationFilter{ResourceType: tc.resource.GetResourceType()},
			}, lifecycleDate("2026-12-06"))
			require.NoError(t, err)
			require.Len(t, result.GetRecommendations(), 1)
			rec := result.GetRecommendations()[0]
			require.NoError(t, pluginsdk.ValidateRecommendation(rec))
			assert.Equal(t, pbc.RecommendationCategory_RECOMMENDATION_CATEGORY_COST, rec.GetCategory())
			assert.Equal(t, pbc.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MODIFY, rec.GetActionType())
			assert.Equal(t, "version_upgrade", rec.GetModify().GetModificationType())
			assert.Equal(t, tc.version, rec.GetModify().GetCurrentConfig()["version"])
			assert.Equal(t, "standard", rec.GetModify().GetRecommendedConfig()["support_phase"])
			assert.InDelta(t, tc.savings, rec.GetImpact().GetEstimatedSavings(), 1e-9)
			assert.InDelta(t, tc.savings, result.GetSummary().GetTotalEstimatedSavings(), 1e-9)
			require.NotEmpty(t, rec.GetReasoning())
			assert.Contains(t, rec.GetReasoning()[0], tc.deadline)
			assert.Contains(t, rec.GetReasoning()[0], "embedded AWS support calendar")
		})
	}
}

func TestSupportUpgradeRecommendationHorizon(t *testing.T) {
	cases := []struct {
		name, setting string
		daysBefore    int
		want          bool
	}{
		{"default boundary", "", 90, true},
		{"outside default", "", 91, false},
		{"custom boundary", "30", 30, true},
		{"outside custom", "30", 31, false},
		{"invalid uses default", "-1", 90, true},
		{"zero excludes upcoming", "0", 1, false},
		{"zero includes active", "0", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(pluginsettings.SupportUpgradeHorizonEnv, tc.setting)
			p := newExtendedSupportPlugin()
			prices, ok := p.pricing.(*mockPricingClient)
			require.True(t, ok)
			prices.eksStandardPrice, prices.eksExtendedPrice = 0.10, 0.60
			at := lifecycleDate("2026-12-02").AddDate(0, 0, -tc.daysBefore)
			result, err := p.getRecommendationsAt(t.Context(), &pbc.GetRecommendationsRequest{
				TargetResources: []*pbc.ResourceDescriptor{eksUpgradeTestResource("1.34")},
			}, at)
			require.NoError(t, err)
			if !tc.want {
				assert.Empty(t, result.GetRecommendations())
				return
			}
			require.Len(t, result.GetRecommendations(), 1)
			assert.InDelta(t, 365, result.GetRecommendations()[0].GetImpact().GetEstimatedSavings(), 1e-9)
		})
	}
}

func TestSupportUpgradeRecommendationSkipsUnavailableSavings(t *testing.T) {
	p := newExtendedSupportPlugin()
	prices, ok := p.pricing.(*mockPricingClient)
	require.True(t, ok)
	prices.eksStandardPrice = 0.10
	noFee := eksUpgradeTestResource("1.34")
	retired := eksUpgradeTestResource("1.31")
	unknown := eksUpgradeTestResource("99.1")
	standard := eksUpgradeTestResource("1.34")
	standard.Tags["upgradePolicy"] = "STANDARD"
	foreign := eksUpgradeTestResource("1.34")
	foreign.Region = "us-west-2"
	result, err := p.getRecommendationsAt(t.Context(), &pbc.GetRecommendationsRequest{
		TargetResources: []*pbc.ResourceDescriptor{noFee},
	}, lifecycleDate("2026-12-06"))
	require.NoError(t, err)
	assert.Empty(t, result.GetRecommendations())

	prices.eksExtendedPrice = 0.60
	result, err = p.getRecommendationsAt(t.Context(), &pbc.GetRecommendationsRequest{
		TargetResources: []*pbc.ResourceDescriptor{retired, unknown, standard, foreign},
	}, lifecycleDate("2026-12-06"))
	require.NoError(t, err)
	assert.Empty(t, result.GetRecommendations())
}

func TestSupportUpgradeRecommendationDuringGracePeriod(t *testing.T) {
	p := newExtendedSupportPlugin()
	result, err := p.getRecommendationsAt(t.Context(), &pbc.GetRecommendationsRequest{
		TargetResources: []*pbc.ResourceDescriptor{
			goldenRDS(map[string]string{"engine": "postgres", "engineVersion": "11.22"}, nil),
		},
	}, time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Len(t, result.GetRecommendations(), 1)
	rec := result.GetRecommendations()[0]
	assert.InDelta(t, 146, rec.GetImpact().GetEstimatedSavings(), 1e-9)
	require.Len(t, rec.GetReasoning(), 2)
	assert.Contains(t, rec.GetReasoning()[1], "2024-04-01")
}

func eksUpgradeTestResource(version string) *pbc.ResourceDescriptor {
	return &pbc.ResourceDescriptor{
		Provider: "aws", ResourceType: "aws:eks/cluster:Cluster", Sku: "cluster", Region: "us-east-1",
		Tags: map[string]string{"version": version},
	}
}
