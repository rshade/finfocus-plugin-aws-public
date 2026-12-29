package plugin

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/rshade/finfocus-plugin-aws-public/internal/carbon"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

const (
	supportStandard = pbc.SupportPhase_SUPPORT_PHASE_STANDARD
	supportExtended = pbc.SupportPhase_SUPPORT_PHASE_EXTENDED
	supportEnd      = pbc.SupportPhase_SUPPORT_PHASE_END_OF_LIFE

	supportProductEKS   = "eks"
	supportProductRedis = "elasticache-redis"
	supportProductMySQL = "rds-mysql"
	supportProductPG    = "rds-postgresql"

	supportCalendarChecked = "2026-12-06"
	maxSupportVersionBytes = 128
)

//go:embed data/support-calendar.csv
var supportCalendarCSV string

var supportCalendar = sync.OnceValue(loadSupportCalendar)

type supportSchedule struct {
	standardEnd  time.Time
	billingStart time.Time
	year3Start   time.Time
	endOfLife    time.Time
}

func loadSupportCalendar() map[string]supportSchedule {
	reader := csv.NewReader(strings.NewReader(supportCalendarCSV))
	rows, err := reader.ReadAll()
	if err != nil {
		panic(fmt.Errorf("parse embedded AWS support calendar: %w", err))
	}
	calendar := make(map[string]supportSchedule, len(rows)-1)
	for _, row := range rows[1:] {
		id := row[0] + "/" + row[1]
		calendar[id] = supportSchedule{
			standardEnd:  calendarDate(row[2]),
			billingStart: calendarDate(row[3]),
			year3Start:   calendarDate(row[4]),
			endOfLife:    calendarDate(row[5]),
		}
	}
	return calendar
}

func calendarDate(date string) time.Time {
	if date == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.DateOnly, date)
	if err != nil {
		panic(fmt.Errorf("parse embedded AWS support date %q: %w", date, err))
	}
	return parsed
}

type supportQuote struct {
	schedule  supportSchedule
	lifecycle *pbc.SupportLifecycle
}

func newSupportQuote(product, version string, at time.Time) supportQuote {
	var unavailable supportQuote
	if at.IsZero() || product == "" || version == "" || len(version) > maxSupportVersionBytes {
		return unavailable
	}
	for major := supportVersion(product, version); major != ""; {
		if schedule, found := supportCalendar()[product+"/"+major]; found {
			lifecycle := &pbc.SupportLifecycle{
				Product: product,
				Version: version,
				Phases:  schedule.windows(),
				AsOf:    timestamppb.New(calendarDate(supportCalendarChecked)),
			}
			lifecycle.CurrentPhase, _ = pluginsdk.SupportPhaseAt(lifecycle, at)
			return supportQuote{schedule: schedule, lifecycle: lifecycle}
		}
		dot := strings.LastIndexByte(major, '.')
		if dot == -1 {
			break
		}
		major = major[:dot]
	}
	return unavailable
}

func supportVersion(product, version string) string {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	version, _, _ = strings.Cut(version, "-")
	if product == supportProductRedis && version == "6.x" {
		// Terraform and Pulumi document "6.x" for Redis 6: the latest 6 minor.
		version = "6"
	}
	if product == rdsEngineAuroraMySQL {
		var aurora string
		var found bool
		version, aurora, found = strings.Cut(version, ".mysql_aurora.")
		if found && !numericVersion(aurora) {
			return ""
		}
	}
	if !numericVersion(version) {
		return ""
	}
	if product == rdsEngineAuroraMySQL {
		// A legacy Aurora MySQL version names the Aurora major, not MySQL's.
		switch major, _, _ := strings.Cut(version, "."); major {
		case "1":
			return "5.6"
		case "2":
			return "5.7"
		case "3":
			return "8.0"
		}
	}
	return version
}

// numericVersion reports whether every dot-separated component of version is
// a whole number.
func numericVersion(version string) bool {
	for part := range strings.SplitSeq(version, ".") {
		if _, err := strconv.ParseUint(part, 10, 32); err != nil {
			return false
		}
	}
	return true
}

func (s supportSchedule) windows() []*pbc.SupportPhaseWindow {
	windows := []*pbc.SupportPhaseWindow{supportWindow(supportStandard, time.Time{}, s.standardEnd)}
	if s.billingStart.After(s.standardEnd) {
		windows = append(windows, supportWindow(supportExtended, s.standardEnd, s.billingStart))
	}
	if !s.billingStart.IsZero() {
		firstBandEnd := s.endOfLife
		if !s.year3Start.IsZero() {
			firstBandEnd = s.year3Start
		}
		windows = append(windows, supportWindow(supportExtended, s.billingStart, firstBandEnd))
	}
	if !s.year3Start.IsZero() {
		windows = append(windows, supportWindow(supportExtended, s.year3Start, s.endOfLife))
	}
	return append(windows, supportWindow(supportEnd, s.endOfLife, time.Time{}))
}

func supportWindow(phase pbc.SupportPhase, start, end time.Time) *pbc.SupportPhaseWindow {
	window := &pbc.SupportPhaseWindow{Phase: phase}
	if !start.IsZero() {
		window.Start = timestamppb.New(start)
	}
	if !end.IsZero() {
		window.End = timestamppb.New(end)
	}
	return window
}

func (s supportSchedule) billingYear(at time.Time) pricing.ExtendedSupportYear {
	if s.billingStart.IsZero() || at.Before(s.billingStart) || !at.Before(s.endOfLife) {
		return ""
	}
	if !s.year3Start.IsZero() && !at.Before(s.year3Start) {
		return pricing.ExtendedSupportYear3
	}
	return pricing.ExtendedSupportYears1To2
}

