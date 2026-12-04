//go:build !region_use1 && !region_usw1 && !region_usw2 && !region_govw1 && !region_gove1 && !region_euw1 && !region_apse1 && !region_apse2 && !region_apne1 && !region_aps1 && !region_cac1 && !region_sae1

package pricing

import (
	"testing"

	"github.com/rs/zerolog"
)

// TestFallbackEmbed_IndexesEBSStorage verifies that a build without a region
// tag still prices the EBS volume types its fallback data carries, which the
// region-tagged client tests do not cover. The io2 product uses the "GB-month"
// unit AWS publishes for io2, unlike the "GB-Mo" of gp2 and gp3.
func TestFallbackEmbed_IndexesEBSStorage(t *testing.T) {
	client, err := NewClient(zerolog.Nop())
	if err != nil {
		t.Fatalf("NewClient() failed: %v", err)
	}
	for volType, want := range map[string]float64{"gp2": 0.10, "gp3": 0.08, "io2": 0.125} {
		got, found := client.EBSPricePerGBMonth(volType)
		if !found {
			t.Fatalf("EBSPricePerGBMonth(%q) not found in fallback data", volType)
		}
		if got != want {
			t.Errorf("EBSPricePerGBMonth(%q) = %v, want %v", volType, got, want)
		}
	}
}
