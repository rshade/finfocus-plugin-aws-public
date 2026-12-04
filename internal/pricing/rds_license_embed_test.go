//go:build region_use1

package pricing

import (
	"math"
	"testing"

	"github.com/rs/zerolog"
)

// TestEmbeddedData_RDSEditionRates verifies RDS instance rates by engine and
// edition against the us-east-1 Price List (publicationDate 2026-12-02).
//
// Before #511 the index kept one variant per class and engine, so Oracle
// Enterprise and SQL Server Web could not be priced as themselves. The rates
// are pinned because the plugin's estimates are only as right as this
// selection; refresh them when the embedded data moves.
func TestEmbeddedData_RDSEditionRates(t *testing.T) {
	c, err := NewClient(zerolog.Nop())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	cases := []struct {
		q    RDSInstanceQuery
		want float64
	}{
		{RDSInstanceQuery{InstanceType: "db.m5.large", Engine: "Oracle", Edition: "Enterprise"}, 0.171},
		{RDSInstanceQuery{InstanceType: "db.m5.large", Engine: "Oracle", Edition: "Standard Two"}, 0.438},
		{RDSInstanceQuery{
			InstanceType: "db.m5.large", Engine: "Oracle", Edition: "Standard Two", LicenseModel: RDSLicenseIncluded,
		}, 0.438},
		{RDSInstanceQuery{
			InstanceType: "db.m5.large", Engine: "Oracle", Edition: "Standard Two", LicenseModel: RDSLicenseBYOL,
		}, 0.171},
		{RDSInstanceQuery{InstanceType: "db.m6i.xlarge", Engine: "SQL Server", Edition: "Standard"}, 1.224},
		{RDSInstanceQuery{InstanceType: "db.m5.large", Engine: "SQL Server", Edition: "Web"}, 0.311},
		{RDSInstanceQuery{InstanceType: "db.t3.xlarge", Engine: "SQL Server", Edition: "Express"}, 0.35},
		{RDSInstanceQuery{InstanceType: "db.m5.large", Engine: "MySQL"}, 0.171},
	}
	for _, tc := range cases {
		got, found := c.RDSInstancePrice(tc.q)
		if !found || math.Abs(got.HourlyRate-tc.want) > 1e-9 {
			t.Errorf("RDSInstancePrice(%+v) = %v (found %v), want %v", tc.q, got.HourlyRate, found, tc.want)
		}
	}

	// The Oracle Standard Two license share comes from the BYOL twin, and
	// Oracle Enterprise is sold only as BYOL, so it is never "defaulted".
	se2, _ := c.RDSInstancePrice(
		RDSInstanceQuery{InstanceType: "db.m5.large", Engine: "Oracle", Edition: "Standard Two"},
	)
	if math.Abs(se2.BYOLHourly-0.171) > 1e-9 || se2.AlternativeModels != 2 {
		t.Errorf("Oracle Standard Two: BYOLHourly %v, AlternativeModels %d, want 0.171, 2",
			se2.BYOLHourly, se2.AlternativeModels)
	}
	ee, _ := c.RDSInstancePrice(RDSInstanceQuery{InstanceType: "db.m5.large", Engine: "Oracle", Edition: "Enterprise"})
	if ee.AlternativeModels != 1 {
		t.Errorf("Oracle Enterprise: AlternativeModels %d, want 1", ee.AlternativeModels)
	}
	if _, found := c.RDSInstancePrice(RDSInstanceQuery{
		InstanceType: "db.m5.large", Engine: "Oracle", Edition: "Enterprise", LicenseModel: RDSLicenseIncluded,
	}); found {
		t.Error("Oracle Enterprise License included found, want not sold")
	}
}

// TestEmbeddedData_UnbundledSQLServerLicense verifies the SQL Server license
// on unbundled classes against the us-east-1 RDS offer (2026-12-02) and the
// AmazonRDSOCPULicenseFees offer (2026-11-20): db.m7i.2xlarge Standard is
// 0.712/hr plus 4 vCPU x (0.12 + 0.046), and db.m7i.large has 2 vCPUs, so
// its license is billed for 2.
func TestEmbeddedData_UnbundledSQLServerLicense(t *testing.T) {
	c, err := NewClient(zerolog.Nop())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	cases := []struct {
		class        string
		wantInstance float64
		wantVCPU     int
	}{
		{"db.m7i.2xlarge", 0.712, 4},
		{"db.m7i.large", 0.178, 2},
	}
	for _, tc := range cases {
		got, found := c.RDSInstancePrice(RDSInstanceQuery{
			InstanceType: tc.class, Engine: "SQL Server", Edition: "Standard", LicenseModel: RDSLicenseIncluded,
		})
		wantLicense := float64(tc.wantVCPU) * (0.12 + 0.046)
		if !found || !got.Unbundled || got.VCPU != tc.wantVCPU || math.Abs(got.HourlyRate-tc.wantInstance) > 1e-9 ||
			math.Abs(got.LicenseHourly-wantLicense) > 1e-9 {
			t.Errorf("%s SQL Server Standard = %+v (found %v), want %v/hr + %v license, %d vCPU",
				tc.class, got, found, tc.wantInstance, wantLicense, tc.wantVCPU)
		}
	}
}
