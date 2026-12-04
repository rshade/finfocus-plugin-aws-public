package plugin

import (
	"bytes"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/protobuf/types/known/structpb"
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
	// testNoLicense is the Price List model of MySQL and PostgreSQL rows.
	testNoLicense = "No license required"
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
	case testNoLicense, "":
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

// unbundledSQLServerVariants returns the seven SQL Server variants AWS sells
// on an unbundled class: every edition and model at the same instance-only
// rate, each with the operation that keys its license fee.
func unbundledSQLServerVariants(rate float64, vcpu int) []pricing.RDSInstanceVariant {
	variant := func(license, edition, operation string) pricing.RDSInstanceVariant {
		v := testRDSVariant(license, edition, rate, vcpu, true)
		v.Operation = operation
		v.WindowsMultiplier = 1
		return v
	}
	return []pricing.RDSInstanceVariant{
		variant(testLI, "Standard", "CreateDBInstance:0012"),
		variant(testLI, "Enterprise", "CreateDBInstance:0015"),
		variant(testLI, "Web", "CreateDBInstance:0011"),
		variant(testBYOM, "Standard", "CreateDBInstance:0052"),
		variant(testBYOM, "Enterprise", "CreateDBInstance:0053"),
		variant(testBYOM, "Standard Developer", "CreateDBInstance:0050"),
		variant(testBYOM, "Enterprise Developer", "CreateDBInstance:0051"),
	}
}

// rdsUSEast1LicenseFees returns the us-east-1 AmazonRDSOCPULicenseFees rates
// (2026-11-20) by operation: SQL Server Enterprise, Standard, and Web, and the
// Windows fee every unbundled row pays.
func rdsUSEast1LicenseFees() map[string]pricing.RDSLicenseFee {
	const windows = 0.046
	return map[string]pricing.RDSLicenseFee{
		"CreateDBInstance:0015": {SQLServerPerVCPUHour: 0.375, WindowsPerVCPUHour: windows},
		"CreateDBInstance:0012": {SQLServerPerVCPUHour: 0.12, WindowsPerVCPUHour: windows},
		"CreateDBInstance:0011": {SQLServerPerVCPUHour: 0.017, WindowsPerVCPUHour: windows},
		"CreateDBInstance:0050": {WindowsPerVCPUHour: windows},
		"CreateDBInstance:0051": {WindowsPerVCPUHour: windows},
		"CreateDBInstance:0052": {WindowsPerVCPUHour: windows},
		"CreateDBInstance:0053": {WindowsPerVCPUHour: windows},
	}
}

// rdsUSEast1Variants returns Oracle, SQL Server, and Db2 variants with the
// us-east-1 Price List rates (2026-12-02) for the classes the tests use.
func rdsUSEast1Variants() map[string][]pricing.RDSInstanceVariant {
	return map[string][]pricing.RDSInstanceVariant{
		// Engines that sell no license: the label never names a model.
		"db.m5.large/MySQL":      {testRDSVariant(testNoLicense, "", 0.171, 2, false)},
		"db.m5.large/PostgreSQL": {testRDSVariant(testNoLicense, "", 0.178, 2, false)},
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
		"db.m7i.xlarge/SQL Server":  unbundledSQLServerVariants(0.356, 4),
		"db.m7i.2xlarge/SQL Server": unbundledSQLServerVariants(0.712, 4),
		"db.m7i.large/SQL Server":   unbundledSQLServerVariants(0.178, 2),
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
	mock.rdsLicenseFees = rdsUSEast1LicenseFees()
	mock.rdsInstancePrices["db.r5.large/MySQL"] = 0.24
	mock.rdsInstancePrices["db.m6i.xlarge/MySQL"] = 0.342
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
		{
			"sqlserver-se bundled",
			"db.m6i.xlarge",
			"sqlserver-se",
			1.224,
			"RDS db.m6i.xlarge SQL Server Standard (License included),",
		},
		{
			"oracle-ee is BYOL only",
			"db.r5.large",
			"oracle-ee",
			0.233,
			"RDS db.r5.large Oracle Enterprise (Bring your own license),",
		},
		{"sqlserver-web", "db.m5.large", "sqlserver-web", 0.311, "RDS db.m5.large SQL Server Web (License included),"},
		{
			"oracle-se2-cdb like oracle-se2",
			"db.m5.large",
			"oracle-se2-cdb",
			0.438,
			"RDS db.m5.large Oracle Standard Two (License included),",
		},
		{
			"sqlserver-ex priced as Express",
			"db.t3.xlarge",
			"sqlserver-ex",
			0.35,
			"RDS db.t3.xlarge SQL Server Express (License included),",
		},
		{
			"sqlserver default edition",
			"db.t3.xlarge",
			"sqlserver",
			1.044,
			"RDS db.t3.xlarge SQL Server Standard (License included),",
		},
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
// equal cost_per_month. The cases cover each story: editions, declared
// license models, and the unbundled SQL Server license.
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
		{"db.m5.large", map[string]string{"engine": "oracle-se2", "licenseModel": "bring-your-own-license"}},
		{"db.m7i.2xlarge", map[string]string{"engine": "sqlserver-se"}},
		{"db.m7i.2xlarge", map[string]string{"engine": "sqlserver-se", "licenseModel": "bring-your-own-media"}},
		{"db.m7i.2xlarge", map[string]string{"engine": "sqlserver-dev-ee"}},
		{"db.m7i.large", map[string]string{"engine": "sqlserver-web"}},
	}
	for _, tc := range cases {
		name := tc.sku + "/" + tc.tags["engine"] + "/" + tc.tags["licenseModel"]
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
//   - a bundled-to-unbundled SQL Server upgrade compares full rates, license
//     included, and is skipped when the target's license rate is missing;
//   - Aurora and other engines the plugin does not price get none.
func TestGetRecommendations_RDS_EngineFamilies(t *testing.T) {
	plugin, mock := newRDSLicensePlugin()
	mock.rdsVariants["db.m6i.large/MySQL"] = []pricing.RDSInstanceVariant{
		testRDSVariant(testNoLicense, "", 0.171, 2, false),
	}
	mock.rdsVariants["db.m6g.large/MySQL"] = []pricing.RDSInstanceVariant{
		testRDSVariant(testNoLicense, "", 0.152, 2, false),
	}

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

	t.Run("sql server bundled to unbundled compares full rates", func(t *testing.T) {
		// db.m6i.xlarge Standard includes the license at 1.224/hr. db.m7i.xlarge
		// is 0.356/hr plus 4 vCPU x (0.12 + 0.046) = 1.020/hr.
		recs := rdsRecommendations(t, plugin, "db.m6i.xlarge", map[string]string{"engine": "sqlserver-se"})
		if len(recs) != 1 || !approxEqual(recs[0].GetImpact().GetEstimatedSavings(), 148.92) {
			t.Fatalf("recommendations = %v, want one upgrade saving 148.92", recs)
		}
		if got := recs[0].GetModify().GetRecommendedConfig()["engine"]; got != "sqlserver" {
			t.Errorf("recommended engine = %q, want sqlserver", got)
		}
	})

	t.Run("sql server target with no license rate is skipped", func(t *testing.T) {
		mock.rdsLicenseFees = nil
		defer func() { mock.rdsLicenseFees = rdsUSEast1LicenseFees() }()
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

	t.Run("target keeps the edition selected for an engine without one", func(t *testing.T) {
		// "sqlserver" names no edition, so db.m5.large defaults to Standard.
		// db.m6i.large sells only the cheaper Web edition here; querying the
		// target without the current edition would price Standard against Web.
		mock.rdsVariants["db.m6i.large/SQL Server"] = []pricing.RDSInstanceVariant{
			testRDSVariant(testLI, "Web", 0.3, 2, false),
		}
		defer delete(mock.rdsVariants, "db.m6i.large/SQL Server")
		recs := rdsRecommendations(t, plugin, "db.m5.large", map[string]string{"engine": "sqlserver"})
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

// TestParseRDSLicenseModel verifies the licenseModel allow-list (FR-006): the
// six AWS values map to their Price List filter, empty and the Pulumi unknown
// placeholder are silently undeclared, and anything else is reported.
func TestParseRDSLicenseModel(t *testing.T) {
	cases := []struct {
		raw, filter, declared, unrecognized string
	}{
		{"", "", "", ""},
		{pulumiUnknownValue, "", "", ""},
		{"license-included", pricing.RDSLicenseIncluded, "license-included", ""},
		{" Bring-Your-Own-License ", pricing.RDSLicenseBYOL, "bring-your-own-license", ""},
		{"bring-your-own-media", pricing.RDSLicenseBYOM, "bring-your-own-media", ""},
		{"marketplace-license", pricing.RDSLicenseMarketplace, "marketplace-license", ""},
		{"general-public-license", "", "general-public-license", ""},
		{"postgresql-license", "", "postgresql-license", ""},
		{"byol", "", "", "byol"},
	}
	for _, tc := range cases {
		got := parseRDSLicenseModel(map[string]string{"licenseModel": tc.raw})
		if got.filter != tc.filter || got.declared != tc.declared || got.unrecognized != tc.unrecognized {
			t.Errorf("parseRDSLicenseModel(%q) = %+v, want filter %q declared %q unrecognized %q",
				tc.raw, got, tc.filter, tc.declared, tc.unrecognized)
		}
	}
}

// TestEstimateRDS_LicenseModel verifies pricing by the declared licenseModel
// (issue #511, User Story 2) on the us-east-1 db.m5.large rates.
func TestEstimateRDS_LicenseModel(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()
	const seDefaultDetail = "RDS db.m5.large Oracle Standard Two (License included), 730 hrs/month + 20GB gp2 storage " +
		"(license model defaulted to License included, storage type defaulted, size defaulted to 20GB)"
	const seDeclaredDetail = "RDS db.m5.large Oracle Standard Two (License included), 730 hrs/month + 20GB gp2 storage " +
		"(storage type defaulted, size defaulted to 20GB)"
	seBreakdown := map[string]float64{"compute": 124.83, "license": 194.91, "storage": 2.3}

	cases := []struct {
		name          string
		engine, model string
		wantCost      float64
		wantRate      float64
		wantDetail    string
		wantBreakdown map[string]float64
		wantDefault   bool
	}{
		{"oracle-se2 no model", "oracle-se2", "", 322.04, 0.438, seDefaultDetail, seBreakdown, true},
		{"oracle-se2 placeholder", "oracle-se2", pulumiUnknownValue, 322.04, 0.438, seDefaultDetail, seBreakdown, true},
		{"oracle-se2 license-included", "oracle-se2", "license-included", 322.04, 0.438, seDeclaredDetail,
			seBreakdown, false},
		{"oracle-se2 BYOL", "oracle-se2", "bring-your-own-license", 127.13, 0.171,
			"RDS db.m5.large Oracle Standard Two (Bring your own license), 730 hrs/month + 20GB gp2 storage " +
				"(storage type defaulted, size defaulted to 20GB)", nil, false},
		{"oracle-ee sells BYOL only", "oracle-ee", "", 127.13, 0.171,
			"RDS db.m5.large Oracle Enterprise (Bring your own license), 730 hrs/month + 20GB gp2 storage " +
				"(storage type defaulted, size defaulted to 20GB)", nil, false},
		{"oracle-se2 unrecognized", "oracle-se2", "byol", 322.04, 0.438,
			"RDS db.m5.large Oracle Standard Two (License included), 730 hrs/month + 20GB gp2 storage " +
				"(licenseModel \"byol\" not recognized; default license model used, storage type defaulted, " +
				"size defaulted to 20GB)", seBreakdown, true},
		{"db2-se BYOL", "db2-se", "bring-your-own-license", 132.24, 0.178,
			"RDS db.m5.large Db2 Standard (Bring your own license), 730 hrs/month + 20GB gp2 storage " +
				"(storage type defaulted, size defaulted to 20GB)", nil, false},
		{"db2-se marketplace", "db2-se", "marketplace-license", 132.24, 0.178,
			"RDS db.m5.large Db2 Standard (Marketplace), 730 hrs/month + 20GB gp2 storage " +
				"(storage type defaulted, size defaulted to 20GB)", nil, false},
		{"mysql general-public-license", "mysql", "general-public-license", 127.13, 0.171,
			"RDS db.m5.large MySQL, 730 hrs/month + 20GB gp2 storage (storage type defaulted, size defaulted to 20GB)",
			nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tags := map[string]string{"engine": tc.engine}
			if tc.model != "" {
				tags["licenseModel"] = tc.model
			}
			resp := projected(t, plugin, rdsTestResource("db.m5.large", tags))
			if !approxEqual(resp.GetCostPerMonth(), tc.wantCost) || !approxEqual(resp.GetUnitPrice(), tc.wantRate) {
				t.Errorf("cost_per_month = %v, unit_price = %v, want %v, %v",
					resp.GetCostPerMonth(), resp.GetUnitPrice(), tc.wantCost, tc.wantRate)
			}
			if resp.GetBillingDetail() != tc.wantDetail {
				t.Errorf("billing_detail = %q\nwant %q", resp.GetBillingDetail(), tc.wantDetail)
			}
			assertBreakdown(t, resp, tc.wantBreakdown)
			defaults := resp.GetMetadata()["defaults_applied"]
			if got := strings.Contains(defaults, "license_model=license-included"); got != tc.wantDefault {
				t.Errorf("defaults_applied = %q, want license_model default %v", defaults, tc.wantDefault)
			}
		})
	}
}

// assertBreakdown checks cost_breakdown against want (nil means no
// breakdown) and runs the SDK validator, which requires the entries to sum
// to cost_per_month.
func assertBreakdown(t *testing.T, resp *pbc.GetProjectedCostResponse, want map[string]float64) {
	t.Helper()
	got := resp.GetCostBreakdown()
	if len(got) != len(want) {
		t.Fatalf("cost_breakdown = %v, want %v", got, want)
	}
	for key, value := range want {
		if !approxEqual(got[key], value) {
			t.Errorf("cost_breakdown[%s] = %v, want %v", key, got[key], value)
		}
	}
	if err := pluginsdk.ValidateGetProjectedCostResponse(resp); err != nil {
		t.Errorf("ValidateGetProjectedCostResponse: %v", err)
	}
}

// TestEstimateRDS_LicenseModelSources verifies that licenseModel is read from
// attributes before tags, and that the license_model tag is accepted.
func TestEstimateRDS_LicenseModelSources(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()

	snake := projected(t, plugin, rdsTestResource("db.m5.large", map[string]string{
		"engine": "oracle-se2", "license_model": "bring-your-own-license",
	}))
	if !approxEqual(snake.GetUnitPrice(), 0.171) {
		t.Errorf("license_model tag: unit_price = %v, want 0.171", snake.GetUnitPrice())
	}

	resource := rdsTestResource("db.m5.large", map[string]string{
		"engine": "oracle-se2", "licenseModel": "license-included",
	})
	attrs, err := structpb.NewStruct(map[string]any{"licenseModel": "bring-your-own-license"})
	if err != nil {
		t.Fatal(err)
	}
	resource.Attributes = attrs
	attr := projected(t, plugin, resource)
	if !approxEqual(attr.GetUnitPrice(), 0.171) {
		t.Errorf("attribute over tag: unit_price = %v, want 0.171", attr.GetUnitPrice())
	}

	// The Terraform attribute name still beats the Pulumi tag name: every
	// attribute key is checked before any tag.
	snakeAttrs, err := structpb.NewStruct(map[string]any{"license_model": "bring-your-own-license"})
	if err != nil {
		t.Fatal(err)
	}
	resource.Attributes = snakeAttrs
	snakeAttr := projected(t, plugin, resource)
	if !approxEqual(snakeAttr.GetUnitPrice(), 0.171) {
		t.Errorf("license_model attribute over licenseModel tag: unit_price = %v, want 0.171",
			snakeAttr.GetUnitPrice())
	}

	// The Pulumi unknown placeholder declares nothing, so it must not hide a
	// value the host passed under the other name.
	unknown := rdsTestResource("db.m5.large", map[string]string{
		"engine": "oracle-se2", "license_model": "bring-your-own-license",
	})
	unknownAttrs, err := structpb.NewStruct(map[string]any{"licenseModel": pulumiUnknownValue})
	if err != nil {
		t.Fatal(err)
	}
	unknown.Attributes = unknownAttrs
	if got := projected(t, plugin, unknown).GetUnitPrice(); !approxEqual(got, 0.171) {
		t.Errorf("unknown licenseModel attribute over license_model tag: unit_price = %v, want 0.171", got)
	}
}

// TestResolveRDSEngine_CapitalizedKey verifies that every RPC reads the
// engine from "engine", then "Engine". Recommendations already read both; the
// cost RPCs priced {Engine: oracle-se2} as MySQL.
func TestResolveRDSEngine_CapitalizedKey(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()
	resp := projected(t, plugin, rdsTestResource("db.m5.large", map[string]string{"Engine": "oracle-se2"}))
	if !approxEqual(resp.GetUnitPrice(), 0.438) || !strings.Contains(resp.GetBillingDetail(), "Oracle Standard Two") {
		t.Errorf("GetProjectedCost = %v, %q; want 0.438 for Oracle Standard Two",
			resp.GetUnitPrice(), resp.GetBillingDetail())
	}
	if got := resolveRDSEngine(map[string]string{"engine": "mysql", "Engine": "oracle-se2"}); got.priceList != "MySQL" {
		t.Errorf("engine beats Engine: got %q, want MySQL", got.priceList)
	}
}

// TestRDSLicenseShare verifies the hourly license share used for
// cost_breakdown: the unbundled license when present, otherwise License
// included minus a strictly cheaper same-edition BYOL rate. A BYOL rate that
// is not cheaper gives no share, so compute never exceeds the instance cost.
func TestRDSLicenseShare(t *testing.T) {
	cases := []struct {
		name   string
		rate   pricing.RDSInstanceRate
		want   float64
		wantOK bool
	}{
		{"unbundled license", pricing.RDSInstanceRate{HourlyRate: 0.712, LicenseHourly: 0.664}, 0.664, true},
		{"oracle SE2 BYOL twin", pricing.RDSInstanceRate{
			HourlyRate: 0.438, LicenseModel: pricing.RDSLicenseIncluded, BYOLHourly: 0.171,
		}, 0.267, true},
		{"BYOL twin not cheaper", pricing.RDSInstanceRate{
			HourlyRate: 0.438, LicenseModel: pricing.RDSLicenseIncluded, BYOLHourly: 0.5,
		}, 0, false},
		{"BYOL twin at the same rate", pricing.RDSInstanceRate{
			HourlyRate: 0.438, LicenseModel: pricing.RDSLicenseIncluded, BYOLHourly: 0.438,
		}, 0, false},
		{"selected row is BYOL", pricing.RDSInstanceRate{
			HourlyRate: 0.171, LicenseModel: pricing.RDSLicenseBYOL, BYOLHourly: 0.171,
		}, 0, false},
	}
	for _, tc := range cases {
		got, ok := rdsLicenseShare(tc.rate)
		if ok != tc.wantOK || !approxEqual(got, tc.want) {
			t.Errorf("%s: rdsLicenseShare = %v, %v; want %v, %v", tc.name, got, ok, tc.want, tc.wantOK)
		}
	}
}

// TestEstimateRDS_LicenseModelUnrecognizedLogs verifies that an unrecognized
// licenseModel logs one warning naming the field and the RPC, never the value
// itself, and that empty values and the Pulumi placeholder log nothing
// (FR-006). GetProjectedCost and GetPricingSpec both warn.
func TestEstimateRDS_LicenseModelUnrecognizedLogs(t *testing.T) {
	for _, tc := range []struct {
		value    string
		wantWarn bool
	}{{"Not-A-Model-7f3", true}, {"", false}, {pulumiUnknownValue, false}} {
		var logs bytes.Buffer
		mock := newMockPricingClient("us-east-1", "USD")
		mock.rdsVariants = rdsUSEast1Variants()
		mock.rdsStoragePrices["gp2"] = 0.115
		plugin := NewAWSPublicPlugin("us-east-1", "test", mock, zerolog.New(&logs).Level(zerolog.WarnLevel))
		resource := rdsTestResource("db.m5.large", map[string]string{
			"engine": "oracle-se2", "licenseModel": tc.value,
		})

		projected(t, plugin, resource)
		if _, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: resource}); err != nil {
			t.Fatalf("GetPricingSpec: %v", err)
		}
		out := logs.String()
		for _, operation := range []string{"GetProjectedCost", "GetPricingSpec"} {
			warned := strings.Contains(out, `"field":"licenseModel"`) &&
				strings.Contains(out, `"operation":"`+operation+`"`)
			if warned != tc.wantWarn {
				t.Errorf("licenseModel %q, %s: warning logged = %v, want %v; logs: %s",
					tc.value, operation, warned, tc.wantWarn, out)
			}
		}
		if tc.value != "" && strings.Contains(out, tc.value) {
			t.Errorf("licenseModel %q: the value reached the log: %s", tc.value, out)
		}
	}
}

// TestRDSLicenseModelNotSold verifies that a declared model the class,
// engine, and edition do not sell is never priced as another model (FR-007):
// GetProjectedCost returns $0 naming the model, GetActualCost returns no
// results, and GetPricingSpec returns its not-found spec.
func TestRDSLicenseModelNotSold(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()
	resource := rdsTestResource("db.m5.large", map[string]string{
		"engine": "oracle-ee", "licenseModel": "license-included",
	})

	resp := projected(t, plugin, resource)
	const wantDetail = `RDS Oracle Enterprise (license model license-included) instance type "db.m5.large" ` +
		`not found in pricing data`
	if resp.GetCostPerMonth() != 0 || resp.GetBillingDetail() != wantDetail {
		t.Errorf("GetProjectedCost = %v, %q; want 0, %q", resp.GetCostPerMonth(), resp.GetBillingDetail(), wantDetail)
	}

	// An engine that names no edition still names the model it could not find.
	noEdition := projected(t, plugin, rdsTestResource("db.m5.large", map[string]string{
		"engine": "oracle", "licenseModel": "bring-your-own-media",
	}))
	const wantNoEdition = `RDS Oracle (license model bring-your-own-media) instance type "db.m5.large" ` +
		`not found in pricing data`
	if noEdition.GetBillingDetail() != wantNoEdition {
		t.Errorf("engine oracle: billing_detail = %q, want %q", noEdition.GetBillingDetail(), wantNoEdition)
	}

	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	actual, err := plugin.GetActualCost(t.Context(), &pbc.GetActualCostRequest{
		ResourceId: "db-oracle-ee",
		Start:      timestamppb.New(from),
		End:        timestamppb.New(from.Add(730 * time.Hour)),
		Resource:   resource,
	})
	if err != nil {
		t.Fatalf("GetActualCost: %v", err)
	}
	if len(actual.GetResults()) != 0 {
		t.Errorf("GetActualCost results = %v, want none", actual.GetResults())
	}

	spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: resource})
	if err != nil {
		t.Fatalf("GetPricingSpec: %v", err)
	}
	const wantAssumption = "Instance type db.m5.large with engine Oracle Enterprise and license model " +
		"license-included not found"
	if spec.GetSpec().GetRatePerUnit() != 0 || !slices.Contains(spec.GetSpec().GetAssumptions(), wantAssumption) {
		t.Errorf("GetPricingSpec = %v, %q; want 0 and %q",
			spec.GetSpec().GetRatePerUnit(), spec.GetSpec().GetAssumptions(), wantAssumption)
	}
}

// TestRDSPricingSpec_LicenseModel verifies that the pricing spec names the
// edition and license model, and uses the declared model's rate.
func TestRDSPricingSpec_LicenseModel(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()
	spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{
		Resource: rdsTestResource("db.m5.large", map[string]string{
			"engine": "oracle-se2", "licenseModel": "bring-your-own-license",
		}),
	})
	if err != nil {
		t.Fatalf("GetPricingSpec: %v", err)
	}
	const want = "Database engine: Oracle Standard Two (Bring your own license)"
	if !approxEqual(spec.GetSpec().GetRatePerUnit(), 0.171) || spec.GetSpec().GetAssumptions()[0] != want {
		t.Errorf("GetPricingSpec = %v, %q; want 0.171 and %q",
			spec.GetSpec().GetRatePerUnit(), spec.GetSpec().GetAssumptions(), want)
	}

	for value, note := range map[string]string{
		"":     "license model defaulted to License included",
		"byol": `licenseModel "byol" not recognized; default license model used`,
	} {
		spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{
			Resource: rdsTestResource("db.m5.large", map[string]string{"engine": "oracle-se2", "licenseModel": value}),
		})
		if err != nil {
			t.Fatalf("GetPricingSpec: %v", err)
		}
		if !slices.Contains(spec.GetSpec().GetAssumptions(), note) {
			t.Errorf("licenseModel %q: assumptions = %q, want %q", value, spec.GetSpec().GetAssumptions(), note)
		}
	}
}

// TestEstimateRDS_LicenseWithExtendedSupport verifies that the license share
// and the extended support fee are separate breakdown components that sum to
// cost_per_month. AWS publishes no Oracle extended support rate today; the
// mock rate only exercises how the components combine.
func TestEstimateRDS_LicenseWithExtendedSupport(t *testing.T) {
	plugin, mock := newRDSLicensePlugin()
	mock.rdsExtendedRates["Oracle/19/1-2"] = 0.1

	resp := projected(t, plugin, rdsTestResource("db.m5.large", map[string]string{
		"engine": "oracle-se2", "support_type": "extended", "engine_version": "19.0.0.0",
	}))
	assertBreakdown(t, resp, map[string]float64{
		"compute": 124.83, "license": 194.91, "storage": 2.3, "extended_support": 146,
	})
	if !approxEqual(resp.GetUnitPrice(), 0.438) {
		t.Errorf("unit_price = %v, want 0.438 (extended support stays out)", resp.GetUnitPrice())
	}

	// With no license share (BYOL) there is no license component at all.
	byol := projected(t, plugin, rdsTestResource("db.m5.large", map[string]string{
		"engine": "oracle-se2", "support_type": "extended", "engine_version": "19.0.0.0",
		"licenseModel": "bring-your-own-license",
	}))
	assertBreakdown(t, byol, map[string]float64{"compute": 124.83, "storage": 2.3, "extended_support": 146})
}

// TestGetRecommendations_RDS_DeclaredLicenseModel verifies that a declared
// model prices both sides of a recommendation: a BYOL instance is compared
// with the target's BYOL rate, and a target with no BYOL row is skipped.
func TestGetRecommendations_RDS_DeclaredLicenseModel(t *testing.T) {
	plugin, mock := newRDSLicensePlugin()
	byol := map[string]string{"engine": "oracle-se2", "licenseModel": "bring-your-own-license"}

	mock.rdsVariants["db.m6i.large/Oracle"] = []pricing.RDSInstanceVariant{
		testRDSVariant(testLI, "Standard Two", 0.40, 2, false),
		testRDSVariant(testBYOL, "Standard Two", 0.16, 2, false),
	}
	recs := rdsRecommendations(t, plugin, "db.m5.large", byol)
	if len(recs) != 1 || !approxEqual(recs[0].GetImpact().GetEstimatedSavings(), (0.171-0.16)*730) {
		t.Fatalf("recommendations = %v, want one BYOL-to-BYOL upgrade saving %v", recs, (0.171-0.16)*730)
	}

	mock.rdsVariants["db.m6i.large/Oracle"] = []pricing.RDSInstanceVariant{
		testRDSVariant(testLI, "Standard Two", 0.40, 2, false),
	}
	if recs := rdsRecommendations(t, plugin, "db.m5.large", byol); len(recs) != 0 {
		t.Errorf("target without BYOL: got %d recommendations, want none", len(recs))
	}
}

// TestEstimateRDS_LicenseModelFromTerraform verifies that Terraform's
// license_model reaches the estimate: finfocus core converts state keys to
// camelCase (license_model becomes licenseModel), and the BYOL rate is used.
func TestEstimateRDS_LicenseModelFromTerraform(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()
	state := []byte(`{"version": 4, "resources": [{"mode": "managed", "type": "aws_db_instance", "name": "db",
		"instances": [{"attributes": {"instance_class": "db.m5.large", "engine": "oracle-se2",
		"license_model": "bring-your-own-license"}}]}]}`)
	resource := resourceFromTerraformState(t, state, "aws:rds/instance:Instance")

	resp := projected(t, plugin, resource)
	if !approxEqual(resp.GetUnitPrice(), 0.171) {
		t.Errorf("unit_price = %v, want 0.171 (Oracle Standard Two BYOL)", resp.GetUnitPrice())
	}
}

// TestEstimateRDS_UnbundledSQLServerLicense verifies the SQL Server license on
// unbundled classes (issue #511, User Story 3): unit_price is the instance
// rate plus vCPU x (SQL Server + Windows), and cost_breakdown splits it.
func TestEstimateRDS_UnbundledSQLServerLicense(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()
	cases := []struct {
		name, sku, engine, model string
		wantRate                 float64
		wantDetail               string
		wantBreakdown            map[string]float64
	}{
		{"standard", "db.m7i.2xlarge", "sqlserver-se", "", 1.376,
			"RDS db.m7i.2xlarge SQL Server Standard (License included), 730 hrs/month + 20GB gp2 storage " +
				"+ SQL Server and Windows license, 4 vCPU x $0.1660/vCPU-hr (license model defaulted to " +
				"License included, storage type defaulted, size defaulted to 20GB)",
			map[string]float64{"compute": 519.76, "license": 484.72, "storage": 2.3}},
		{"enterprise", "db.m7i.2xlarge", "sqlserver-ee", "", 2.396,
			"RDS db.m7i.2xlarge SQL Server Enterprise (License included), 730 hrs/month + 20GB gp2 storage " +
				"+ SQL Server and Windows license, 4 vCPU x $0.4210/vCPU-hr (license model defaulted to " +
				"License included, storage type defaulted, size defaulted to 20GB)",
			map[string]float64{"compute": 519.76, "license": 1229.32, "storage": 2.3}},
		{"bring your own media pays Windows only", "db.m7i.2xlarge", "sqlserver-se", "bring-your-own-media", 0.896,
			"RDS db.m7i.2xlarge SQL Server Standard (Bring your own media), 730 hrs/month + 20GB gp2 storage " +
				"+ Windows license, 4 vCPU x $0.0460/vCPU-hr (storage type defaulted, size defaulted to 20GB)",
			map[string]float64{"compute": 519.76, "license": 134.32, "storage": 2.3}},
		{"developer edition pays Windows only", "db.m7i.2xlarge", "sqlserver-dev-ee", "", 0.896,
			"RDS db.m7i.2xlarge SQL Server Enterprise Developer (Bring your own media), 730 hrs/month " +
				"+ 20GB gp2 storage + Windows license, 4 vCPU x $0.0460/vCPU-hr (storage type defaulted, " +
				"size defaulted to 20GB)",
			map[string]float64{"compute": 519.76, "license": 134.32, "storage": 2.3}},
		{"under 4 vCPU", "db.m7i.large", "sqlserver-se", "", 0.510,
			"RDS db.m7i.large SQL Server Standard (License included), 730 hrs/month + 20GB gp2 storage " +
				"+ SQL Server and Windows license, 2 vCPU x $0.1660/vCPU-hr (license model defaulted to " +
				"License included, storage type defaulted, size defaulted to 20GB) " +
				"(Microsoft 4-vCPU SQL Server license minimum may apply)",
			map[string]float64{"compute": 129.94, "license": 242.36, "storage": 2.3}},
		{"bundled class adds nothing", "db.m6i.xlarge", "sqlserver-se", "", 1.224,
			"RDS db.m6i.xlarge SQL Server Standard (License included), 730 hrs/month + 20GB gp2 storage " +
				"(storage type defaulted, size defaulted to 20GB)", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tags := map[string]string{"engine": tc.engine}
			if tc.model != "" {
				tags["licenseModel"] = tc.model
			}
			resp := projected(t, plugin, rdsTestResource(tc.sku, tags))
			if !approxEqual(resp.GetUnitPrice(), tc.wantRate) {
				t.Errorf("unit_price = %v, want %v", resp.GetUnitPrice(), tc.wantRate)
			}
			if resp.GetBillingDetail() != tc.wantDetail {
				t.Errorf("billing_detail = %q\nwant %q", resp.GetBillingDetail(), tc.wantDetail)
			}
			assertBreakdown(t, resp, tc.wantBreakdown)
		})
	}
}

