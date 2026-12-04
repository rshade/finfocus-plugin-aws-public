package pricing

import (
	"maps"
	"testing"
)

// rdsExtendedSupportRow builds an RDS extended support row. Like the real
// Price List rows it has no productFamily.
func rdsExtendedSupportRow(sku, usageType, engine, major, year, unit, usd string) fixtureSKU {
	return fixtureSKU{
		sku: sku,
		attrs: map[string]string{
			"databaseEngine":             engine,
			"engineMajorVersion":         major,
			"extendedSupportPricingYear": year,
			"usagetype":                  usageType,
			"locationType":               "AWS Region",
			"regionCode":                 "us-east-1",
		},
		dims: []fixtureDim{{begin: "0", end: "Inf", unit: unit, usd: usd}},
	}
}

// cacheExtendedSupportRow builds an ElastiCache extended support node row.
func cacheExtendedSupportRow(sku, usageType, year, usd string) fixtureSKU {
	row := cacheNode(sku, "AWS Region", usageType, usd)
	row.attrs["year_number"] = year
	return row
}

// initializedParserClient returns a parser test client whose sync.Once has
// already run, so the lookup methods read the fixture indexes instead of
// parsing the embedded data.
func initializedParserClient() *Client {
	c := newParserTestClient()
	c.once.Do(func() {})
	return c
}

// TestParseRDSPricing_IndexesExtendedSupport verifies that RDS extended
// support rows are indexed by engine, major version, and pricing year.
//
// The rows carry no productFamily, and outside us-east-1 their usage type has
// a region prefix, so they are matched by attributes. Aurora Serverless v2
// rows (ACU-hour) share the "Aurora PostgreSQL / 13 / Year 1, Year 2" key with
// the provisioned row in the real data and must not replace it. An unknown
// pricing year is skipped, and colliding rows keep the lower rate whatever
// the map order.
func TestParseRDSPricing_IndexesExtendedSupport(t *testing.T) {
	raw := buildPriceList(t, "AmazonRDS", []fixtureSKU{
		rdsExtendedSupportRow("MY80Y3", "ExtendedSupport:Yr3:MySQL8.0", "MySQL", "8.0", "Year 3", "vCPU-hour", "0.20"),
		rdsExtendedSupportRow("PG11Y12", "SAE1-ExtendedSupport:Yr1-Yr2:PostgreSQL11",
			"PostgreSQL", "11", "Year 1, Year 2", "vCPU-hour", "0.21"),
		rdsExtendedSupportRow("APG13", "ExtendedSupport:Yr1-Yr2:AuroraPostgreSQL13",
			"Aurora PostgreSQL", "13", "Year 1, Year 2", "vCPU-hour", "0.10"),
		rdsExtendedSupportRow("APG13ASV2", "ASv2-ExtendedSupport:Yr1-Yr2:AuroraPostgreSQL13",
			"Aurora PostgreSQL", "13", "Year 1, Year 2", "ACU-Hr", "0.085"),
		rdsExtendedSupportRow("PG12Y4", "ExtendedSupport:Yr4:PostgreSQL12",
			"PostgreSQL", "12", "Year 4", "vCPU-hour", "0.40"),
		rdsExtendedSupportRow(
			"PG13A",
			"ExtendedSupport:Yr3:PostgreSQL13",
			"PostgreSQL",
			"13",
			"Year 3",
			"vCPU-hour",
			"0.25",
		),
		rdsExtendedSupportRow(
			"PG13B",
			"ExtendedSupport:Yr3:PostgreSQL13",
			"PostgreSQL",
			"13",
			"Year 3",
			"vCPU-hour",
			"0.20",
		),
	})

	want := map[string]float64{
		"MySQL/8.0/3":              0.20,
		"PostgreSQL/11/1-2":        0.21,
		"Aurora PostgreSQL/13/1-2": 0.10,
		"PostgreSQL/13/3":          0.20,
	}
	for i := range parseRepetitions {
		c := newParserTestClient()
		assertParsedRegion(t, c.parseRDSPricing, raw)
		if !maps.Equal(c.rdsExtendedSupportIndex, want) {
			t.Fatalf("run %d: rdsExtendedSupportIndex = %v, want %v", i, c.rdsExtendedSupportIndex, want)
		}
		if len(c.rdsInstanceIndex) != 0 {
			t.Fatalf("run %d: extended support rows leaked into the instance index: %v", i, c.rdsInstanceIndex)
		}
	}
}

