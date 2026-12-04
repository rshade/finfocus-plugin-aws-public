//go:build region_use1 || region_usw1 || region_usw2 || region_govw1 || region_gove1 || region_euw1 || region_apse1 || region_apse2 || region_apne1 || region_aps1 || region_cac1 || region_sae1

package pricing

import (
	"testing"

	"github.com/rs/zerolog"
)

// TestEmbeddedData_IO2StorageRate verifies that the region binary prices io2
// storage, and in the checked regions io2a too, at the Single-AZ, first-tier
// list rate.
//
// AWS lists io2 and io2a storage in "GB-month" while every other EBS volume
// type uses "GB-Mo", so a parser that accepted only "GB-Mo" left io2
// unpriced. The same volumeApiName also carries a Multi-AZ io2 SKU (2x the
// rate) and an io2a ".tier2" SKU (consumed storage over 500 GB, a lower rate),
// neither of which may be indexed.
//
// Rates are pinned for the regions checked against the Price List
// (publicationDate 2026-12-01). Other regions only require a positive io2
// rate, because io2a is not confirmed to exist there.
//
// Run with: go test -tags=region_use1 -run TestEmbeddedData_IO2StorageRate ./internal/pricing/
func TestEmbeddedData_IO2StorageRate(t *testing.T) {
	c, err := NewClient(zerolog.Nop())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	region := c.Region()

	io2, ok := c.EBSPricePerGBMonth("io2")
	if !ok || io2 <= 0 {
		t.Fatalf("%s: EBSPricePerGBMonth(io2) = %v, found=%v; want a positive rate", region, io2, ok)
	}
	t.Logf("%s: io2 = %.4f per GB-month", region, io2)

	want, pinned := map[string]float64{
		"us-east-1": 0.125,
		"us-west-2": 0.125,
		"eu-west-1": 0.138,
	}[region]
	if !pinned {
		return
	}
	if io2 != want {
		t.Errorf("%s: io2 = %v, want Single-AZ list rate %v", region, io2, want)
	}
	io2a, ok := c.EBSPricePerGBMonth("io2a")
	t.Logf("%s: io2a = %.4f per GB-month, found=%v", region, io2a, ok)
	if !ok || io2a != want {
		t.Errorf("%s: io2a = %v, found=%v; want first-tier rate %v", region, io2a, ok, want)
	}
}