// TestEstimateRDS_UnbundledLicenseMissing verifies that an unbundled SQL
// Server class whose license rate is missing is priced instance-only and says
// so, instead of quoting a compute-only rate as license included (FR-011).
func TestEstimateRDS_UnbundledLicenseMissing(t *testing.T) {
	plugin, mock := newRDSLicensePlugin()
	mock.rdsLicenseFees = nil
	resource := rdsTestResource("db.m7i.2xlarge", map[string]string{"engine": "sqlserver-se"})

	resp := projected(t, plugin, resource)
	const wantDetail = "RDS db.m7i.2xlarge SQL Server Standard (License included), 730 hrs/month + 20GB gp2 storage " +
		"(license model defaulted to License included, storage type defaulted, size defaulted to 20GB) " +
		"(SQL Server license billed separately on this instance class; not included)"
	if !approxEqual(resp.GetUnitPrice(), 0.712) || resp.GetBillingDetail() != wantDetail {
		t.Errorf("GetProjectedCost = %v, %q\nwant 0.712, %q", resp.GetUnitPrice(), resp.GetBillingDetail(), wantDetail)
	}
	assertBreakdown(t, resp, nil)

	spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: resource})
	if err != nil {
		t.Fatalf("GetPricingSpec: %v", err)
	}
	const wantLine = "SQL Server license billed separately on this instance class; not included"
	if !approxEqual(spec.GetSpec().GetRatePerUnit(), 0.712) ||
		!slices.Contains(spec.GetSpec().GetAssumptions(), wantLine) {
		t.Errorf("GetPricingSpec = %v, %q; want 0.712 and %q",
			spec.GetSpec().GetRatePerUnit(), spec.GetSpec().GetAssumptions(), wantLine)
	}
}

