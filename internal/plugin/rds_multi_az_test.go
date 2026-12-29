package plugin

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

// multiAZVariant returns v as the Multi-AZ row at the given rate, with the
// Windows license multiplier AWS publishes for two nodes.
func multiAZVariant(v pricing.RDSInstanceVariant, rate float64) pricing.RDSInstanceVariant {
	v.MultiAZ = true
	v.HourlyRate = rate
	v.WindowsMultiplier = 2
	return v
}

// newRDSMultiAZPlugin returns a plugin over us-east-1 Single-AZ and Multi-AZ
// rates (Price List 2026-12-18). db.r5.large PostgreSQL has no Multi-AZ row,
// and gp2 has no Multi-AZ storage rate.
func newRDSMultiAZPlugin() *AWSPublicPlugin {
	mock := newMockPricingClient("us-east-1", "USD")
	pg := func(rate float64) pricing.RDSInstanceVariant {
		return testRDSVariant(testNoLicense, "", rate, 2, false)
	}
	sql := testRDSVariant(testLI, "Standard", 0.356, 4, true)
	sql.Operation = "CreateDBInstance:0012"
	sql.WindowsMultiplier = 1
	oracle := testRDSVariant(testLI, "Standard Two", 0.438, 2, false)

	mock.rdsVariants = map[string][]pricing.RDSInstanceVariant{
		"db.t4g.medium/PostgreSQL": {pg(0.065), multiAZVariant(pg(0), 0.129)},
		"db.m5.large/PostgreSQL":   {pg(0.178), multiAZVariant(pg(0), 0.356)},
		"db.m5.large/MySQL":        {pg(0.171), multiAZVariant(pg(0), 0.342)},
		"db.m6g.large/PostgreSQL":  {pg(0.159), multiAZVariant(pg(0), 0.318)},
		"db.r5.large/PostgreSQL":   {pg(0.25)},
		"db.r6g.large/PostgreSQL":  {pg(0.225), multiAZVariant(pg(0), 0.45)},
		"db.m7i.xlarge/SQL Server": {sql, multiAZVariant(sql, 0.712)},
		"db.m5.large/Oracle":       {oracle, multiAZVariant(oracle, 0.876)},
		"db.r6g.large/Aurora MySQL": {
			testRDSVariant(testNoLicense, "", 0.26, 2, false),
		},
	}
	mock.rdsLicenseFees = rdsUSEast1LicenseFees()
	mock.rdsStoragePrices["gp2"] = 0.115
	mock.rdsStoragePrices["gp3"] = 0.115
	mock.rdsStoragePrices["gp3"+mockMultiAZSuffix] = 0.23
	mock.rdsExtendedRates["PostgreSQL/11/1-2"] = esRDSYear12
	return NewAWSPublicPlugin("us-east-1", "test", mock, zerolog.Nop())
}

// multiAZTags returns RDS tags with 100 GB of gp3 storage plus the overrides.
func multiAZTags(engine, multiAZ string, extra ...string) map[string]string {
	tags := map[string]string{
		"engine": engine, "multiAz": multiAZ, "storageType": "gp3", "allocatedStorage": "100",
	}
	for pair := range slices.Chunk(extra, 2) {
		tags[pair[0]] = pair[1]
	}
	return tags
}

