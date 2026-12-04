package plugin

import (
	"testing"

	"github.com/rs/zerolog"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

const rdsLicenseGoldenDir = "testdata/golden/rds_license"

// newRDSLicenseGoldenPlugin returns a plugin whose mock RDS rates are the
// us-east-1 Price List rates (2026-12-02) for the classes in the golden cases.
func newRDSLicenseGoldenPlugin() *AWSPublicPlugin {
	mock := newMockPricingClient("us-east-1", "USD")
	mock.rdsInstancePrices["db.m5.large/MySQL"] = 0.171
	mock.rdsInstancePrices["db.m5.large/PostgreSQL"] = 0.178
	mock.rdsInstancePrices["db.m5.large/Oracle"] = 0.438
	mock.rdsInstancePrices["db.m5.large/SQL Server"] = 0.977
	mock.rdsInstancePrices["db.m5.large/Db2"] = 0.178
	mock.rdsInstancePrices["db.m7i.xlarge/MySQL"] = 0.356
	mock.rdsInstancePrices["db.m7i.xlarge/SQL Server"] = 0.356
	mock.rdsStoragePrices["gp2"] = 0.115
	return NewAWSPublicPlugin("us-east-1", "test", mock, zerolog.Nop())
}

// TestGolden_RDSLicense pins GetProjectedCost responses for RDS engines that
// carry an edition or a license model (issue #511).
//
// The golden files were first written from the code before #511, when every
// edition-suffixed engine except oracle-se2 and sqlserver-ex was priced as
// MySQL. Each later change to these files is deliberate and named in the
// commit that makes it. The MySQL and PostgreSQL cases must never change.
func TestGolden_RDSLicense(t *testing.T) {
	plugin := newRDSLicenseGoldenPlugin()

	cases := []struct {
		name string
		sku  string
		tags map[string]string
	}{
		{"oracle_se2", "db.m5.large", map[string]string{"engine": "oracle-se2"}},
		{"oracle_ee", "db.m5.large", map[string]string{"engine": "oracle-ee"}},
		{"oracle_se2_byol", "db.m5.large", map[string]string{
			"engine": "oracle-se2", "licenseModel": "bring-your-own-license",
		}},
		{"sqlserver_se", "db.m5.large", map[string]string{"engine": "sqlserver-se"}},
		{"sqlserver_ex", "db.m5.large", map[string]string{"engine": "sqlserver-ex"}},
		{"sqlserver_se_m7i", "db.m7i.xlarge", map[string]string{"engine": "sqlserver-se"}},
		{"db2_se", "db.m5.large", map[string]string{"engine": "db2-se"}},
		{"mysql_gpl", "db.m5.large", map[string]string{
			"engine": "mysql", "licenseModel": "general-public-license",
		}},
		{"postgres_license", "db.m5.large", map[string]string{
			"engine": "postgres", "licenseModel": "postgresql-license",
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resource := goldenRDS(tc.tags, nil)
			resource.Sku = tc.sku
			resp, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: resource})
			if err != nil {
				t.Fatalf("GetProjectedCost: %v", err)
			}
			assertGoldenIn(t, rdsLicenseGoldenDir, tc.name, withoutCarbonValues(resp))
		})
	}
}