// selectFee keeps explicit support scenarios and applies calendar billing to
// requests that leave the support type implicit.
func (q supportQuote) selectFee(
	request extendedSupportRequest, explicit string, at time.Time,
) extendedSupportRequest {
	if strings.TrimSpace(explicit) != "" {
		return request
	}
	year := q.schedule.billingYear(at)
	return extendedSupportRequest{requested: year != "", year: year, yearDefaulted: false}
}

func (q supportQuote) priceWindows(base *float64, extended func(pricing.ExtendedSupportYear) *float64) {
	for _, window := range q.lifecycle.GetPhases() {
		switch window.GetPhase() {
		case supportStandard:
			window.MonthlyCost = base
		case supportExtended:
			year := q.schedule.billingYear(window.GetStart().AsTime())
			if year == "" {
				window.MonthlyCost = base
			} else {
				window.MonthlyCost = extended(year)
			}
		case supportEnd, pbc.SupportPhase_SUPPORT_PHASE_UNSPECIFIED:
			// No published cost.
		}
	}
}

func (q supportQuote) priceFeeWindows(
	base float64, lookup func(extendedSupportRequest) extendedSupportFee,
) {
	q.priceWindows(&base, func(year pricing.ExtendedSupportYear) *float64 {
		fee := lookup(extendedSupportRequest{requested: true, year: year, yearDefaulted: false})
		if !fee.priced() {
			return nil
		}
		total := base + fee.monthly
		return &total
	})
}

func rdsSupportProduct(engine rdsEngine) string {
	switch engine.family {
	case rdsEngineMySQL:
		return supportProductMySQL
	case rdsEnginePostgreSQL:
		return supportProductPG
	case rdsEngineAuroraMySQL, rdsEngineAuroraPostgreSQL:
		return engine.family
	default:
		return ""
	}
}

func auroraSupportProduct(product string) bool {
	return product == rdsEngineAuroraMySQL || product == rdsEngineAuroraPostgreSQL
}

func auroraResourceType(resourceType string) bool {
	resourceType = strings.ToLower(classicAWSType(resourceType))
	return containsTypeToken(resourceType, "rds/cluster") || containsTypeToken(resourceType, "rds/clusterinstance")
}

func rdsSupportQuote(resourceType string, engine rdsEngine, version string, at time.Time) (supportQuote, bool) {
	product := rdsSupportProduct(engine)
	aurora := auroraSupportProduct(product)
	if aurora && (at.IsZero() || strings.TrimSpace(version) == "" || !auroraResourceType(resourceType)) {
		var unavailable supportQuote
		return unavailable, false
	}
	return newSupportQuote(product, version, at), aurora
}

func auroraPricingEngine(engine rdsEngine) rdsEngine {
	engine.defaulted = false
	if engine.family == rdsEngineAuroraPostgreSQL {
		engine.priceList = "Aurora PostgreSQL"
	} else {
		engine.priceList = "Aurora MySQL"
	}
	return engine
}

func lifecycleSKUOptional(service string, resource *pbc.ResourceDescriptor) bool {
	if resource.GetSku() != "" {
		return false
	}
	switch service {
	case serviceEKS:
		// Missing and unknown versions use standard pricing. Explicit blanks still require a SKU.
		in := newResourceInputs(resource)
		keys := aliasLookupKeys(service)[tagEngineVersion]
		if version, ok := knownString(in, keys); ok {
			return strings.TrimSpace(version) != ""
		}
		// knownString skips empty attributes so a tag can supply the version.
		for _, key := range keys {
			if attr := in.attrs.GetFields()[key]; attr != nil && attr.GetStringValue() == "" {
				return false
			}
		}
		return true
	case serviceRDS:
		if !auroraResourceType(resource.GetResourceType()) {
			return false
		}
		tags := pricingTags(resource)
		product := rdsSupportProduct(resolveRDSEngine(tags))
		return strings.TrimSpace(tags[tagEngineVersion]) != "" &&
			auroraSupportProduct(product)
	default:
		return false
	}
}

// unpriced is the result for a resource with no rate: a $0 response that keeps
// the support dates when the version is in the calendar, or the error itself.
func (q supportQuote) unpriced(unavailable *PricingUnavailableError) (*pbc.GetProjectedCostResponse, error) {
	if q.lifecycle != nil {
		return unpricedSupportLifecycle(q.lifecycle, unavailable), nil
	}
	return nil, unavailable
}

func unpricedSupportLifecycle(
	lifecycle *pbc.SupportLifecycle, unavailable *PricingUnavailableError,
) *pbc.GetProjectedCostResponse {
	return &pbc.GetProjectedCostResponse{
		Currency:         currencyUSD,
		BillingDetail:    unavailable.BillingDetail,
		SupportLifecycle: lifecycle,
	}
}

func (p *AWSPublicPlugin) priceEKSSupportWindows(lifecycle supportQuote) {
	var standard, extended *float64
	if rate, ok := p.pricing.EKSClusterPricePerHour(false); ok {
		monthly := rate * carbon.HoursPerMonth
		standard = &monthly
	}
	if rate, ok := p.pricing.EKSClusterPricePerHour(true); ok {
		monthly := rate * carbon.HoursPerMonth
		extended = &monthly
	}
	lifecycle.priceWindows(standard, func(pricing.ExtendedSupportYear) *float64 { return extended })
}
