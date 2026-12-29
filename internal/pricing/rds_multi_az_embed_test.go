//go:build region_use1

package pricing

import (
	"math"
	"testing"

	"github.com/rs/zerolog"
)

// TestEmbeddedData_RDSMultiAZRates verifies Multi-AZ RDS rates against the
// us-east-1 Price List (version 20261218175724), starting with the instance
// from issue #561. SQL Server Enterprise is pinned because its Multi-AZ rate is
// not twice the Single-AZ rate. Refresh the rates when the embedded data moves.
func TestEmbeddedData_RDSMultiAZRates(t *testing.T) {
	c, err := NewClient(zerolog.Nop())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	cases := []struct {
		q         RDSInstanceQuery
		want      float64
		wantFound bool
	}{
		{RDSInstanceQuery{InstanceType: "db.t4g.medium", Engine: "PostgreSQL"}, 0.065, true},
		{RDSInstanceQuery{InstanceType: "db.t4g.medium", Engine: "PostgreSQL", MultiAZ: true}, 0.129, true},
		{RDSInstanceQuery{
			InstanceType: "db.m6i.xlarge", Engine: "SQL Server", Edition: "Enterprise", MultiAZ: true,
		}, 3.328, true},
		{RDSInstanceQuery{
			InstanceType: "db.t3.small", Engine: "SQL Server", Edition: "Express", MultiAZ: true,
		}, 0, false},
	}
	for _, tc := range cases {
		got, found := c.RDSInstancePrice(tc.q)
		if found != tc.wantFound || math.Abs(got.HourlyRate-tc.want) > 1e-9 {
			t.Errorf("RDSInstancePrice(%+v) = %v (found %v), want %v (found %v)",
				tc.q, got.HourlyRate, found, tc.want, tc.wantFound)
		}
	}

	for volumeType, want := range map[string]float64{
		"gp2": 0.23, "gp3": 0.23, "io1": 0.25, "io2": 0.25, "standard": 0.2,
	} {
		got, found := c.RDSStoragePricePerGBMonth(volumeType, true)
		if !found || math.Abs(got-want) > 1e-9 {
			t.Errorf("Multi-AZ %s storage = %v (found %v), want %v", volumeType, got, found, want)
		}
	}
}
