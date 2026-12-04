package pricing

import (
	"maps"
	"math"
	"testing"
)

// licenseFee builds one AmazonRDSOCPULicenseFees product.
func licenseFee(sku, usageType, operation, unit, usd string) fixtureSKU {
	attrs := map[string]string{
		"usagetype":    usageType,
		"locationType": "AWS Region",
		"regionCode":   "us-east-1",
	}
	if operation != "" {
		attrs["operation"] = operation
	}
	return fixtureSKU{
		sku:    sku,
		family: "Optimized License",
		attrs:  attrs,
		dims:   []fixtureDim{{begin: "0", end: "Inf", unit: unit, usd: usd}},
	}
}

// rdsLicenseFixture is the us-east-1 license offer (2026-11-20) for the
// operations the tests use: SQL Server Enterprise (:0015), Standard (:0012),
// and Web (:0011) license and Windows rows, and the Windows-only rows for
// bring-your-own-media Standard (:0052) and Enterprise Developer (:0051).
func rdsLicenseFixture(t *testing.T) []byte {
	t.Helper()
	const vcpuHour = "vCPU-Hour"
	return buildPriceList(t, "AmazonRDSOCPULicenseFees", []fixtureSKU{
		licenseFee("SQL-EE", "SQLServerLicenseUsage", "CreateDBInstance:0015", vcpuHour, "0.375"),
		licenseFee("SQL-SE", "SQLServerLicenseUsage", "CreateDBInstance:0012", vcpuHour, "0.12"),
		licenseFee("SQL-WEB", "SQLServerLicenseUsage", "CreateDBInstance:0011", vcpuHour, "0.017"),
		licenseFee("WIN-EE", "WindowsOSLicenseUsage", "CreateDBInstance:0015", vcpuHour, "0.046"),
		licenseFee("WIN-SE", "WindowsOSLicenseUsage", "CreateDBInstance:0012", vcpuHour, "0.046"),
		licenseFee("WIN-WEB", "WindowsOSLicenseUsage", "CreateDBInstance:0011", vcpuHour, "0.046"),
		licenseFee("WIN-SE-BYOM", "WindowsOSLicenseUsage", "CreateDBInstance:0052", vcpuHour, "0.046"),
		licenseFee("WIN-EE-DEV", "WindowsOSLicenseUsage", "CreateDBInstance:0051", vcpuHour, "0.046"),
		// An operation with a SQL Server rate but no Windows rate.
		licenseFee("SQL-NO-WIN", "SQLServerLicenseUsage", "CreateDBInstance:0013", vcpuHour, "0.12"),
	})
}

