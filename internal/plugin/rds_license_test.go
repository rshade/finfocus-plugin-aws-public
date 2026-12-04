package plugin

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

// rdsTestResource builds an RDS descriptor in us-east-1.
func rdsTestResource(sku string, tags map[string]string) *pbc.ResourceDescriptor {
	return &pbc.ResourceDescriptor{
		Provider:     "aws",
		ResourceType: "aws:rds/instance:Instance",
		Sku:          sku,
		Region:       "us-east-1",
		Tags:         tags,
	}
}

// approxEqual reports whether a and b differ by less than a tenth of a cent.
func approxEqual(a, b float64) bool {
	return math.Abs(a-b) < 0.001
}

// TestEstimateRDS_SQLServerEditionNotMySQL verifies that an edition-suffixed
// SQL Server engine is priced from the SQL Server row, not the MySQL row.
//
// Before #511, "sqlserver-se" was not in the engine table, so it fell back to
// MySQL (0.342/hr for db.m6i.xlarge) with an "engine defaulted" note.
func TestEstimateRDS_SQLServerEditionNotMySQL(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	mock.rdsInstancePrices["db.m6i.xlarge/MySQL"] = 0.342
	mock.rdsInstancePrices["db.m6i.xlarge/SQL Server"] = 1.224
	mock.rdsStoragePrices["gp2"] = 0.115
	plugin := NewAWSPublicPlugin("us-east-1", "test", mock, zerolog.Nop())

	resp, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{
		Resource: rdsTestResource("db.m6i.xlarge", map[string]string{"engine": "sqlserver-se"}),
	})
	if err != nil {
		t.Fatalf("GetProjectedCost: %v", err)
	}
	if !approxEqual(resp.GetUnitPrice(), 1.224) {
		t.Errorf("unit_price = %v, want 1.224 (SQL Server Standard)", resp.GetUnitPrice())
	}
	if strings.Contains(resp.GetBillingDetail(), "engine defaulted") {
		t.Errorf("billing_detail = %q, want no engine default note", resp.GetBillingDetail())
	}
}

// Price List license models used by the RDS test fixtures.
const (
	testLI   = "License included"
	testBYOL = "Bring your own license"
	testBYOM = "Bring your own media"
	testMkt  = "Marketplace"
)

// testRDSVariant builds a variant whose Rank follows the client's default
// preference (rdsInstanceVariantRank in internal/pricing): License included,
// Marketplace, no license, then bring-your-own; Standard editions first.
func testRDSVariant(license, edition string, rate float64, vcpu int, unbundled bool) pricing.RDSInstanceVariant {
	licenseRank := 3
	switch license {
	case testLI:
		licenseRank = 0
	case testMkt:
		licenseRank = 1
	case "No license required", "":
		licenseRank = 2
	}
	editionRank := 1
	switch edition {
	case "Standard", "Standard Two", "":
		editionRank = 0
	}
	return pricing.RDSInstanceVariant{
		LicenseModel: license,
		Edition:      edition,
		Rank:         licenseRank*2 + editionRank,
		HourlyRate:   rate,
		VCPU:         vcpu,
		SKU:          license + "/" + edition,
		Unbundled:    unbundled,
	}
}

