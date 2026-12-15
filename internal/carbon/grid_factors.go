package carbon

// GridEmissionFactors maps AWS region codes to grid carbon intensity.
// Values are in metric tons CO2eq per kWh.
//
// Source: Cloud Carbon Footprint methodology
// Data vintage: 2026 (update annually using: go run ./tools/update-grid-factors)
// Reference: https://www.cloudcarbonfootprint.org/docs/methodology
// CCF Data: https://github.com/cloud-carbon-footprint/cloud-carbon-coefficients/tree/main/data
var GridEmissionFactors = map[string]float64{
	"af-south-1":     0.000928,    // Cape Town
	"ap-east-1":      0.00081,     // Hong Kong
	"ap-northeast-1": 0.000506,    // Tokyo
	"ap-northeast-2": 0.0005,      // Seoul
	"ap-northeast-3": 0.000506,    // Osaka
	"ap-south-1":     0.000708,    // Mumbai
	"ap-southeast-1": 0.0004085,   // Singapore
	"ap-southeast-2": 0.00079,     // Sydney
	"ca-central-1":   0.00013,     // Canada
	"eu-central-1":   0.000338,    // Frankfurt
	"eu-north-1":     0.000008,    // Sweden
	"eu-south-1":     0.000233,    // Milan
	"eu-west-1":      0.000316,    // Ireland
	"eu-west-2":      0.000228,    // London
	"eu-west-3":      0.000052,    // Paris
	"me-south-1":     0.000732,    // Bahrain
	"sa-east-1":      0.000074,    // São Paulo
	"us-east-1":      0.000415755, // Virginia (SERC)
	"us-east-2":      0.000440187, // Ohio (RFC)
	"us-gov-east-1":  0.000415755, // GovCloud (US-East) (SERC)
	"us-gov-west-1":  0.000350861, // GovCloud (US-West) (WECC)
	"us-west-1":      0.000350861, // N. California (WECC)
	"us-west-2":      0.000350861, // Oregon (WECC)
}

// DefaultGridFactor is used when a region doesn't have a specific factor.
// This is the global average from CCF.
const DefaultGridFactor = 0.00039278

// GetGridFactor returns the grid carbon emission factor for the given AWS region
// in metric tons CO2e per kWh. If the region is not listed in GridEmissionFactors,
// DefaultGridFactor (global average) is returned.
func GetGridFactor(region string) float64 {
	if factor, ok := GridEmissionFactors[region]; ok {
		return factor
	}
	return DefaultGridFactor
}
