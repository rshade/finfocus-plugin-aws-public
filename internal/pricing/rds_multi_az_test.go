package pricing

import (
	"math"
	"testing"
)

// rdsMultiAZFixture holds the Multi-AZ rows next to their Single-AZ twins, at
// us-east-1 rates (2026-12-18). SQL Server names its Multi-AZ usage
// "MirrorUsage", and the readable-standby rows belong to DB clusters.
func rdsMultiAZFixture(t *testing.T) []byte {
	t.Helper()
	oracle := func(sku, deployment, usage, license, usd string) fixtureSKU {
		return dbInstance(sku, "Oracle", map[string]string{
			"databaseEdition": "Standard Two", "licenseModel": license,
			"deploymentOption": deployment, "usagetype": usage,
		}, usd)
	}
	sqlServer := func(sku, deployment, usage, multiplier, usd string) fixtureSKU {
		return dbInstance(sku, "SQL Server", map[string]string{
			"databaseEdition": "Standard", "licenseModel": RDSLicenseIncluded, "vcpu": "4",
			"deploymentOption": deployment, "usagetype": usage, "operation": "CreateDBInstance:0012",
			"unbundledLicensing": "TRUE", "windowslicensemultiplier": multiplier,
		}, usd)
	}
	return buildPriceList(t, "AmazonRDS", []fixtureSKU{
		dbInstance("PG-SAZ", "PostgreSQL", nil, "0.065"),
		dbInstance("PG-MAZ", "PostgreSQL", map[string]string{
			"deploymentOption": "Multi-AZ", "usagetype": "EU-Multi-AZUsage:db.m5.large",
		}, "0.129"),
		dbInstance("PG-CLUSTER", "PostgreSQL", map[string]string{
			"deploymentOption": "Multi-AZ (readable standbys)", "usagetype": "Multi-AZClusterUsage:db.m5.large",
		}, "0.100"),
		dbInstance("PG-MAZ-CUSTOM", "PostgreSQL", map[string]string{
			"deploymentOption": "Multi-AZ", "usagetype": "Multi-AZUsage:db.m5.large", "deploymentModel": "Custom",
		}, "0.050"),
		dbInstance("MARIADB-SAZ", "MariaDB", nil, "0.171"),
		oracle("ORA-LI-SAZ", "Single-AZ", "InstanceUsage:db.m5.large", RDSLicenseIncluded, "0.438"),
		oracle("ORA-BYOL-SAZ", "Single-AZ", "InstanceUsage:db.m5.large", RDSLicenseBYOL, "0.171"),
		oracle("ORA-LI-MAZ", "Multi-AZ", "Multi-AZUsage:db.m5.large", RDSLicenseIncluded, "0.876"),
		sqlServer("SQL-SAZ", "Single-AZ", "InstanceUsage:db.m5.large", "1", "0.356"),
		sqlServer("SQL-MAZ", "Multi-AZ", "MirrorUsage:db.m5.large", "2", "0.712"),
		dbStorage("GP3-SAZ", "General Purpose-GP3", "Single-AZ", "RDS:GP3-Storage", "0.115"),
		dbStorage("GP3-MAZ", "General Purpose-GP3", "Multi-AZ", "RDS:Multi-AZ-GP3-Storage", "0.230"),
		dbStorage("GP3-CLUSTER", "General Purpose-GP3", "Multi-AZ (readable standbys)",
			"RDS:Multi-AZCluster-GP3-Storage", "0.200"),
		dbStorage("GP2-SAZ", "General Purpose", "Single-AZ", "RDS:GP2-Storage", "0.115"),
	})
}

// newRDSMultiAZClient parses the fixture into a client ready for lookups.
func newRDSMultiAZClient(t *testing.T) *Client {
	t.Helper()
	c := newParserTestClient()
	c.once.Do(func() {})
	c.rdsLicenseFees["CreateDBInstance:0012"] = RDSLicenseFee{SQLServerPerVCPUHour: 0.12, WindowsPerVCPUHour: 0.046}
	assertParsedRegion(t, c.parseRDSPricing, rdsMultiAZFixture(t))
	return c
}