// TestEstimateRDS_MultiAZ verifies that multiAz selects the Price List's
// Multi-AZ instance and storage rates, names Multi-AZ in the billing detail,
// and leaves Single-AZ output unchanged (issue #561).
//
// The first two cases are the issue's instance. The unbundled SQL Server case
// pays one SQL Server license and two Windows licenses.
func TestEstimateRDS_MultiAZ(t *testing.T) {
	plugin := newRDSMultiAZPlugin()
	sqlLicense := 4 * (0.12 + 2*0.046)

	tests := []struct {
		name       string
		sku        string
		tags       map[string]string
		wantUnit   float64
		wantMonth  float64
		wantDetail string
	}{
		{
			"issue example, Multi-AZ", "db.t4g.medium", multiAZTags("postgres", "true"),
			0.129, 117.17, "RDS db.t4g.medium PostgreSQL Multi-AZ, 730 hrs/month + 100GB gp3 storage",
		},
		{
			"issue example, Single-AZ", "db.t4g.medium", multiAZTags("postgres", "false"),
			0.065, 58.95, "RDS db.t4g.medium PostgreSQL, 730 hrs/month + 100GB gp3 storage",
		},
		{
			"unknown at preview is Single-AZ", "db.t4g.medium", multiAZTags("postgres", pulumiUnknownValue),
			0.065, 58.95, "RDS db.t4g.medium PostgreSQL, 730 hrs/month + 100GB gp3 storage",
		},
		{
			"edition and license follow the engine", "db.m5.large", multiAZTags("oracle-se2", "true"),
			0.876, 0.876*730 + 23,
			"RDS db.m5.large Oracle Standard Two Multi-AZ (License included), 730 hrs/month + 100GB gp3 storage",
		},
		{
			"unbundled SQL Server license", "db.m7i.xlarge", multiAZTags("sqlserver-se", "true"),
			0.712 + sqlLicense, (0.712+sqlLicense)*730 + 23,
			"RDS db.m7i.xlarge SQL Server Standard Multi-AZ (License included), 730 hrs/month + 100GB gp3 storage" +
				" + SQL Server and Windows license, 4 vCPU x $0.2120/vCPU-hr",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := projected(t, plugin, rdsTestResource(tt.sku, tt.tags))
			assert.InDelta(t, tt.wantUnit, resp.GetUnitPrice(), 1e-9)
			assert.InDelta(t, tt.wantMonth, resp.GetCostPerMonth(), 1e-9)
			assert.Equal(t, tt.wantDetail, resp.GetBillingDetail())
			require.NoError(t, pluginsdk.ValidateGetProjectedCostResponse(resp))
		})
	}
}

// TestEstimateRDS_MultiAZAttribute verifies that a boolean multiAz attribute,
// as Pulumi and Terraform send it, wins over a tag.
func TestEstimateRDS_MultiAZAttribute(t *testing.T) {
	resource := rdsTestResource("db.t4g.medium", multiAZTags("postgres", "false"))
	attrs, err := structpb.NewStruct(map[string]any{"multiAz": true})
	require.NoError(t, err)
	resource.Attributes = attrs

	resp := projected(t, newRDSMultiAZPlugin(), resource)
	assert.InDelta(t, 117.17, resp.GetCostPerMonth(), 1e-9)
}

// TestEstimateRDS_MultiAZNotSold verifies that a missing Multi-AZ instance or
// storage rate gives no price and names Multi-AZ, even though a Single-AZ rate
// exists for both.
func TestEstimateRDS_MultiAZNotSold(t *testing.T) {
	plugin := newRDSMultiAZPlugin()
	tests := []struct {
		name       string
		sku        string
		tags       map[string]string
		wantDetail string
	}{
		{
			"instance", "db.r5.large", multiAZTags("postgres", "true"),
			`RDS PostgreSQL Multi-AZ instance type "db.r5.large" not found in pricing data`,
		},
		{
			"storage", "db.t4g.medium", multiAZTags("postgres", "true", "storageType", "gp2"),
			`RDS Multi-AZ storage type "gp2" not found in pricing data`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resource := rdsTestResource(tt.sku, tt.tags)
			resp := projected(t, plugin, resource)
			assert.Zero(t, resp.GetCostPerMonth())
			assert.Zero(t, resp.GetUnitPrice())
			assert.Equal(t, tt.wantDetail, resp.GetBillingDetail())

			tt.tags["multiAz"] = "false"
			assert.Positive(t, projected(t, plugin, resource).GetCostPerMonth())
		})
	}
}

// TestEstimateRDS_AuroraIgnoresMultiAZ verifies that multiAz does not change an
// Aurora member's price: the Price List has only Single-AZ Aurora rows.
func TestEstimateRDS_AuroraIgnoresMultiAZ(t *testing.T) {
	resource := rdsTestResource("db.r6g.large", multiAZTags(
		"aurora-mysql", "true", "engineVersion", "8.0.mysql_aurora.3.08.0"))
	resource.ResourceType = "aws:rds/clusterInstance:ClusterInstance"

	resp := projected(t, newRDSMultiAZPlugin(), resource)
	assert.InDelta(t, 0.26, resp.GetUnitPrice(), 1e-9)
	assert.NotContains(t, resp.GetBillingDetail(), "Multi-AZ")
}

