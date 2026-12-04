//go:build region_use1 || region_usw1 || region_usw2 || region_govw1 || region_gove1 || region_euw1 || region_apse1 || region_apse2 || region_apne1 || region_aps1 || region_cac1 || region_sae1

package pricing

import (
	"testing"

	"github.com/rs/zerolog"
)

// TestEmbeddedData_UnbundledLicenseCoverage verifies that every License
// included SQL Server row that bills its license separately
// (unbundledLicensing TRUE) has both a SQL Server and a Windows license rate
// for its operation in the embedded AmazonRDSOCPULicenseFees offer (issue
// #511, FR-019).
//
// A gap would quote the instance-only rate with a "not included" note. That
// is honest but understates the bill, so a new operation in either offer
// should fail here before a release ships it. Bring-your-own-media rows are
// not checked: GovCloud publishes no Developer edition Windows rows, and
// those estimates carry the note.
func TestEmbeddedData_UnbundledLicenseCoverage(t *testing.T) {
	c, err := NewClient(zerolog.Nop())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	checked := 0
	for key, variants := range c.rdsInstanceIndex {
		for _, v := range variants {
			if !v.Unbundled || v.LicenseModel != RDSLicenseIncluded {
				continue
			}
			checked++
			if fee, ok := c.rdsLicenseFees[v.Operation]; !ok || fee.SQLServerPerVCPUHour <= 0 ||
				fee.WindowsPerVCPUHour <= 0 {
				t.Errorf("%s %s (%s): no SQL Server and Windows license rates for operation %q",
					key, v.Edition, v.SKU, v.Operation)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no unbundled License included SQL Server rows found; the RDS data or the parser changed")
	}
}
