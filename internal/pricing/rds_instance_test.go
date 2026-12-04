package pricing

import "testing"

// rdsVariantFixture is the AmazonRDS fixture shared by the variant tests. The
// rates are the us-east-1 db.m5.large rates (2026-12-02) where they exist.
func rdsVariantFixture(t *testing.T) []byte {
	t.Helper()
	li := "License included"
	byol := "Bring your own license"
	byom := "Bring your own media"
	return buildPriceList(t, "AmazonRDS", []fixtureSKU{
		dbInstance(
			"ORA-SE2-LI",
			"Oracle",
			map[string]string{"databaseEdition": "Standard Two", "licenseModel": li},
			"0.438",
		),
		dbInstance(
			"ORA-SE2-BYOL",
			"Oracle",
			map[string]string{"databaseEdition": "Standard Two", "licenseModel": byol},
			"0.171",
		),
		dbInstance(
			"ORA-EE-BYOL",
			"Oracle",
			map[string]string{"databaseEdition": "Enterprise", "licenseModel": byol},
			"0.171",
		),
		dbInstance("ORA-EE-CUSTOM", "Oracle", map[string]string{
			"databaseEdition": "Enterprise", "licenseModel": byol, "deploymentModel": "Custom",
		}, "0.150"),
		dbInstance("ORA-EE-BYOL-UNUSED", "Oracle", map[string]string{
			"databaseEdition": "Enterprise", "licenseModel": byol, "usagetype": "UnusedBox:db.m5.large",
		}, "0.171"),
		dbInstance(
			"SQL-SE-LI",
			"SQL Server",
			map[string]string{"databaseEdition": "Standard", "licenseModel": li},
			"0.977",
		),
		dbInstance(
			"SQL-WEB-LI",
			"SQL Server",
			map[string]string{"databaseEdition": "Web", "licenseModel": li},
			"0.311",
		),
		dbInstance(
			"SQL-EE-LI",
			"SQL Server",
			map[string]string{"databaseEdition": "Enterprise", "licenseModel": li},
			"1.875",
		),
		dbInstance("SQL-SE-BYOM", "SQL Server", map[string]string{
			"databaseEdition": "Standard", "licenseModel": byom, "unbundledLicensing": "TRUE",
		}, "0.178"),
		dbInstance(
			"DB2-SE-BYOL",
			"Db2",
			map[string]string{"databaseEdition": "Standard", "licenseModel": byol},
			"0.178",
		),
		dbInstance(
			"DB2-SE-MKT",
			"Db2",
			map[string]string{"databaseEdition": "Standard", "licenseModel": "Marketplace"},
			"0.178",
		),
		dbInstance("MYSQL", "MySQL", map[string]string{"licenseModel": "No license required"}, "0.171"),
	})
}