// TestRDSMultiAZ_ExtendedSupport verifies that the extended support fee counts
// the vCPUs of the primary and the standby: AWS bills it on both.
func TestRDSMultiAZ_ExtendedSupport(t *testing.T) {
	plugin := newRDSMultiAZPlugin()
	for multiAZ, wantVCPU := range map[string]float64{"false": 2, "true": 4} {
		resp := projected(t, plugin, rdsTestResource("db.m5.large", multiAZTags(
			"postgres", multiAZ, "engine_version", "11.22", "support_type", "extended")))
		assert.InDelta(t, wantVCPU*esRDSYear12*730, resp.GetCostBreakdown()["extended_support"], 1e-9,
			"multiAz=%s", multiAZ)
		requireValidBreakdown(t, resp)
	}
}

// TestRDSMultiAZ_PricingSpec verifies the rate, the deployment assumption, and
// the extended support vCPU count for both deployments, and that a class not
// sold as Multi-AZ gets no rate.
func TestRDSMultiAZ_PricingSpec(t *testing.T) {
	plugin := newRDSMultiAZPlugin()
	spec := func(sku string, tags map[string]string) *pbc.PricingSpec {
		resp, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{
			Resource: rdsTestResource(sku, tags),
		})
		require.NoError(t, err)
		return resp.GetSpec()
	}

	single := spec("db.m5.large", multiAZTags("postgres", "false"))
	assert.InDelta(t, 0.178, single.GetRatePerUnit(), 1e-9)
	assert.Contains(t, single.GetAssumptions(), "Single-AZ deployment")

	multi := spec("db.m5.large", multiAZTags(
		"postgres", "true", "engine_version", "11.22", "support_type", "extended"))
	assert.InDelta(t, 0.356, multi.GetRatePerUnit(), 1e-9)
	assert.Contains(t, multi.GetAssumptions(), "Multi-AZ deployment")
	assert.NotContains(t, multi.GetAssumptions(), "Single-AZ deployment")
	assert.Contains(t, multi.GetAssumptions(),
		"Extended support year 1-2: $0.1000 per vCPU-hour x 4 vCPU, billed in addition")

	missing := spec("db.r5.large", multiAZTags("postgres", "true"))
	assert.Zero(t, missing.GetRatePerUnit())
	assert.Equal(t, []string{"Instance type db.r5.large with engine PostgreSQL Multi-AZ not found"},
		missing.GetAssumptions())
}

// TestRDSMultiAZ_ActualCost verifies that the runtime fallback uses the
// Multi-AZ monthly cost.
func TestRDSMultiAZ_ActualCost(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	resp, err := newRDSMultiAZPlugin().GetActualCost(t.Context(), &pbc.GetActualCostRequest{
		ResourceId: "multi-az",
		Start:      timestamppb.New(from),
		End:        timestamppb.New(from.Add(365 * time.Hour)),
		Resource:   rdsTestResource("db.t4g.medium", multiAZTags("postgres", "true")),
	})
	require.NoError(t, err)
	require.Len(t, resp.GetResults(), 1)
	assert.InDelta(t, 117.17/2, resp.GetResults()[0].GetCost(), 0.01)
}

// TestRDSMultiAZ_Recommendations verifies that current cost and savings use
// Multi-AZ rates for both classes, and that a class without a Multi-AZ row gets
// no recommendation rather than one at Single-AZ rates.
func TestRDSMultiAZ_Recommendations(t *testing.T) {
	plugin := newRDSMultiAZPlugin()
	for multiAZ, want := range map[string][2]float64{
		"false": {0.178, 0.178 - 0.159},
		"true":  {0.356, 0.356 - 0.318},
	} {
		recs := rdsRecommendations(t, plugin, "db.m5.large", multiAZTags("postgres", multiAZ))
		require.Len(t, recs, 1, "multiAz=%s", multiAZ)
		impact := recs[0].GetImpact()
		if math.Abs(impact.GetCurrentCost()-want[0]*730) > 1e-9 ||
			math.Abs(impact.GetEstimatedSavings()-want[1]*730) > 1e-9 {
			t.Errorf("multiAz=%s: current %v, savings %v, want %v, %v", multiAZ,
				impact.GetCurrentCost(), impact.GetEstimatedSavings(), want[0]*730, want[1]*730)
		}
	}

	assert.Len(t, rdsRecommendations(t, plugin, "db.r5.large", multiAZTags("postgres", "false")), 1)
	assert.Empty(t, rdsRecommendations(t, plugin, "db.r5.large", multiAZTags("postgres", "true")))
}
