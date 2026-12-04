package pricing

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// unitVCPUHour is the Price List unit of RDS extended support on provisioned
// instances. Aurora Serverless v2 rows use ACU-hour units and are not indexed.
const unitVCPUHour = "vCPU-hour"

// slowLookupThreshold matches the warning threshold of the other lookups.
const slowLookupThreshold = 50 * time.Millisecond

// rdsExtendedSupportYear maps the RDS extendedSupportPricingYear attribute.
func rdsExtendedSupportYear(attr string) (ExtendedSupportYear, bool) {
	switch attr {
	case "Year 1, Year 2":
		return ExtendedSupportYears1To2, true
	case "Year 3":
		return ExtendedSupportYear3, true
	default:
		return "", false
	}
}

// elastiCacheExtendedSupportYear maps the ElastiCache year_number attribute.
func elastiCacheExtendedSupportYear(attr string) (ExtendedSupportYear, bool) {
	switch attr {
	case "Yr1_Yr2":
		return ExtendedSupportYears1To2, true
	case "Yr3":
		return ExtendedSupportYear3, true
	default:
		return "", false
	}
}

// isExtendedSupportCacheNodeUsage reports whether an ElastiCache usagetype is
// an extended support node fee, such as
// "USE1-ExtendedSupportYr1_Yr2-NodeUsage:cache.r6g.large". The region prefix
// differs by region, so only the part after it is matched.
func isExtendedSupportCacheNodeUsage(usageType string) bool {
	prefix, _, found := strings.Cut(usageType, ":")
	if !found {
		return false
	}
	return strings.HasSuffix(prefix, "ExtendedSupportYr1_Yr2-NodeUsage") ||
		strings.HasSuffix(prefix, "ExtendedSupportYr3-NodeUsage")
}

// positiveInt parses a Price List integer attribute such as vcpu. It returns 0
// for an empty, non-numeric, or non-positive value.
func positiveInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func rdsExtendedSupportKey(engine, majorVersion string, year ExtendedSupportYear) string {
	return engine + "/" + majorVersion + "/" + string(year)
}

func elastiCacheExtendedSupportKey(nodeType, engine string, year ExtendedSupportYear) string {
	return nodeType + ":" + engine + ":" + string(year)
}

// putLowerRate stores rate under key unless a lower rate is already stored,
// so colliding rows resolve the same way whatever the map iteration order.
func putLowerRate(index map[string]float64, key string, rate float64) {
	if prev, ok := index[key]; !ok || rate < prev {
		index[key] = rate
	}
}

// indexRDSExtendedSupport adds one RDS extended support row to the index.
//
// The rows carry no productFamily. They are recognized by attributes, not by
// usage type, because the usage type has a region prefix outside us-east-1
// ("SAE1-ExtendedSupport:Yr3:PostgreSQL11"). Only per-vCPU-hour rows are kept:
// the Aurora Serverless v2 rows (ACU-hour) can share a key with a provisioned
// Aurora row and are not priced by this plugin.
func (c *Client) indexRDSExtendedSupport(pricing *awsPricing, sku string, attrs map[string]string) {
	year, ok := rdsExtendedSupportYear(attrs["extendedSupportPricingYear"])
	if !ok {
		return
	}
	engine, major := attrs["databaseEngine"], attrs["engineMajorVersion"]
	if engine == "" || major == "" {
		return
	}
	rate, unit, found := getOnDemandPrice(pricing, sku)
	if !found || unit != unitVCPUHour || rate <= 0 {
		return
	}
	putLowerRate(c.rdsExtendedSupportIndex, rdsExtendedSupportKey(engine, major, year), rate)
}

// indexElastiCacheExtendedSupport adds one ElastiCache extended support node
// row to the index. The caller has checked the product family and location.
func (c *Client) indexElastiCacheExtendedSupport(pricing *awsPricing, sku string, attrs map[string]string) {
	year, ok := elastiCacheExtendedSupportYear(attrs["year_number"])
	if !ok {
		return
	}
	nodeType, engine := attrs["instanceType"], attrs["cacheEngine"]
	if nodeType == "" || engine == "" {
		return
	}
	rate, unit, found := getOnDemandPrice(pricing, sku)
	if !found || !isHourlyUnit(unit) || rate <= 0 {
		return
	}
	putLowerRate(c.elasticacheExtendedSupportIndex, elastiCacheExtendedSupportKey(nodeType, engine, year), rate)
}

// warnSlowLookup logs a lookup that took longer than slowLookupThreshold.
func (c *Client) warnSlowLookup(resourceType, key string, start time.Time) {
	if elapsed := time.Since(start); elapsed > slowLookupThreshold {
		c.logger.Warn().
			Str("resource_type", resourceType).
			Str("key", key).
			Dur("elapsed", elapsed).
			Msg("pricing lookup took too long")
	}
}

// RDSInstanceVCPU returns the vCPU count of the Price List row that supplies
// the indexed hourly rate for instanceType and engine.
// engine is the Price List name, for example "PostgreSQL".
// Returns (0, false) when the instance is not indexed or its row has no vCPU.
func (c *Client) RDSInstanceVCPU(instanceType, engine string) (int, bool) {
	if err := c.init(); err != nil {
		return 0, false
	}
	price, found := c.rdsInstanceIndex[fmt.Sprintf("%s/%s", instanceType, engine)]
	if !found || price.VCPU <= 0 {
		return 0, false
	}
	return price.VCPU, true
}

// RDSExtendedSupportRate returns the RDS extended support fee per vCPU-hour
// for engine, engineVersion, and year. engine is the Price List name, for
// example "MySQL".
//
// The version is matched against the published major versions by its dotted
// prefixes, longest first: "8.0.35" tries "8.0.35", "8.0", then "8". A prefix
// never crosses a dot, so "8.4" does not match "8.0" and "1" does not match
// "11". Returns false when no prefix has a published rate.
func (c *Client) RDSExtendedSupportRate(
	engine, engineVersion string,
	year ExtendedSupportYear,
) (RDSExtendedSupportRate, bool) {
	start := time.Now()
	defer c.warnSlowLookup("RDS_ExtendedSupport", engine+" "+engineVersion, start)

	if err := c.init(); err != nil {
		return RDSExtendedSupportRate{}, false
	}
	parts := strings.Split(strings.TrimSpace(engineVersion), ".")
	for n := len(parts); n > 0; n-- {
		major := strings.Join(parts[:n], ".")
		if major == "" {
			continue
		}
		if rate, ok := c.rdsExtendedSupportIndex[rdsExtendedSupportKey(engine, major, year)]; ok {
			return RDSExtendedSupportRate{MajorVersion: major, PerVCPUHour: rate}, true
		}
	}
	return RDSExtendedSupportRate{}, false
}

// ElastiCacheExtendedSupportPricePerHour returns the extended support fee per
// node hour for nodeType, engine, and year. engine is case-insensitive and
// normalized like ElastiCacheOnDemandPricePerHour. AWS publishes the fee for
// Redis OSS only, so other engines return false.
func (c *Client) ElastiCacheExtendedSupportPricePerHour(
	nodeType, engine string,
	year ExtendedSupportYear,
) (float64, bool) {
	start := time.Now()
	defer c.warnSlowLookup("ElastiCache_ExtendedSupport", nodeType+" "+engine, start)

	if err := c.init(); err != nil {
		return 0, false
	}
	normalized, ok := elasticacheEngineNormalization[strings.ToLower(engine)]
	if !ok {
		return 0, false
	}
	rate, found := c.elasticacheExtendedSupportIndex[elastiCacheExtendedSupportKey(nodeType, normalized, year)]
	return rate, found
}
