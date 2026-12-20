package plugin

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	spectest "github.com/rshade/finfocus-spec/sdk/go/testing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestSupportLifecycleCostRPCs(t *testing.T) {
	plugin := newExtendedSupportPlugin()
	prices, ok := plugin.pricing.(*mockPricingClient)
	require.True(t, ok)
	prices.eksStandardPrice, prices.eksExtendedPrice = 0.10, 0.60
	prices.rdsInstancePrices["db.r6g.large/Aurora PostgreSQL"] = 0.29
	prices.rdsInstanceVCPUs["db.r6g.large/Aurora PostgreSQL"] = 2
	prices.rdsExtendedRates["Aurora PostgreSQL/13/1-2"] = 0.10
	prices.rdsExtendedRates["Aurora PostgreSQL/13/3"] = 0.20

	cases := []struct {
		name, resourceType, sku, product, version string
		attributes                                map[string]any
		wantStandard, wantExtended                float64
	}{
		{
			name: "rds", resourceType: "aws:rds/instance:Instance", sku: "db.m5.large",
			product: "rds-postgresql", version: "11.22-RDS.20251114",
			attributes: map[string]any{"engine": "postgres", "engineVersion": "11.22-RDS.20251114",
				"instanceClass": "db.m5.large", "allocatedStorage": 20, "storageType": "gp2"},
			wantStandard: 132.24, wantExtended: 278.24,
		},
		{
			name: "aurora", resourceType: "aws:rds/cluster:Cluster", sku: "db.r6g.large",
			product: "aurora-postgresql", version: "13.23",
			attributes: map[string]any{"engine": "aurora-postgresql", "engine_version": "13.23",
				"instance_class": "db.r6g.large"},
			wantStandard: 211.70, wantExtended: 357.70,
		},
		{
			name: "elasticache", resourceType: "aws:elasticache/cluster:Cluster", sku: "cache.r6g.large",
			product: "elasticache-redis", version: "6.2",
			attributes: map[string]any{"engine": "redis", "engineVersion": "6.2",
				"nodeType": "cache.r6g.large", "numCacheNodes": 2},
			wantStandard: 300.76, wantExtended: 541.66,
		},
		{
			name: "eks", resourceType: "aws:eks/cluster:Cluster", sku: "cluster",
			product: "eks", version: " 1.34 ",
			attributes:   map[string]any{"version": " 1.34 "},
			wantStandard: 73, wantExtended: 438,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			attrs, err := structpb.NewStruct(tc.attributes)
			require.NoError(t, err)
			got := projected(t, plugin, &pbc.ResourceDescriptor{
				Provider: "aws", ResourceType: tc.resourceType, Sku: tc.sku, Region: "us-east-1",
				Attributes: attrs,
			})
			lifecycle := got.GetSupportLifecycle()
			require.NotNil(t, lifecycle)
			require.NoError(t, pluginsdk.ValidateGetProjectedCostResponse(got))
			assert.Equal(t, tc.product, lifecycle.GetProduct())
			assert.Equal(t, tc.version, lifecycle.GetVersion())
			windows := lifecycle.GetPhases()
			require.GreaterOrEqual(t, len(windows), 3)
			assert.InDelta(t, tc.wantStandard, windows[0].GetMonthlyCost(), 1e-9)
			var paidWindow *pbc.SupportPhaseWindow
			for _, window := range windows {
				if window.GetPhase() == supportExtended && window.GetMonthlyCost() > tc.wantStandard+1e-9 {
					paidWindow = window
					break
				}
			}
			require.NotNil(t, paidWindow, "a paid extended-support window is required")
			assert.InDelta(t, tc.wantExtended, paidWindow.GetMonthlyCost(), 1e-9)
			require.NotNil(t, windows[1].GetStart())

			estimate, err := plugin.EstimateCost(t.Context(), &pbc.EstimateCostRequest{
				ResourceType: tc.resourceType, Attributes: attrs,
			})
			require.NoError(t, err)
			require.NotNil(t, estimate.GetSupportLifecycle())
			assert.Equal(t, lifecycle.GetProduct(), estimate.GetSupportLifecycle().GetProduct())
			assert.Equal(t, lifecycle.GetVersion(), estimate.GetSupportLifecycle().GetVersion())
			assert.InDelta(t, got.GetCostPerMonth(), estimate.GetCostMonthly(), 1e-9)
		})
	}
}

