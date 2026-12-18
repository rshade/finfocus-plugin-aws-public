package plugin

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-aws-public/internal/pluginsettings"
)

const modTypeVersionUpgrade = "version_upgrade"

// SupportUpgradeHorizonDays reads FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS, the
// lookahead shared by version upgrade recommendations and the extended-support
// policy rule. An empty value gives the default of 90 days. A negative or
// non-numeric value logs a warning on logger and gives the default.
func SupportUpgradeHorizonDays(logger zerolog.Logger) int {
	raw := os.Getenv(pluginsettings.SupportUpgradeHorizonEnv)
	if raw == "" {
		return pluginsettings.DefaultSupportUpgradeHorizonDays
	}
	days, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
	if err == nil && days >= 0 {
		return int(days)
	}
	logger.Warn().
		Str("variable", pluginsettings.SupportUpgradeHorizonEnv).
		Str("value", raw).
		Msg("invalid support upgrade horizon, using default")
	return pluginsettings.DefaultSupportUpgradeHorizonDays
}

func (p *AWSPublicPlugin) supportUpgradeRecommendation(
	traceID, service string, resource *pbc.ResourceDescriptor, region string, at time.Time,
) *pbc.Recommendation {
	if region != p.region {
		return nil
	}
	switch service {
	case serviceRDS, serviceElastiCache, serviceEKS:
	default:
		return nil
	}

	tags := pricingTags(resource)
	if strings.TrimSpace(tags[tagEngineVersion]) == "" || tags[aliasSupportType] == supportTypeStandard ||
		(service == serviceEKS && tags[tagEKSUpgradePolicy] == supportTypeStandard && tags[aliasSupportType] == "") {
		return nil
	}
	canon := canonicalizeResource(service, resource)
	canon.Region = region
	if canon.GetSku() == "" && service == serviceRDS {
		canon.Sku = extractAWSSKU(tags)
	}

	lifecycle := p.recommendationSupportLifecycle(traceID, service, canon, at)
	standard, extended := supportUpgradeWindows(lifecycle, at, p.supportUpgradeHorizonDays)
	if extended == nil {
		return nil
	}
	return buildModifyRecommendation(
		pbc.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MODIFY,
		&pbc.ResourceRecommendationInfo{
			Provider: providerAWS, ResourceType: service, Region: region, Sku: canon.GetSku(),
		},
		&pbc.ModifyAction{
			ModificationType: modTypeVersionUpgrade,
			CurrentConfig:    map[string]string{"version": lifecycle.GetVersion()},
			RecommendedConfig: map[string]string{
				"support_phase": supportTypeStandard,
			},
		},
		extended.GetMonthlyCost(), standard.GetMonthlyCost(),
		pbc.RecommendationPriority_RECOMMENDATION_PRIORITY_MEDIUM, confidenceHigh,
		fmt.Sprintf("Upgrade %s %s to a version in standard support to avoid extended-support fees",
			lifecycle.GetProduct(), lifecycle.GetVersion()),
		[]string{
			fmt.Sprintf("The standard support deadline is %s UTC (embedded AWS support calendar, checked %s).",
				standard.GetEnd().AsTime().Format(time.DateOnly), supportCalendarChecked),
			fmt.Sprintf("The monthly savings use the extended-support billing window from %s to %s UTC.",
				extended.GetStart().AsTime().Format(time.DateOnly), extended.GetEnd().AsTime().Format(time.DateOnly)),
		},
		nil,
	)
}

func (p *AWSPublicPlugin) recommendationSupportLifecycle(
	traceID, service string, resource *pbc.ResourceDescriptor, at time.Time,
) *pbc.SupportLifecycle {
	var response *pbc.GetProjectedCostResponse
	var err error
	switch service {
	case serviceRDS:
		response, err = p.estimateRDS(traceID, resource, at)
	case serviceElastiCache:
		response, err = p.estimateElastiCache(traceID, resource, at)
	case serviceEKS:
		response, err = p.estimateEKS(traceID, resource, at)
	}
	if err != nil {
		return nil
	}
	return response.GetSupportLifecycle()
}

// supportUpgradeWindows pairs the standard price with the current paid
// window or the first billed window following standard support or a grace period.
func supportUpgradeWindows(
	lifecycle *pbc.SupportLifecycle, at time.Time, horizonDays int,
) (*pbc.SupportPhaseWindow, *pbc.SupportPhaseWindow) {
	phase := lifecycle.GetCurrentPhase()
	if phase != supportStandard && phase != supportExtended {
		return nil, nil
	}
	windows := lifecycle.GetPhases()
	if len(windows) == 0 {
		return nil, nil
	}
	standard := windows[0]
	if standard.GetPhase() != supportStandard || standard.MonthlyCost == nil || standard.GetEnd() == nil {
		return nil, nil
	}
	if phase == supportStandard && !withinSupportHorizon(standard.GetEnd().AsTime(), at, horizonDays) {
		return nil, nil
	}
	for _, window := range windows[1:] {
		if window.GetPhase() != supportExtended || window.GetStart() == nil ||
			window.GetEnd() == nil || !at.Before(window.GetEnd().AsTime()) {
			continue
		}
		if window.MonthlyCost == nil {
			return nil, nil
		}
		if window.GetMonthlyCost() > standard.GetMonthlyCost() {
			return standard, window
		}
	}
	return nil, nil
}

// withinSupportHorizon reports whether a standard support deadline falls on or
// before at plus horizonDays. Recommendations and the policy rule share it, so
// a deadline exactly at the horizon counts for both.
func withinSupportHorizon(deadline, at time.Time, horizonDays int) bool {
	return !deadline.After(at.UTC().AddDate(0, 0, horizonDays))
}