// TestRDSPricingSpec_UnbundledLicense verifies that the pricing spec rate
// includes the unbundled license and an assumption states it.
func TestRDSPricingSpec_UnbundledLicense(t *testing.T) {
	plugin, _ := newRDSLicensePlugin()
	spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{
		Resource: rdsTestResource("db.m7i.2xlarge", map[string]string{"engine": "sqlserver-se"}),
	})
	if err != nil {
		t.Fatalf("GetPricingSpec: %v", err)
	}
	const wantLine = "Includes SQL Server and Windows license: $0.6640/hr (4 vCPU)"
	if !approxEqual(spec.GetSpec().GetRatePerUnit(), 1.376) ||
		!slices.Contains(spec.GetSpec().GetAssumptions(), wantLine) {
		t.Errorf("GetPricingSpec = %v, %q; want 1.376 and %q",
			spec.GetSpec().GetRatePerUnit(), spec.GetSpec().GetAssumptions(), wantLine)
	}
}

// TestRDSLicenseFreshness verifies that a response priced with the license
// offer reports the older of the RDS and license publication dates, and a
// bundled class reports the RDS date (FR-018). GetPluginInfo metadata lists
// pricing_version.rdslicense.
func TestRDSLicenseFreshness(t *testing.T) {
	plugin, mock := newRDSLicensePlugin()
	rdsMeta := pricing.PricingMetadata{PublicationDate: "2026-12-02T14:22:57Z", Version: "20261202142257"}
	licenseMeta := pricing.PricingMetadata{PublicationDate: "2026-11-20T22:40:14Z", Version: "20261120224014"}
	mock.pricingMeta = map[string]pricing.PricingMetadata{
		pricing.ServiceRDS:        rdsMeta,
		pricing.ServiceRDSLicense: licenseMeta,
	}

	for _, tc := range []struct {
		sku       string
		wantAsOf  string
		wantVerOf string
	}{
		{"db.m7i.2xlarge", licenseMeta.PublicationDate, licenseMeta.Version},
		{"db.m6i.xlarge", rdsMeta.PublicationDate, rdsMeta.Version},
	} {
		resource := rdsTestResource(tc.sku, map[string]string{"engine": "sqlserver-se"})
		resp := projected(t, plugin, resource)
		meta := resp.GetMetadata()
		if meta["pricing_as_of"] != tc.wantAsOf || meta["pricing_version"] != tc.wantVerOf {
			t.Errorf("%s projected metadata = %v, want pricing_as_of %s, version %s",
				tc.sku, meta, tc.wantAsOf, tc.wantVerOf)
		}
		if _, leaked := meta[metadataKeyLicenseOffer]; leaked {
			t.Errorf("%s projected metadata leaks %q: %v", tc.sku, metadataKeyLicenseOffer, meta)
		}
		spec, err := plugin.GetPricingSpec(t.Context(), &pbc.GetPricingSpecRequest{Resource: resource})
		if err != nil {
			t.Fatalf("GetPricingSpec: %v", err)
		}
		specMeta := spec.GetSpec().GetPluginMetadata()
		if specMeta["pricing_as_of"] != tc.wantAsOf {
			t.Errorf("%s spec metadata = %v, want pricing_as_of %s", tc.sku, specMeta, tc.wantAsOf)
		}
		if _, leaked := specMeta[metadataKeyLicenseOffer]; leaked {
			t.Errorf("%s spec metadata leaks %q: %v", tc.sku, metadataKeyLicenseOffer, specMeta)
		}
	}

	info := PricingInfoMetadata(mock, nil)
	if info["pricing_version.rdslicense"] != licenseMeta.Version {
		t.Errorf("plugin info metadata = %v, want pricing_version.rdslicense %s", info, licenseMeta.Version)
	}
}