// rdsUSEast1Variants returns Oracle, SQL Server, and Db2 variants with the
// us-east-1 Price List rates (2026-12-02) for the classes the tests use.
func rdsUSEast1Variants() map[string][]pricing.RDSInstanceVariant {
	return map[string][]pricing.RDSInstanceVariant{
		"db.m5.large/Oracle": {
			testRDSVariant(testLI, "Standard Two", 0.438, 2, false),
			testRDSVariant(testBYOL, "Standard Two", 0.171, 2, false),
			testRDSVariant(testBYOL, "Enterprise", 0.171, 2, false),
		},
		"db.r5.large/Oracle": {
			testRDSVariant(testLI, "Standard Two", 0.482, 2, false),
			testRDSVariant(testBYOL, "Standard Two", 0.233, 2, false),
			testRDSVariant(testBYOL, "Enterprise", 0.233, 2, false),
		},
		"db.m5.large/SQL Server": {
			testRDSVariant(testLI, "Standard", 0.977, 2, false),
			testRDSVariant(testLI, "Web", 0.311, 2, false),
		},
		"db.t3.xlarge/SQL Server": {
			testRDSVariant(testLI, "Standard", 1.044, 4, false),
			testRDSVariant(testLI, "Enterprise", 2.262, 4, false),
			testRDSVariant(testLI, "Web", 0.4, 4, false),
			testRDSVariant(testLI, "Express", 0.35, 4, false),
		},
		"db.m6i.xlarge/SQL Server": {
			testRDSVariant(testLI, "Standard", 1.224, 4, false),
			testRDSVariant(testLI, "Enterprise", 2.336, 4, false),
			testRDSVariant(testLI, "Web", 0.54, 4, false),
			testRDSVariant(testBYOM, "Enterprise Developer", 0.6, 4, false),
		},
		"db.m7i.xlarge/SQL Server": {
			testRDSVariant(testLI, "Standard", 0.356, 4, true),
			testRDSVariant(testLI, "Enterprise", 0.356, 4, true),
			testRDSVariant(testLI, "Web", 0.356, 4, true),
			testRDSVariant(testBYOM, "Standard", 0.356, 4, true),
			testRDSVariant(testBYOM, "Enterprise", 0.356, 4, true),
			testRDSVariant(testBYOM, "Standard Developer", 0.356, 4, true),
			testRDSVariant(testBYOM, "Enterprise Developer", 0.356, 4, true),
		},
		"db.m5.large/Db2": {
			testRDSVariant(testBYOL, "Standard", 0.178, 2, false),
			testRDSVariant(testMkt, "Standard", 0.178, 2, false),
			testRDSVariant(testBYOL, "Advanced", 0.178, 2, false),
			testRDSVariant(testMkt, "Advanced", 0.178, 2, false),
		},
	}
}

// newRDSLicensePlugin returns a plugin over rdsUSEast1Variants plus single
// MySQL rates, with gp2 storage at the us-east-1 rate.
func newRDSLicensePlugin() (*AWSPublicPlugin, *mockPricingClient) {
	mock := newMockPricingClient("us-east-1", "USD")
	mock.rdsVariants = rdsUSEast1Variants()
	mock.rdsInstancePrices["db.m5.large/MySQL"] = 0.171
	mock.rdsInstancePrices["db.r5.large/MySQL"] = 0.24
	mock.rdsInstancePrices["db.m6i.xlarge/MySQL"] = 0.342
	mock.rdsInstancePrices["db.m5.large/PostgreSQL"] = 0.178
	mock.rdsStoragePrices["gp2"] = 0.115
	return NewAWSPublicPlugin("us-east-1", "test", mock, zerolog.Nop()), mock
}

// TestResolveRDSEngine verifies the engine table: each AWS engine value maps
// to its Price List engine, edition, and recommendation family, case- and
// space-insensitively. Unrecognized values are priced as MySQL.
func TestResolveRDSEngine(t *testing.T) {
	cases := []struct {
		input, priceList, edition, family string
		defaulted                         bool
	}{
		{"", "MySQL", "", "mysql", true},
		{"mysql", "MySQL", "", "mysql", false},
		{"MySQL8", "MySQL", "", "mysql", false},
		{"postgres", "PostgreSQL", "", "postgresql", false},
		{"postgres15", "PostgreSQL", "", "postgresql", false},
		{"mariadb", "MariaDB", "", "mariadb", false},
		{"oracle", "Oracle", "", "oracle", false},
		{"oracle-ee", "Oracle", "Enterprise", "oracle", false},
		{"oracle-ee-cdb", "Oracle", "Enterprise", "oracle", false},
		{"oracle-se2", "Oracle", "Standard Two", "oracle", false},
		{" Oracle-SE2-CDB ", "Oracle", "Standard Two", "oracle", false},
		{"sqlserver", "SQL Server", "", "sqlserver", false},
		{"sql-server", "SQL Server", "", "sqlserver", false},
		{"sqlserver-ee", "SQL Server", "Enterprise", "sqlserver", false},
		{"sqlserver-se", "SQL Server", "Standard", "sqlserver", false},
		{"sqlserver-ex", "SQL Server", "Express", "sqlserver", false},
		{"sqlserver-web", "SQL Server", "Web", "sqlserver", false},
		{"sqlserver-dev-ee", "SQL Server", "Enterprise Developer", "sqlserver", false},
		{"db2-se", "Db2", "Standard", "db2", false},
		{"db2-ae", "Db2", "Advanced", "db2", false},
		{"db2-ce", "Db2", "Community", "db2", false},
		{"aurora-postgresql", "MySQL", "", "aurora-postgresql", true},
		{"custom-oracle-ee", "MySQL", "", "custom-oracle-ee", true},
	}
	for _, tc := range cases {
		got := resolveRDSEngineValue(tc.input)
		if got.priceList != tc.priceList || got.edition != tc.edition || got.family != tc.family ||
			got.defaulted != tc.defaulted {
			t.Errorf("resolveRDSEngineValue(%q) = %+v, want %s/%q/%s defaulted=%v",
				tc.input, got, tc.priceList, tc.edition, tc.family, tc.defaulted)
		}
	}
}

