package plugin

import (
	"fmt"
	"strings"

	"github.com/rshade/finfocus-plugin-aws-public/internal/carbon"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

const (
	supportTypeStandard = "standard"
	// supportTypeExtended is the support_type value that adds the fee.
	supportTypeExtended = "extended"
	// tagExtendedSupportYear selects the pricing year: "1-2" (default) or "3".
	tagExtendedSupportYear = "extended_support_year"
	// tagEngineVersion is the RDS engine version, matched to a major version.
	tagEngineVersion = "engine_version"

	breakdownCompute         = "compute"
	breakdownStorage         = "storage"
	breakdownExtendedSupport = "extended_support"
	breakdownLicense         = "license"
)

// extendedSupportRequest is the extended support input of one request.
type extendedSupportRequest struct {
	// requested is true when support_type is "extended" (any case).
	requested bool
	// year is the pricing year, ExtendedSupportYears1To2 when not given.
	year pricing.ExtendedSupportYear
	// yearDefaulted is true when extended_support_year was absent or empty.
	yearDefaulted bool
}

// parseExtendedSupportRequest reads support_type and extended_support_year
// from the pricing tag map. The year is read only when the fee is requested,
// so a stray year on a standard-support resource changes nothing. An
// unrecognized year on a requested fee is an error, never a guess.
func parseExtendedSupportRequest(tags map[string]string) (extendedSupportRequest, error) {
	var none extendedSupportRequest
	if !strings.EqualFold(strings.TrimSpace(tags[aliasSupportType]), supportTypeExtended) {
		return none, nil
	}
	raw := tags[tagExtendedSupportYear]
	switch strings.TrimSpace(raw) {
	case "":
		return extendedSupportRequest{requested: true, year: pricing.ExtendedSupportYears1To2, yearDefaulted: true}, nil
	case "1-2", "1", "2":
		return extendedSupportRequest{
			requested:     true,
			year:          pricing.ExtendedSupportYears1To2,
			yearDefaulted: false,
		}, nil
	case "3":
		return extendedSupportRequest{requested: true, year: pricing.ExtendedSupportYear3, yearDefaulted: false}, nil
	default:
		return none, fmt.Errorf("invalid %s %q: use %q or %q", tagExtendedSupportYear, raw,
			pricing.ExtendedSupportYears1To2, pricing.ExtendedSupportYear3)
	}
}

// extendedSupportFee is the outcome of pricing the fee for one resource.
// The zero value means the fee was not requested.
type extendedSupportFee struct {
	// monthly is the fee for carbon.HoursPerMonth hours.
	monthly float64
	// rate is the published hourly rate per unit (vCPU or node).
	rate float64
	// units is the vCPU count (RDS) or node count (ElastiCache).
	units int
	// year is the requested pricing year.
	year pricing.ExtendedSupportYear
	// detail is the billing detail fragment, set only when priced.
	detail string
	// skipReason explains why a requested fee was not priced.
	skipReason string
}

// priced reports whether the fee was found and added.
func (f extendedSupportFee) priced() bool {
	return f.detail != ""
}

// billingDetail appends the fee, or the reason it is missing, to base.
func (f extendedSupportFee) billingDetail(base string) string {
	switch {
	case f.priced():
		return base + " + " + f.detail
	case f.skipReason != "":
		return base + " (extended support not priced: " + f.skipReason + ")"
	default:
		return base
	}
}

// pricingSpecAssumption is the GetPricingSpec assumption line for the fee,
// or "" when the fee was not requested.
func (f extendedSupportFee) pricingSpecAssumption(unit string) string {
	switch {
	case f.priced():
		return fmt.Sprintf("Extended support year %s: $%.4f per %s-hour x %d %s, billed in addition",
			f.year, f.rate, unit, f.units, unit)
	case f.skipReason != "":
		return "Extended support not priced: " + f.skipReason
	default:
		return ""
	}
}

func skippedFee(year pricing.ExtendedSupportYear, reason string) extendedSupportFee {
	return extendedSupportFee{monthly: 0, rate: 0, units: 0, year: year, detail: "", skipReason: reason}
}

// rdsExtendedSupportFee prices the RDS extended support fee: the published
// rate per vCPU-hour for the engine major version and year, times the billed
// vCPUs (see rdsBilledVCPUs) of the instance row that supplies the instance
// rate, times 730 hours.
//
// The fee needs an engine version and an engine the plugin prices. An absent
// engine is priced as MySQL, like the instance rate; an engine that was sent
// but is not recognized (Aurora, for example) is not priced.
func (p *AWSPublicPlugin) rdsExtendedSupportFee(
	req extendedSupportRequest,
	engine rdsEngine,
	instanceType string,
	vcpu int,
	engineVersion string,
) extendedSupportFee {
	var none extendedSupportFee
	if !req.requested {
		return none
	}
	if engine.unsupported() {
		return skippedFee(req.year, fmt.Sprintf("engine %s is not supported", engine.input))
	}
	version := strings.TrimSpace(engineVersion)
	if version == "" {
		return skippedFee(req.year, tagEngineVersion+" is required")
	}
	rate, found := p.pricing.RDSExtendedSupportRate(engine.priceList, version, req.year)
	if !found {
		return skippedFee(req.year,
			fmt.Sprintf("no price published for %s %s in year %s", engine.priceList, version, req.year))
	}
	if vcpu <= 0 {
		return skippedFee(req.year, "vCPU count unknown for "+instanceType)
	}
	return extendedSupportFee{
		monthly: rate.PerVCPUHour * float64(vcpu) * carbon.HoursPerMonth,
		rate:    rate.PerVCPUHour,
		units:   vcpu,
		year:    req.year,
		detail: fmt.Sprintf("extended support year %s, %d vCPU x $%.4f/vCPU-hr",
			req.year, vcpu, rate.PerVCPUHour),
		skipReason: "",
	}
}

// rdsExtendedSupportAssumption is the GetPricingSpec assumption line for an
// RDS request, or "" when the fee was not requested. vcpu is the billed vCPU
// count (see rdsBilledVCPUs). GetPricingSpec returns no error for a bad input, so
// an unknown year is stated as not priced.
func (p *AWSPublicPlugin) rdsExtendedSupportAssumption(
	instanceType string,
	vcpu int,
	tags map[string]string,
) string {
	req, err := parseExtendedSupportRequest(tags)
	if err != nil {
		return "Extended support not priced: " + err.Error()
	}
	fee := p.rdsExtendedSupportFee(req, resolveRDSEngine(tags), instanceType, vcpu, tags[tagEngineVersion])
	return fee.pricingSpecAssumption("vCPU")
}

// elastiCacheExtendedSupportFee prices the ElastiCache extended support fee:
// the published rate per node-hour for the node type, engine, and year, times
// the node count, times 730 hours. AWS publishes it for Redis OSS only.
func (p *AWSPublicPlugin) elastiCacheExtendedSupportFee(
	req extendedSupportRequest,
	nodeType, engine string,
	numNodes int,
) extendedSupportFee {
	var none extendedSupportFee
	if !req.requested {
		return none
	}
	rate, found := p.pricing.ElastiCacheExtendedSupportPricePerHour(nodeType, engine, req.year)
	if !found {
		return skippedFee(req.year, fmt.Sprintf("no price published for %s %s in year %s",
			nodeType, displayCacheEngine(engine), req.year))
	}
	nodes := "1 node"
	if numNodes != 1 {
		nodes = fmt.Sprintf("%d nodes", numNodes)
	}
	return extendedSupportFee{
		monthly:    rate * float64(numNodes) * carbon.HoursPerMonth,
		rate:       rate,
		units:      numNodes,
		year:       req.year,
		detail:     fmt.Sprintf("extended support year %s, %s x $%.4f/node-hr", req.year, nodes, rate),
		skipReason: "",
	}
}

// displayCacheEngine returns the Price List spelling of an ElastiCache engine
// for messages, or the input when it is not a known engine.
func displayCacheEngine(engine string) string {
	switch strings.ToLower(engine) {
	case engineRedis:
		return "Redis"
	case "memcached":
		return "Memcached"
	case "valkey":
		return "Valkey"
	default:
		return engine
	}
}

// skippedFeeLog holds the inputs logged when a requested fee is not priced.
type skippedFeeLog struct {
	service string
	// engine is the engine input as sent (lowercased), empty when none was sent.
	engine string
	// pricedEngine is the engine the base estimate used, which is the MySQL
	// fallback for an absent or unrecognized RDS engine.
	pricedEngine string
	version      string
}

// logSkippedFee records why a requested extended support fee was not priced.
// Only the named inputs are logged, never the descriptor attributes.
func (p *AWSPublicPlugin) logSkippedFee(traceID string, in skippedFeeLog, fee extendedSupportFee) {
	if fee.skipReason == "" {
		return
	}
	p.traceLogger(traceID, "GetProjectedCost").Warn().
		Str("service", in.service).
		Str("engine", in.engine).
		Str("priced_engine", in.pricedEngine).
		Str("engine_version", in.version).
		Str("year", string(fee.year)).
		Str("reason", fee.skipReason).
		Msg("extended support requested but not priced")
}