// TestRDSInstancePrice_MultiAZ verifies that a query returns the row of the
// requested deployment option, with license facts from that deployment only,
// and never falls back to the other one (issue #561).
//
// Readable-standby and RDS Custom rows are priced lower here on purpose: they
// would win the rate tie-break if they were indexed.
func TestRDSInstancePrice_MultiAZ(t *testing.T) {
	c := newRDSMultiAZClient(t)

	tests := []struct {
		name        string
		engine      string
		multiAZ     bool
		want        float64
		wantFound   bool
		wantBYOL    float64
		wantModels  int
		wantLicense float64
	}{
		{"postgres single", "PostgreSQL", false, 0.065, true, 0, 1, 0},
		{"postgres multi", "PostgreSQL", true, 0.129, true, 0, 1, 0},
		{"no multi row, no fallback", "MariaDB", true, 0, false, 0, 0, 0},
		{"oracle single has a BYOL twin", "Oracle", false, 0.438, true, 0.171, 2, 0},
		{"oracle multi ignores the single-AZ twin", "Oracle", true, 0.876, true, 0, 1, 0},
		{"unbundled single", "SQL Server", false, 0.356, true, 0, 1, 4 * (0.12 + 0.046)},
		{"unbundled multi pays Windows twice", "SQL Server", true, 0.712, true, 0, 1, 4 * (0.12 + 2*0.046)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found := c.RDSInstancePrice(RDSInstanceQuery{
				InstanceType: "db.m5.large", Engine: tt.engine, MultiAZ: tt.multiAZ,
			})
			if found != tt.wantFound || got.HourlyRate != tt.want {
				t.Fatalf("rate = %v (found %v), want %v (found %v)", got.HourlyRate, found, tt.want, tt.wantFound)
			}
			if got.BYOLHourly != tt.wantBYOL || got.AlternativeModels != tt.wantModels {
				t.Errorf("BYOLHourly %v, AlternativeModels %d, want %v, %d",
					got.BYOLHourly, got.AlternativeModels, tt.wantBYOL, tt.wantModels)
			}
			if math.Abs(got.LicenseHourly-tt.wantLicense) > 1e-9 {
				t.Errorf("LicenseHourly = %v, want %v", got.LicenseHourly, tt.wantLicense)
			}
		})
	}
}

// TestParseRDSPricing_MultiAZUsagePreferred verifies that Multi-AZ rows count
// as instance-hour usage, so an UnusedBox twin without the unbundled license
// flag cannot replace them.
func TestParseRDSPricing_MultiAZUsagePreferred(t *testing.T) {
	c := newRDSMultiAZClient(t)
	for _, key := range []string{"db.m5.large/PostgreSQL", "db.m5.large/SQL Server"} {
		for _, v := range c.rdsInstanceIndex[key] {
			if v.MultiAZ && !v.InstanceUsage {
				t.Errorf("%s: Multi-AZ row %s is not marked as instance usage", key, v.SKU)
			}
		}
	}
}

// TestRDSStoragePricePerGBMonth_MultiAZ verifies that storage is looked up by
// deployment option and that a missing Multi-AZ rate is not replaced by the
// Single-AZ one.
func TestRDSStoragePricePerGBMonth_MultiAZ(t *testing.T) {
	c := newRDSMultiAZClient(t)
	tests := []struct {
		volumeType string
		multiAZ    bool
		want       float64
		wantFound  bool
	}{
		{"gp3", false, 0.115, true},
		{"gp3", true, 0.230, true},
		{"gp2", false, 0.115, true},
		{"gp2", true, 0, false},
	}
	for _, tt := range tests {
		got, found := c.RDSStoragePricePerGBMonth(tt.volumeType, tt.multiAZ)
		if got != tt.want || found != tt.wantFound {
			t.Errorf("RDSStoragePricePerGBMonth(%q, %v) = %v, %v, want %v, %v",
				tt.volumeType, tt.multiAZ, got, found, tt.want, tt.wantFound)
		}
	}
}