// TestEstimateRDS_EngineEditions verifies that each engine value is priced
// from its own engine and edition (issue #511, User Story 1), and that MySQL
// and PostgreSQL are unchanged.
func TestEstimateRDS_EngineEditions(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()
	cases := []struct {
		name, sku, engine string
		wantRate          float64
		wantDetail        string
	}{
		{"sqlserver-se bundled", "db.m6i.xlarge", "sqlserver-se", 1.224, "RDS db.m6i.xlarge SQL Server Standard,"},
		{"oracle-ee is BYOL only", "db.r5.large", "oracle-ee", 0.233, "RDS db.r5.large Oracle Enterprise,"},
		{"sqlserver-web", "db.m5.large", "sqlserver-web", 0.311, "RDS db.m5.large SQL Server Web,"},
		{
			"oracle-se2-cdb like oracle-se2",
			"db.m5.large",
			"oracle-se2-cdb",
			0.438,
			"RDS db.m5.large Oracle Standard Two,",
		},
		{
			"sqlserver-ex priced as Express",
			"db.t3.xlarge",
			"sqlserver-ex",
			0.35,
			"RDS db.t3.xlarge SQL Server Express,",
		},
		{"sqlserver default edition", "db.t3.xlarge", "sqlserver", 1.044, "RDS db.t3.xlarge SQL Server Standard,"},
		{"mysql unchanged", "db.m5.large", "mysql", 0.171, "RDS db.m5.large MySQL,"},
		{"postgres unchanged", "db.m5.large", "postgres", 0.178, "RDS db.m5.large PostgreSQL,"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{
				Resource: rdsTestResource(tc.sku, map[string]string{"engine": tc.engine}),
			})
			if err != nil {
				t.Fatalf("GetProjectedCost: %v", err)
			}
			if !approxEqual(resp.GetUnitPrice(), tc.wantRate) {
				t.Errorf("unit_price = %v, want %v", resp.GetUnitPrice(), tc.wantRate)
			}
			if !strings.HasPrefix(resp.GetBillingDetail(), tc.wantDetail) {
				t.Errorf("billing_detail = %q, want prefix %q", resp.GetBillingDetail(), tc.wantDetail)
			}
			if strings.Contains(resp.GetBillingDetail(), "engine defaulted") {
				t.Errorf("billing_detail = %q, want no engine default note", resp.GetBillingDetail())
			}
		})
	}
}

// TestRDSEntryPointsAgree verifies that GetPricingSpec and GetActualCost price
// an RDS instance from the same rate as GetProjectedCost (issue #511, User
// Story 4): rate_per_unit equals unit_price, and 730 hours of actual cost
// equal cost_per_month.
func TestRDSEntryPointsAgree(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		sku  string
		tags map[string]string
	}{
		{"db.m6i.xlarge", map[string]string{"engine": "sqlserver-se"}},
		{"db.r5.large", map[string]string{"engine": "oracle-ee"}},
		{"db.m5.large", map[string]string{"engine": "oracle-se2"}},
		{"db.t3.xlarge", map[string]string{"engine": "sqlserver-ex"}},
		{"db.m5.large", map[string]string{"engine": "mysql"}},
	}
	for _, tc := range cases {
		name := tc.sku + "/" + tc.tags["engine"]
		t.Run(name, func(t *testing.T) {
			resource := rdsTestResource(tc.sku, tc.tags)
			projected, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: resource})
			if err != nil {
				t.Fatalf("GetProjectedCost: %v", err)
			}
			spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: resource})
			if err != nil {
				t.Fatalf("GetPricingSpec: %v", err)
			}
			if got := spec.GetSpec().GetRatePerUnit(); !approxEqual(got, projected.GetUnitPrice()) {
				t.Errorf("rate_per_unit = %v, want unit_price %v", got, projected.GetUnitPrice())
			}
			actual, err := plugin.GetActualCost(t.Context(), &pbc.GetActualCostRequest{
				ResourceId: "db-" + tc.tags["engine"],
				Start:      timestamppb.New(from),
				End:        timestamppb.New(from.Add(730 * time.Hour)),
				Resource:   resource,
			})
			if err != nil {
				t.Fatalf("GetActualCost: %v", err)
			}
			if len(actual.GetResults()) != 1 {
				t.Fatalf("GetActualCost results = %d, want 1", len(actual.GetResults()))
			}
			if got := actual.GetResults()[0].GetCost(); !approxEqual(got, projected.GetCostPerMonth()) {
				t.Errorf("actual cost for 730h = %v, want cost_per_month %v", got, projected.GetCostPerMonth())
			}
		})
	}
}

