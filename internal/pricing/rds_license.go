package pricing

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/goccy/go-json"
)

// AmazonRDSOCPULicenseFees usage types, after the region prefix is removed.
const (
	usageRDSSQLServerLicense = "SQLServerLicenseUsage"
	usageRDSWindowsLicense   = "WindowsOSLicenseUsage"
)

// parseRDSLicensePricing indexes the AmazonRDSOCPULicenseFees offer: the SQL
// Server and Windows license rates per vCPU-hour that RDS bills separately on
// unbundled SQL Server classes, keyed by the operation an RDS instance row
// shares with them.
//
// Usage types are matched after the region prefix ("EU-", "UGW1-") is
// removed. Rows without an operation, with another unit, or with a
// non-positive rate are skipped. When two rows give the same operation and
// usage type, the lower rate is kept, so the result never depends on map
// order. Returns the detected region and any parsing error.
func (c *Client) parseRDSLicensePricing(data []byte) (string, error) {
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse RDS license fee JSON: %w", err)
	}
	c.rememberPricing(ServiceRDSLicense, pricing)

	var region string
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes
		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}
		operation := attrs["operation"]
		usage := natGatewayUsage(attrs["usagetype"])
		if operation == "" || (usage != usageRDSSQLServerLicense && usage != usageRDSWindowsLicense) {
			continue
		}
		rate, unit, found := getOnDemandPrice(&pricing, sku)
		// The license offer spells the unit "vCPU-Hour"; extended support
		// rows in the AmazonRDS offer use "vCPU-hour".
		if !found || !strings.EqualFold(unit, unitVCPUHour) || rate <= 0 {
			continue
		}
		fee := c.rdsLicenseFees[operation]
		if usage == usageRDSSQLServerLicense {
			fee.SQLServerPerVCPUHour = lowerPositive(fee.SQLServerPerVCPUHour, rate)
		} else {
			fee.WindowsPerVCPUHour = lowerPositive(fee.WindowsPerVCPUHour, rate)
		}
		c.rdsLicenseFees[operation] = fee
	}
	return region, nil
}

// lowerPositive returns the lower of a rate already indexed and a new one,
// where 0 means "not indexed yet".
func lowerPositive(current, rate float64) float64 {
	if current <= 0 {
		return rate
	}
	return min(current, rate)
}

// windowsLicenseMultiplier parses an RDS row's windowslicensemultiplier. An
// absent, unparseable, or non-positive value counts as 1.
func windowsLicenseMultiplier(value string) float64 {
	multiplier, err := strconv.ParseFloat(value, 64)
	if err != nil || multiplier <= 0 {
		return 1
	}
	return multiplier
}
