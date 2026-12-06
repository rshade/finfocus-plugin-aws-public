package pricing

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEKSClusterPriceIncludesExtendedSupportPremium(t *testing.T) {
	standard := fixtureSKU{
		sku: "STANDARD",
		attrs: map[string]string{
			"servicecode": "AmazonEKS", "regionCode": "us-east-1",
			"operation": "CreateOperation", "usagetype": "USE1-AmazonEKS-Hours:perCluster",
		},
		dims: []fixtureDim{{begin: "0", end: "Inf", unit: "Hours", usd: "0.10"}},
	}
	premium := fixtureSKU{
		sku: "PREMIUM",
		attrs: map[string]string{
			"servicecode": "AmazonEKS", "regionCode": "us-east-1",
			"operation": "ExtendedSupport", "usagetype": "USE1-AmazonEKS-Hours:extendedSupport",
		},
		dims: []fixtureDim{{begin: "0", end: "Inf", unit: "Hours", usd: "0.50"}},
	}
	for _, tc := range []struct {
		name string
		rows []fixtureSKU
		want float64
		ok   bool
	}{
		{"standard and premium", []fixtureSKU{standard, premium}, 0.60, true},
		{"premium only", []fixtureSKU{premium}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := initializedParserClient()
			region, err := c.parseEKSPricing(buildPriceList(t, "AmazonEKS", tc.rows))
			require.NoError(t, err)
			assert.Equal(t, "us-east-1", region)
			got, ok := c.EKSClusterPricePerHour(true)
			assert.Equal(t, tc.ok, ok)
			assert.InDelta(t, tc.want, got, 1e-12)
		})
	}
}