// TestParseRDSPricing_KeepsVCPUOfChosenRow verifies the instance index keeps
// the vcpu of the row that supplies the rate.
//
// vCPU is not a property of the class alone: in the real us-east-1 data
// db.m7i.2xlarge reports 8 vCPU for MySQL and 4 for SQL Server.
func TestParseRDSPricing_KeepsVCPUOfChosenRow(t *testing.T) {
	raw := buildPriceList(t, "AmazonRDS", []fixtureSKU{
		dbInstance("MYSQL", "MySQL", map[string]string{"vcpu": "8"}, "0.30"),
		dbInstance("SQLSRV", "SQL Server", map[string]string{"vcpu": "4", "licenseModel": "License included"}, "0.90"),
		dbInstance("NOVCPU", "PostgreSQL", nil, "0.31"),
	})

	c := initializedParserClient()
	assertParsedRegion(t, c.parseRDSPricing, raw)

	for _, tc := range []struct {
		engine  string
		want    int
		indexed bool
	}{
		{"MySQL", 8, true},
		{"SQL Server", 4, true},
		{"PostgreSQL", 0, true},
		{"MariaDB", 0, false},
	} {
		rate, found := c.RDSInstancePrice(RDSInstanceQuery{InstanceType: "db.m5.large", Engine: tc.engine})
		if found != tc.indexed || rate.VCPU != tc.want {
			t.Errorf("RDSInstancePrice(db.m5.large, %s).VCPU = %d (found %v), want %d",
				tc.engine, rate.VCPU, found, tc.want)
		}
	}
}

// TestRDSExtendedSupportRate_MatchesMajorVersion verifies the engine version
// is matched to a published major version by its longest dotted prefix.
func TestRDSExtendedSupportRate_MatchesMajorVersion(t *testing.T) {
	c := initializedParserClient()
	c.rdsExtendedSupportIndex["MySQL/8.0/1-2"] = 0.10
	c.rdsExtendedSupportIndex["MySQL/5.7/3"] = 0.20
	c.rdsExtendedSupportIndex["PostgreSQL/13/1-2"] = 0.10
	c.rdsExtendedSupportIndex["PostgreSQL/11/1-2"] = 0.10

	tests := []struct {
		engine, version string
		year            ExtendedSupportYear
		wantMajor       string
		found           bool
	}{
		{"MySQL", "8.0.35", ExtendedSupportYears1To2, "8.0", true},
		{"MySQL", "8.0", ExtendedSupportYears1To2, "8.0", true},
		{"MySQL", "5.7.44", ExtendedSupportYear3, "5.7", true},
		{"PostgreSQL", "13.7", ExtendedSupportYears1To2, "13", true},
		{"PostgreSQL", " 11 ", ExtendedSupportYears1To2, "11", true},
		{"MySQL", "8.4.3", ExtendedSupportYears1To2, "", false},
		{"MySQL", "8", ExtendedSupportYears1To2, "", false},
		{"PostgreSQL", "9.6.24", ExtendedSupportYears1To2, "", false},
		{"PostgreSQL", "1", ExtendedSupportYears1To2, "", false},
		{"PostgreSQL", "", ExtendedSupportYears1To2, "", false},
		{"MySQL", "8.0.35", ExtendedSupportYear3, "", false},
		{"MariaDB", "10.6", ExtendedSupportYears1To2, "", false},
	}
	for _, tc := range tests {
		got, found := c.RDSExtendedSupportRate(tc.engine, tc.version, tc.year)
		if found != tc.found || got.MajorVersion != tc.wantMajor {
			t.Errorf("RDSExtendedSupportRate(%s, %q, %s) = (%+v, %v), want major %q found %v",
				tc.engine, tc.version, tc.year, got, found, tc.wantMajor, tc.found)
		}
		if found && got.PerVCPUHour <= 0 {
			t.Errorf("RDSExtendedSupportRate(%s, %q) rate = %v, want positive", tc.engine, tc.version, got.PerVCPUHour)
		}
	}
}