// TestRDSInstancePrice_Variants verifies that the RDS index keeps every
// eligible variant per class and engine, and that a query selects by edition
// and license model, falling back to the default preference when a filter is
// empty (issue #511).
//
// Before #511 the parser kept one variant per class and engine, so an Oracle
// Enterprise or a SQL Server Web instance could never be priced as itself.
func TestRDSInstancePrice_Variants(t *testing.T) {
	raw := rdsVariantFixture(t)

	cases := []struct {
		name        string
		q           RDSInstanceQuery
		wantRate    float64
		wantEdition string
		wantLicense string
		unbundled   bool
		found       bool
	}{
		{
			"oracle default is LI Standard Two",
			RDSInstanceQuery{Engine: "Oracle"},
			0.438,
			"Standard Two",
			"License included",
			false,
			true,
		},
		{
			"oracle enterprise has only BYOL",
			RDSInstanceQuery{Engine: "Oracle", Edition: "Enterprise"},
			0.171,
			"Enterprise",
			"Bring your own license",
			false,
			true,
		},
		{
			"oracle SE2 BYOL",
			RDSInstanceQuery{Engine: "Oracle", Edition: "Standard Two", LicenseModel: "Bring your own license"},
			0.171,
			"Standard Two",
			"Bring your own license",
			false,
			true,
		},
		{
			"oracle EE LI not sold",
			RDSInstanceQuery{Engine: "Oracle", Edition: "Enterprise", LicenseModel: "License included"},
			0,
			"",
			"",
			false,
			false,
		},
		{
			"sql server default is LI Standard",
			RDSInstanceQuery{Engine: "SQL Server"},
			0.977,
			"Standard",
			"License included",
			false,
			true,
		},
		{
			"sql server web",
			RDSInstanceQuery{Engine: "SQL Server", Edition: "Web"},
			0.311,
			"Web",
			"License included",
			false,
			true,
		},
		{
			"sql server enterprise",
			RDSInstanceQuery{Engine: "SQL Server", Edition: "Enterprise"},
			1.875,
			"Enterprise",
			"License included",
			false,
			true,
		},
		{
			"sql server BYOM is unbundled",
			RDSInstanceQuery{Engine: "SQL Server", Edition: "Standard", LicenseModel: "Bring your own media"},
			0.178,
			"Standard",
			"Bring your own media",
			true,
			true,
		},
		{"db2 default is marketplace", RDSInstanceQuery{Engine: "Db2"}, 0.178, "Standard", "Marketplace", false, true},
		{
			"db2 BYOL",
			RDSInstanceQuery{Engine: "Db2", LicenseModel: "Bring your own license"},
			0.178,
			"Standard",
			"Bring your own license",
			false,
			true,
		},
		{"mysql", RDSInstanceQuery{Engine: "MySQL"}, 0.171, "", "No license required", false, true},
		{"unknown engine", RDSInstanceQuery{Engine: "MariaDB"}, 0, "", "", false, false},
	}

	for i := range parseRepetitions {
		c := initializedParserClient()
		assertParsedRegion(t, c.parseRDSPricing, raw)
		for _, tc := range cases {
			tc.q.InstanceType = "db.m5.large"
			got, found := c.RDSInstancePrice(tc.q)
			if found != tc.found || got.HourlyRate != tc.wantRate || got.Edition != tc.wantEdition ||
				got.LicenseModel != tc.wantLicense || got.Unbundled != tc.unbundled {
				t.Fatalf("run %d, %s: got %+v (found %v), want rate %v edition %q license %q unbundled %v (found %v)",
					i, tc.name, got, found, tc.wantRate, tc.wantEdition, tc.wantLicense, tc.unbundled, tc.found)
			}
		}
	}
}

// TestRDSInstancePrice_ExcludesCustom verifies that RDS Custom rows are never
// indexed, even when they are the cheapest row for a key.
func TestRDSInstancePrice_ExcludesCustom(t *testing.T) {
	c := initializedParserClient()
	assertParsedRegion(t, c.parseRDSPricing, rdsVariantFixture(t))
	for _, v := range c.rdsInstanceIndex["db.m5.large/Oracle"] {
		if v.SKU == "ORA-EE-CUSTOM" {
			t.Fatalf("RDS Custom row was indexed: %+v", v)
		}
	}
}

// TestSelectRDSInstanceRate_TieBreak verifies that equal rank and rate are
// resolved by SKU, so selection never depends on the order of the variants.
func TestSelectRDSInstanceRate_TieBreak(t *testing.T) {
	a := RDSInstanceVariant{Edition: "Enterprise", Rank: 7, HourlyRate: 0.171, SKU: "A"}
	b := RDSInstanceVariant{Edition: "Standard Two", Rank: 7, HourlyRate: 0.171, SKU: "B"}
	for _, variants := range [][]RDSInstanceVariant{{a, b}, {b, a}} {
		got, found := SelectRDSInstanceRate(variants, RDSInstanceQuery{}, nil)
		if !found || got.Edition != "Enterprise" {
			t.Errorf("SelectRDSInstanceRate(%v) = %+v, want SKU A (Enterprise)", variants, got)
		}
	}
}