func TestSupportLifecycleAuroraWithoutClass(t *testing.T) {
	p := newExtendedSupportPlugin()
	resource := goldenRDS(map[string]string{"engine": "aurora-mysql", "engineVersion": "5.7.mysql_aurora.2.12.0"}, nil)
	resource.ResourceType = "aws:rds/cluster:Cluster"
	resource.Sku = ""
	got := projected(t, p, resource)
	lifecycle := got.GetSupportLifecycle()
	require.NotNil(t, lifecycle)
	assert.Equal(t, "aurora-mysql", lifecycle.GetProduct())
	for _, phase := range lifecycle.GetPhases() {
		assert.Nil(t, phase.MonthlyCost)
	}
}

func TestSupportLifecycleUnknownVersionKeepsEKSPricing(t *testing.T) {
	prices := newMockPricingClient("us-east-1", "USD")
	prices.eksStandardPrice, prices.eksExtendedPrice = 0.10, 0.60
	p := NewAWSPublicPlugin("us-east-1", "test", prices, zerolog.Nop())
	resp := projected(t, p, &pbc.ResourceDescriptor{
		Provider: "aws", ResourceType: "aws:eks/cluster:Cluster", Sku: "cluster", Region: "us-east-1",
		Tags: map[string]string{"version": "99.34"},
	})
	assert.Nil(t, resp.GetSupportLifecycle())
	assert.InDelta(t, 73, resp.GetCostPerMonth(), 1e-9)
}

func lifecycleDate(raw string) time.Time {
	date, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		panic(err)
	}
	return date
}

func TestRDSSupportLifecycleTransitions(t *testing.T) {
	p := newExtendedSupportPlugin()
	resource := goldenRDS(map[string]string{
		"engine": "postgres", "engineVersion": "11.22", "storageType": "gp2", "allocatedStorage": "20",
	}, nil)
	for _, tc := range []struct {
		date  string
		phase pbc.SupportPhase
		cost  float64
	}{
		{"2024-02-29", supportStandard, 132.24},
		{"2024-03-01", supportExtended, 132.24},
		{"2024-04-01", supportExtended, 278.24},
		{"2026-04-01", supportExtended, 424.24},
		{"2027-04-01", supportEnd, 132.24},
	} {
		t.Run(tc.date, func(t *testing.T) {
			got, err := p.estimateRDS("test", resource, lifecycleDate(tc.date))
			require.NoError(t, err)
			assert.Equal(t, tc.phase, got.GetSupportLifecycle().GetCurrentPhase())
			assert.InDelta(t, tc.cost, got.GetCostPerMonth(), 1e-9)
			windows := got.GetSupportLifecycle().GetPhases()
			require.Len(t, windows, 5)
			assert.InDelta(t, 132.24, windows[1].GetMonthlyCost(), 1e-9)
			assert.InDelta(t, 278.24, windows[2].GetMonthlyCost(), 1e-9)
			assert.InDelta(t, 424.24, windows[3].GetMonthlyCost(), 1e-9)
			assert.Nil(t, windows[4].MonthlyCost)
		})
	}

	resource.Tags[aliasSupportType] = "standard"
	got, err := p.estimateRDS("test", resource, lifecycleDate("2026-04-01"))
	require.NoError(t, err)
	assert.Equal(t, supportExtended, got.GetSupportLifecycle().GetCurrentPhase())
	assert.InDelta(t, 132.24, got.GetCostPerMonth(), 1e-9)
}

func TestSupportCalendarProducesValidWindows(t *testing.T) {
	for id, schedule := range supportCalendar() {
		lifecycle := &pbc.SupportLifecycle{Product: "test", Version: "1", Phases: schedule.windows()}
		assert.NoError(t, spectest.ValidateSupportLifecycle(lifecycle), id)
	}
}