// TestParseElastiCachePricing_IndexesExtendedSupport verifies ElastiCache
// extended support node rows are indexed by node type, engine, and year,
// apart from the standard node index.
//
// The usage type carries a region prefix in every region, us-east-1
// included ("USE1-", "UGW1-"). Outposts rows and rows with an unknown
// year_number are skipped. The Outposts row is priced below the in-region row
// so that, because colliding rows keep the lower rate, dropping the location
// check makes this test fail.
func TestParseElastiCachePricing_IndexesExtendedSupport(t *testing.T) {
	outpost := cacheExtendedSupportRow("OUT", "USE1-ExtendedSupportYr3-NodeUsage:cache.m6g.large", "Yr3", "0.10")
	outpost.attrs["locationType"] = "AWS Outposts"
	raw := buildPriceList(t, "AmazonElastiCache", []fixtureSKU{
		cacheNode("STD", "AWS Region", "NodeUsage:cache.m6g.large", "0.149"),
		cacheExtendedSupportRow("E12", "USE1-ExtendedSupportYr1_Yr2-NodeUsage:cache.m6g.large", "Yr1_Yr2", "0.119"),
		cacheExtendedSupportRow("E3", "UGW1-ExtendedSupportYr3-NodeUsage:cache.m6g.large", "Yr3", "0.238"),
		cacheExtendedSupportRow("E4", "USE1-ExtendedSupportYr4-NodeUsage:cache.m6g.large", "Yr4", "0.476"),
		outpost,
	})

	want := map[string]float64{
		"cache.m6g.large:Redis:1-2": 0.119,
		"cache.m6g.large:Redis:3":   0.238,
	}
	for i := range parseRepetitions {
		c := initializedParserClient()
		assertParsedRegion(t, c.parseElastiCachePricing, raw)
		if !maps.Equal(c.elasticacheExtendedSupportIndex, want) {
			t.Fatalf(
				"run %d: elasticacheExtendedSupportIndex = %v, want %v",
				i,
				c.elasticacheExtendedSupportIndex,
				want,
			)
		}
		if got := c.elasticacheIndex["cache.m6g.large:Redis"].HourlyRate; got != 0.149 {
			t.Fatalf("run %d: standard node rate = %v, want 0.149", i, got)
		}
		if got, ok := c.ElastiCacheExtendedSupportPricePerHour("cache.m6g.large", "redis", ExtendedSupportYear3); !ok ||
			got != 0.238 {
			t.Fatalf("run %d: Year 3 fee = (%v, %v), want 0.238", i, got, ok)
		}
		if _, ok := c.ElastiCacheExtendedSupportPricePerHour(
			"cache.m6g.large",
			"valkey",
			ExtendedSupportYears1To2,
		); ok {
			t.Fatalf("run %d: Valkey has no extended support rows but a fee was found", i)
		}
	}
}

// TestIsExtendedSupportCacheNodeUsage verifies the usage-type match ignores
// the region prefix and rejects other node variants.
func TestIsExtendedSupportCacheNodeUsage(t *testing.T) {
	tests := map[string]bool{
		"USE1-ExtendedSupportYr1_Yr2-NodeUsage:cache.r6g.large": true,
		"SAE1-ExtendedSupportYr3-NodeUsage:cache.t3.micro":      true,
		"ExtendedSupportYr3-NodeUsage:cache.t3.micro":           true,
		"NodeUsage:cache.r6g.large":                             false,
		"USE1-SyncDurability-NodeUsage:cache.r6g.large":         false,
		"USE1-ExtendedSupportYr3-NodeUsage":                     false,
	}
	for usage, want := range tests {
		if got := isExtendedSupportCacheNodeUsage(usage); got != want {
			t.Errorf("isExtendedSupportCacheNodeUsage(%q) = %v, want %v", usage, got, want)
		}
	}
}
