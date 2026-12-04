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
}