func TestEKSSupportLifecycleKeepsPhaseWhenRateIsMissing(t *testing.T) {
	prices := newMockPricingClient("us-east-1", "USD")
	prices.eksStandardPrice = 0.10
	p := NewAWSPublicPlugin("us-east-1", "test", prices, zerolog.Nop())
	resource := &pbc.ResourceDescriptor{
		Provider: "aws", ResourceType: "aws:eks/cluster:Cluster", Sku: "cluster", Region: "us-east-1",
		Tags: map[string]string{"version": "1.34"},
	}

	got, err := p.estimateEKS("test", resource, lifecycleDate("2026-12-02"))
	require.NoError(t, err)
	assert.Equal(t, supportExtended, got.GetSupportLifecycle().GetCurrentPhase())
	windows := got.GetSupportLifecycle().GetPhases()
	require.Len(t, windows, 3)
	assert.InDelta(t, 73, windows[0].GetMonthlyCost(), 1e-9)
	assert.Nil(t, windows[1].MonthlyCost)

	prices.eksExtendedPrice = 0.60
	got, err = p.estimateEKS("test", resource, lifecycleDate("2026-12-02"))
	require.NoError(t, err)
	assert.InDelta(t, 438, got.GetCostPerMonth(), 1e-9)
}

func TestElastiCacheSupportLifecyclePricesPublishedYearBands(t *testing.T) {
	p := newExtendedSupportPlugin()
	resource := goldenElastiCache(map[string]string{"engine": "redis", "engineVersion": "6.2", "numNodes": "2"})
	for _, tc := range []struct {
		date string
		cost float64
	}{
		{"2027-01-31", 150.38},
		{"2027-02-01", 270.83},
		{"2029-02-01", 391.28},
	} {
		t.Run(tc.date, func(t *testing.T) {
			got, err := p.estimateElastiCache("test", resource, lifecycleDate(tc.date))
			require.NoError(t, err)
			assert.InDelta(t, tc.cost, got.GetCostPerMonth(), 1e-9)
		})
	}
}

func TestElastiCacheSupportLifecycleWithoutNodePrice(t *testing.T) {
	p := newExtendedSupportPlugin()
	resource := goldenElastiCache(map[string]string{"engine": "redis", "engineVersion": "5.0.6"})
	resource.Sku = "cache.unknown"
	got := projected(t, p, resource)
	lifecycle := got.GetSupportLifecycle()
	require.NotNil(t, lifecycle)
	require.NotEmpty(t, lifecycle.GetPhases())
	for _, window := range lifecycle.GetPhases() {
		assert.Nil(t, window.MonthlyCost)
	}
}

func TestEKSExtendedUpgradePolicyFollowsVersionDates(t *testing.T) {
	prices := newMockPricingClient("us-east-1", "USD")
	prices.eksStandardPrice, prices.eksExtendedPrice = 0.10, 0.60
	p := NewAWSPublicPlugin("us-east-1", "test", prices, zerolog.Nop())
	attrs, err := structpb.NewStruct(map[string]any{
		"version": "1.34", "upgrade_policy": []any{map[string]any{"support_type": "EXTENDED"}},
	})
	require.NoError(t, err)
	resource := &pbc.ResourceDescriptor{
		Provider: "aws", ResourceType: "aws:eks/cluster:Cluster", Sku: "cluster", Region: "us-east-1",
		Attributes: attrs,
		Tags:       map[string]string{"upgradePolicy": "EXTENDED"},
	}

	before, err := p.estimateEKS("test", resource, lifecycleDate("2026-12-01"))
	require.NoError(t, err)
	assert.InDelta(t, 73, before.GetCostPerMonth(), 1e-9)
	after, err := p.estimateEKS("test", resource, lifecycleDate("2026-12-02"))
	require.NoError(t, err)
	assert.InDelta(t, 438, after.GetCostPerMonth(), 1e-9)
}

func TestEKSBlankVersionKeepsLegacySKURequirements(t *testing.T) {
	prices := newMockPricingClient("us-east-1", "USD")
	prices.eksStandardPrice = 0.10
	p := NewAWSPublicPlugin("us-east-1", "test", prices, zerolog.Nop())
	attrs, err := structpb.NewStruct(map[string]any{"version": " \t "})
	require.NoError(t, err)
	estimate, err := p.EstimateCost(t.Context(), &pbc.EstimateCostRequest{
		ResourceType: "aws:eks/cluster:Cluster", Attributes: attrs,
	})
	require.NoError(t, err)
	assert.Zero(t, estimate.GetCostMonthly())
	assert.Nil(t, estimate.GetSupportLifecycle())

	_, err = p.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: &pbc.ResourceDescriptor{
		Provider: "aws", ResourceType: "aws:eks/cluster:Cluster", Region: "us-east-1", Attributes: attrs,
	}})
	requireInvalidResource(t, err, "resource.sku is required (use mapping helpers)")
}