// TestRDSInstancePrice_LicenseAlternatives verifies BYOLHourly and
// AlternativeModels, which the plugin uses for the Oracle license share and
// for the "license model defaulted" note (issue #511, FR-008 and FR-014).
//
// Both are taken within the selected row's edition: other editions sell other
// models, and counting them would mark a single-model edition as defaulted.
func TestRDSInstancePrice_LicenseAlternatives(t *testing.T) {
	c := initializedParserClient()
	assertParsedRegion(t, c.parseRDSPricing, rdsVariantFixture(t))

	cases := []struct {
		name     string
		q        RDSInstanceQuery
		wantBYOL float64
		wantAlts int
	}{
		{"oracle SE2 LI has a BYOL twin", RDSInstanceQuery{Engine: "Oracle"}, 0.171, 2},
		{"oracle EE sells BYOL only", RDSInstanceQuery{Engine: "Oracle", Edition: "Enterprise"}, 0.171, 1},
		{"sql server standard LI and BYOM", RDSInstanceQuery{Engine: "SQL Server"}, 0, 2},
		{"sql server web LI only", RDSInstanceQuery{Engine: "SQL Server", Edition: "Web"}, 0, 1},
		{"db2 BYOL and marketplace", RDSInstanceQuery{Engine: "Db2"}, 0.178, 2},
		{"mysql", RDSInstanceQuery{Engine: "MySQL"}, 0, 1},
	}
	for _, tc := range cases {
		tc.q.InstanceType = "db.m5.large"
		got, found := c.RDSInstancePrice(tc.q)
		if !found || got.BYOLHourly != tc.wantBYOL || got.AlternativeModels != tc.wantAlts {
			t.Errorf("%s: got BYOLHourly %v, AlternativeModels %d (found %v), want %v, %d",
				tc.name, got.BYOLHourly, got.AlternativeModels, found, tc.wantBYOL, tc.wantAlts)
		}
	}
}

// TestSelectRDSInstanceRate_AlternativesWithinEdition verifies that a model
// sold only for another edition does not count: SQL Server Standard sells
// License included only, even though Enterprise Developer sells BYOM.
func TestSelectRDSInstanceRate_AlternativesWithinEdition(t *testing.T) {
	variants := []RDSInstanceVariant{
		{LicenseModel: "License included", Edition: "Standard", Rank: 0, HourlyRate: 1.224, SKU: "SE"},
		{LicenseModel: "License included", Edition: "Enterprise", Rank: 1, HourlyRate: 2.336, SKU: "EE"},
		{LicenseModel: "Bring your own media", Edition: "Enterprise Developer", Rank: 7, HourlyRate: 0.6, SKU: "DEV"},
	}
	got, found := SelectRDSInstanceRate(variants, RDSInstanceQuery{}, nil)
	if !found || got.Edition != "Standard" || got.AlternativeModels != 1 {
		t.Errorf("SelectRDSInstanceRate = %+v (found %v), want Standard with 1 model", got, found)
	}
}

// TestSelectRDSInstanceRate_PrefersInstanceUsage verifies that an
// InstanceUsage row beats its UnusedBox twin regardless of SKU or rate, with
// or without a region prefix on the usage type ("EU-InstanceUsage:").
func TestSelectRDSInstanceRate_PrefersInstanceUsage(t *testing.T) {
	unused := RDSInstanceVariant{Edition: "Standard", Rank: 0, HourlyRate: 0.1, SKU: "A", InstanceUsage: false}
	used := RDSInstanceVariant{
		Edition:       "Standard",
		Rank:          0,
		HourlyRate:    0.2,
		SKU:           "B",
		InstanceUsage: true,
		Unbundled:     true,
	}
	for _, variants := range [][]RDSInstanceVariant{{unused, used}, {used, unused}} {
		got, found := SelectRDSInstanceRate(variants, RDSInstanceQuery{}, nil)
		if !found || !got.Unbundled {
			t.Errorf("SelectRDSInstanceRate(%v) = %+v, want the InstanceUsage row", variants, got)
		}
	}

	for usage, want := range map[string]bool{
		"InstanceUsage:db.m5.large":      true,
		"EU-InstanceUsage:db.m5.large":   true,
		"UGW1-InstanceUsage:db.m5.large": true,
		"UnusedBox:db.m5.large":          false,
		"EU-UnusedBox:db.m5.large":       false,
	} {
		if got := isRDSInstanceUsage(usage); got != want {
			t.Errorf("isRDSInstanceUsage(%q) = %v, want %v", usage, got, want)
		}
	}
}