// TestParseRDSLicensePricing verifies the license fee index: SQL Server and
// Windows per-vCPU-hour rates keyed by operation, with the region prefix
// removed from the usage type (eu-west-1 "EU-", GovCloud "UGW1-").
//
// Rows with another unit, a zero rate, or no operation are skipped. Two rows
// for the same operation and usage keep the lower rate (data model), so the
// result never depends on map order.
func TestParseRDSLicensePricing(t *testing.T) {
	const vcpuHour = "vCPU-Hour"
	raw := buildPriceList(t, "AmazonRDSOCPULicenseFees", []fixtureSKU{
		licenseFee("SQL-SE", "SQLServerLicenseUsage", "CreateDBInstance:0012", vcpuHour, "0.12"),
		licenseFee("WIN-SE-EU", "EU-WindowsOSLicenseUsage", "CreateDBInstance:0012", vcpuHour, "0.046"),
		licenseFee("SQL-EE-GOV", "UGW1-SQLServerLicenseUsage", "CreateDBInstance:0015", vcpuHour, "0.375"),
		licenseFee("SQL-EE-LOW", "SQLServerLicenseUsage", "CreateDBInstance:0015", vcpuHour, "0.3"),
		licenseFee("WIN-DEV", "WindowsOSLicenseUsage", "CreateDBInstance:0050", vcpuHour, "0.046"),
		licenseFee("WIN-BYOM-LOW", "WindowsOSLicenseUsage", "CreateDBInstance:0052", vcpuHour, "0.046"),
		licenseFee("WIN-BYOM-HIGH", "WindowsOSLicenseUsage", "CreateDBInstance:0052", vcpuHour, "0.05"),
		licenseFee("SQL-WEB-HRS", "SQLServerLicenseUsage", "CreateDBInstance:0011", "Hrs", "0.017"),
		licenseFee("WIN-WEB-ZERO", "WindowsOSLicenseUsage", "CreateDBInstance:0011", vcpuHour, "0"),
		licenseFee("SQL-NO-OP", "SQLServerLicenseUsage", "", vcpuHour, "0.2"),
		licenseFee("OTHER", "SomethingElse", "CreateDBInstance:0099", vcpuHour, "0.3"),
	})
	want := map[string]RDSLicenseFee{
		"CreateDBInstance:0012": {SQLServerPerVCPUHour: 0.12, WindowsPerVCPUHour: 0.046},
		"CreateDBInstance:0015": {SQLServerPerVCPUHour: 0.3},
		"CreateDBInstance:0050": {WindowsPerVCPUHour: 0.046},
		"CreateDBInstance:0052": {WindowsPerVCPUHour: 0.046},
	}

	for i := range parseRepetitions {
		c := initializedParserClient()
		assertParsedRegion(t, c.parseRDSLicensePricing, raw)
		if !maps.Equal(c.rdsLicenseFees, want) {
			t.Fatalf("run %d: rdsLicenseFees = %v, want %v", i, c.rdsLicenseFees, want)
		}
	}
}