func TestGetPricingSpecEKSVersionWithoutSKU(t *testing.T) {
	prices := newMockPricingClient("us-east-1", "USD")
	prices.eksStandardPrice = 0.10
	p := NewAWSPublicPlugin("us-east-1", "test", prices, zerolog.Nop())
	spec, err := p.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: &pbc.ResourceDescriptor{
		Provider: "aws", ResourceType: "aws:eks/cluster:Cluster", Region: "us-east-1",
		Tags: map[string]string{"version": "1.34"},
	}})
	require.NoError(t, err)
	assert.InDelta(t, 0.10, spec.GetSpec().GetRatePerUnit(), 1e-9)
}

// TestSupportVersion verifies how an engine version becomes a calendar major.
// Aurora MySQL's legacy 1.x, 2.x, and 3.x versions name the Aurora major and
// map to MySQL 5.6, 5.7, and 8.0. A version with a non-numeric component maps
// to no major, so a malformed Aurora version is never placed in a phase.
// Only Redis accepts the "6.x" wildcard that Terraform and Pulumi document.
func TestSupportVersion(t *testing.T) {
	tests := []struct {
		product, version, want string
	}{
		{rdsEngineAuroraMySQL, "8.0.mysql_aurora.3.05.2", "8.0"},
		{rdsEngineAuroraMySQL, "5.7.mysql_aurora.2.11.2", "5.7"},
		{rdsEngineAuroraMySQL, "3.04.0", "8.0"},
		{rdsEngineAuroraMySQL, "2", "5.7"},
		{rdsEngineAuroraMySQL, "1.22.2", "5.6"},
		{rdsEngineAuroraMySQL, "3.invalid", ""},
		{rdsEngineAuroraMySQL, "3.", ""},
		{rdsEngineAuroraMySQL, "8.0.mysql_aurora.invalid", ""},
		{supportProductEKS, "1.37.x", ""},
		{supportProductEKS, "v1.31", "1.31"},
		{supportProductEKS, "1.31-eks", "1.31"},
		{supportProductEKS, "latest", ""},
		{supportProductRedis, "6.x", "6"},
		{supportProductRedis, "6.2.x", ""},
		{supportProductRedis, "7.x", ""},
		{supportProductRedis, "6.2", "6.2"},
		{supportProductRedis, "x", ""},
	}
	for _, tt := range tests {
		t.Run(tt.product+"/"+tt.version, func(t *testing.T) {
			if got := supportVersion(tt.product, tt.version); got != tt.want {
				t.Errorf("supportVersion(%q, %q) = %q, want %q", tt.product, tt.version, got, tt.want)
			}
		})
	}
}

// TestEKSEmptyVersionRequiresSKU checks both spellings in each input source.
func TestEKSEmptyVersionRequiresSKU(t *testing.T) {
	p := newAWSNativeHeuristicPlugin()
	for _, key := range []string{"version", tagEngineVersion} {
		attrs, err := structpb.NewStruct(map[string]any{key: ""})
		require.NoError(t, err)
		for source, d := range map[string]*pbc.ResourceDescriptor{
			"tags":       {Tags: map[string]string{key: ""}},
			"attributes": {Attributes: attrs},
		} {
			t.Run(source+"/"+key, func(t *testing.T) {
				d.Provider, d.ResourceType, d.Region = "aws", "aws-native:eks:Cluster", "us-east-1"
				_, err := p.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: d})
				requireInvalidResource(t, err, "resource.sku is required (use mapping helpers)")
			})
		}
	}
}

// TestEKSUnknownVersionUsesStandardPricing covers a pending Pulumi output.
func TestEKSUnknownVersionUsesStandardPricing(t *testing.T) {
	p := newAWSNativeHeuristicPlugin()
	attrs, err := structpb.NewStruct(map[string]any{"version": pulumiUnknownValue})
	require.NoError(t, err)
	cost, err := p.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: &pbc.ResourceDescriptor{
		Provider: "aws", ResourceType: "aws-native:eks:Cluster", Region: "us-east-1", Attributes: attrs,
	}})
	require.NoError(t, err)
	assert.InDelta(t, 73.0, cost.GetCostPerMonth(), 1e-9)
}
