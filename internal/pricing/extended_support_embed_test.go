//go:build region_use1 || region_usw1 || region_usw2 || region_govw1 || region_gove1 || region_euw1 || region_apse1 || region_apse2 || region_apne1 || region_aps1 || region_cac1 || region_sae1

package pricing

import (
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

// TestEmbeddedData_ExtendedSupportRates verifies the region binary indexes
// RDS and ElastiCache extended support fees for both pricing years.
//
// Both parsers dropped these rows before #510 (RDS rows have no
// productFamily; ElastiCache rows failed the standard node usage check). The
// test checks for at least one MySQL and one PostgreSQL RDS rate and one
// Redis ElastiCache rate per year. It does not pin prices or counts, because
// regions publish different node types.
func TestEmbeddedData_ExtendedSupportRates(t *testing.T) {
	c, err := NewClient(zerolog.Nop())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	for _, year := range []ExtendedSupportYear{ExtendedSupportYears1To2, ExtendedSupportYear3} {
		for _, engine := range []string{"MySQL", "PostgreSQL"} {
			if !hasKey(c.rdsExtendedSupportIndex, engine+"/", "/"+string(year)) {
				t.Errorf("no RDS %s extended support rate for year %s", engine, year)
			}
		}
		if !hasKey(c.elasticacheExtendedSupportIndex, "", ":Redis:"+string(year)) {
			t.Errorf("no ElastiCache Redis extended support rate for year %s", year)
		}
	}
}

// hasKey reports whether index has a positive rate under a key with the given
// prefix and suffix.
func hasKey(index map[string]float64, prefix, suffix string) bool {
	for key, rate := range index {
		if strings.HasPrefix(key, prefix) && strings.HasSuffix(key, suffix) && rate > 0 {
			return true
		}
	}
	return false
}