// TestRDSInstancePrice_UnbundledLicense verifies that an unbundled SQL Server
// row resolves its license from the row's own operation and vCPU count:
// LicenseHourly = vCPU x (SQL Server + Windows x windowslicensemultiplier).
//
// AWS repeats each row with usage type UnusedBox at the same rate but without
// the unbundledLicensing flag; selection must prefer the InstanceUsage row,
// or a third of the unbundled classes in us-east-1 would lose their license.
//
// Rates are the us-east-1 db.m7i.2xlarge rows (4 vCPU, 0.712/hr). A bundled
// row gets no fee. An operation the offer does not list, a fee with no
// Windows rate, or a row with no vCPU count sets LicenseMissing instead of
// pricing the instance as license included.
func TestRDSInstancePrice_UnbundledLicense(t *testing.T) {
	li, byom := RDSLicenseIncluded, RDSLicenseBYOM
	unbundled := func(sku, edition, license, operation, multiplier string) fixtureSKU {
		return dbInstance(sku, "SQL Server", map[string]string{
			"instanceType": "db.m7i.2xlarge", "usagetype": "InstanceUsage:db.m7i.2xlarge", "vcpu": "4",
			"databaseEdition": edition, "licenseModel": license, "operation": operation,
			"unbundledLicensing": "TRUE", "windowslicensemultiplier": multiplier,
		}, "0.712")
	}
	rds := buildPriceList(t, "AmazonRDS", []fixtureSKU{
		// The UnusedBox twin has the same rate and sorts first by SKU, but it
		// carries no unbundledLicensing flag. The InstanceUsage row must win.
		dbInstance("0-SE-UNUSED", "SQL Server", map[string]string{
			"instanceType": "db.m7i.2xlarge", "usagetype": "UnusedBox:db.m7i.2xlarge", "vcpu": "4",
			"databaseEdition": "Standard", "licenseModel": li, "operation": "CreateDBInstance:0012",
		}, "0.712"),
		unbundled("SE", "Standard", li, "CreateDBInstance:0012", "1"),
		unbundled("EE", "Enterprise", li, "CreateDBInstance:0015", "1"),
		unbundled("WEB", "Web", li, "CreateDBInstance:0011", "2"),
		unbundled("SE-BYOM", "Standard", byom, "CreateDBInstance:0052", "1"),
		unbundled("EE-DEV", "Enterprise Developer", byom, "CreateDBInstance:0051", ""),
		unbundled("EX", "Express", li, "CreateDBInstance:0099", "1"),
		// The license is reported missing, never silently zero, for an
		// unbundled row with no vCPU count and for an operation whose fee has
		// no Windows rate.
		dbInstance("NO-WIN", "SQL Server", map[string]string{
			"instanceType": "db.m7i.8xlarge", "usagetype": "InstanceUsage:db.m7i.8xlarge", "vcpu": "16",
			"databaseEdition": "Standard", "licenseModel": li, "operation": "CreateDBInstance:0013",
			"unbundledLicensing": "TRUE",
		}, "2.848"),
		dbInstance("NO-VCPU", "SQL Server", map[string]string{
			"instanceType": "db.m7i.4xlarge", "usagetype": "InstanceUsage:db.m7i.4xlarge",
			"databaseEdition": "Standard", "licenseModel": li, "operation": "CreateDBInstance:0012",
			"unbundledLicensing": "TRUE",
		}, "1.424"),
		dbInstance("M6I-SE", "SQL Server", map[string]string{
			"instanceType": "db.m6i.xlarge", "usagetype": "InstanceUsage:db.m6i.xlarge", "vcpu": "4",
			"databaseEdition": "Standard", "licenseModel": li, "operation": "CreateDBInstance:0012",
		}, "1.224"),
	})

	c := initializedParserClient()
	assertParsedRegion(t, c.parseRDSPricing, rds)
	assertParsedRegion(t, c.parseRDSLicensePricing, rdsLicenseFixture(t))

	cases := []struct {
		name          string
		q             RDSInstanceQuery
		wantLicense   float64
		wantSQLServer bool
		wantMissing   bool
	}{
		{"standard", RDSInstanceQuery{Edition: "Standard"}, 4 * (0.12 + 0.046), true, false},
		{"enterprise", RDSInstanceQuery{Edition: "Enterprise"}, 4 * (0.375 + 0.046), true, false},
		{"web, Windows multiplier 2", RDSInstanceQuery{Edition: "Web"}, 4 * (0.017 + 2*0.046), true, false},
		{"BYOM pays Windows only", RDSInstanceQuery{Edition: "Standard", LicenseModel: byom}, 4 * 0.046, false, false},
		{"developer, multiplier absent counts as 1", RDSInstanceQuery{Edition: "Enterprise Developer"},
			4 * 0.046, false, false},
		{"operation not in the offer", RDSInstanceQuery{Edition: "Express"}, 0, false, true},
	}
	for _, tc := range cases {
		tc.q.InstanceType, tc.q.Engine = "db.m7i.2xlarge", "SQL Server"
		got, found := c.RDSInstancePrice(tc.q)
		if !found || got.HourlyRate != 0.712 || math.Abs(got.LicenseHourly-tc.wantLicense) > 1e-9 ||
			(got.LicenseFee.SQLServerPerVCPUHour > 0) != tc.wantSQLServer || got.LicenseMissing != tc.wantMissing {
			t.Errorf("%s: got %+v (found %v), want LicenseHourly %v, SQL Server fee %v, missing %v",
				tc.name, got, found, tc.wantLicense, tc.wantSQLServer, tc.wantMissing)
		}
	}

	for class, why := range map[string]string{"db.m7i.4xlarge": "no vCPU", "db.m7i.8xlarge": "no Windows rate"} {
		got, found := c.RDSInstancePrice(RDSInstanceQuery{InstanceType: class, Engine: "SQL Server"})
		if !found || got.LicenseHourly != 0 || !got.LicenseMissing {
			t.Errorf("unbundled row with %s: got %+v (found %v), want LicenseMissing", why, got, found)
		}
	}

	bundled, _ := c.RDSInstancePrice(RDSInstanceQuery{InstanceType: "db.m6i.xlarge", Engine: "SQL Server"})
	if bundled.LicenseHourly != 0 || bundled.LicenseMissing {
		t.Errorf("bundled row: got %+v, want no license fee and not missing", bundled)
	}
}