// rdsRecommendations returns the recommendations for one RDS instance.
func rdsRecommendations(
	t *testing.T,
	plugin *AWSPublicPlugin,
	sku string,
	tags map[string]string,
) []*pbc.Recommendation {
	t.Helper()
	resp, err := plugin.GetRecommendations(t.Context(), &pbc.GetRecommendationsRequest{
		TargetResources: []*pbc.ResourceDescriptor{rdsTestResource(sku, tags)},
	})
	if err != nil {
		t.Fatalf("GetRecommendations: %v", err)
	}
	return resp.GetRecommendations()
}

// TestGetRecommendations_RDS_EngineFamilies verifies the recommendation rules
// that depend on the engine (issue #511):
//   - output keeps the lower-case engine family;
//   - the Graviton alternative line stays in a MySQL generation upgrade;
//   - a bundled-to-unbundled SQL Server upgrade is skipped, because the
//     unbundled rate excludes the license and the savings would be false;
//   - Aurora and other engines the plugin does not price get none.
func TestGetRecommendations_RDS_EngineFamilies(t *testing.T) {
	plugin, mock := newRDSLicensePlugin()
	mock.rdsInstancePrices["db.m5.large/MySQL"] = 0.171
	mock.rdsInstancePrices["db.m6i.large/MySQL"] = 0.171
	mock.rdsInstancePrices["db.m6g.large/MySQL"] = 0.152

	t.Run("mysql generation upgrade keeps family and Graviton line", func(t *testing.T) {
		recs := rdsRecommendations(t, plugin, "db.m5.large", map[string]string{"engine": "MySQL"})
		var upgrade *pbc.Recommendation
		for _, rec := range recs {
			if rec.GetModify().GetModificationType() == modTypeGenUpgrade {
				upgrade = rec
			}
		}
		if upgrade == nil {
			t.Fatalf("no generation upgrade in %d recommendations", len(recs))
		}
		if got := upgrade.GetModify().GetCurrentConfig()["engine"]; got != "mysql" {
			t.Errorf("current engine = %q, want mysql", got)
		}
		if !strings.Contains(strings.Join(upgrade.GetReasoning(), "\n"), "ARM compatibility") {
			t.Errorf("reasoning = %q, want the Graviton alternative line", upgrade.GetReasoning())
		}
	})

	t.Run("sql server bundled to unbundled is skipped", func(t *testing.T) {
		recs := rdsRecommendations(t, plugin, "db.m6i.xlarge", map[string]string{"engine": "sqlserver-se"})
		if len(recs) != 0 {
			t.Errorf("got %d recommendations, want none: %v", len(recs), recs)
		}
	})

	t.Run("target keeps the current edition and license model", func(t *testing.T) {
		// db.m6i.large sells Oracle Standard Two only as BYOL here. The current
		// db.m5.large defaults to License included, so comparing it with the
		// BYOL target would count the license as savings.
		mock.rdsVariants["db.m6i.large/Oracle"] = []pricing.RDSInstanceVariant{
			testRDSVariant(testBYOL, "Standard Two", 0.17, 2, false),
		}
		recs := rdsRecommendations(t, plugin, "db.m5.large", map[string]string{"engine": "oracle-se2"})
		if len(recs) != 0 {
			t.Errorf("got %d recommendations, want none: %v", len(recs), recs)
		}
	})

	t.Run("aurora is skipped", func(t *testing.T) {
		recs := rdsRecommendations(t, plugin, "db.m5.large", map[string]string{"engine": "aurora-mysql"})
		if len(recs) != 0 {
			t.Errorf("got %d recommendations, want none", len(recs))
		}
	})
}
