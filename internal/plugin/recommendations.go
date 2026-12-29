package plugin

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	"github.com/rshade/finfocus-plugin-aws-public/internal/carbon"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pluginid"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

const (
	// confidenceHigh is used for generation upgrades and EBS changes (FR-006).
	confidenceHigh = 0.9
	// confidenceMedium is used for Graviton migrations (FR-007).
	confidenceMedium = 0.7
	// sourceAWSPublic identifies recommendations from this plugin.
	sourceAWSPublic = pluginid.Name
	// modTypeGenUpgrade is the modification type for generation upgrades.
	modTypeGenUpgrade = "generation_upgrade"
	// modTypeGraviton is the modification type for Graviton migrations.
	modTypeGraviton = "graviton_migration"
	// modTypeVolumeUpgrade is the modification type for EBS volume upgrades.
	modTypeVolumeUpgrade = "volume_type_upgrade"
	// projectionPeriodMonthly is the projection period for all savings estimates.
	projectionPeriodMonthly = "monthly"
	// recFieldInstanceType, recFieldEngine, and recFieldArchitecture are keys used in
	// recommendation config and metadata maps.
	recFieldInstanceType = "instance_type"
	recFieldEngine       = "engine"
	recFieldArchitecture = "architecture"
	recFieldVolumeType   = "volume_type"
	// defaultEBSVolumeGB is the default volume size when not specified in tags.
	defaultEBSVolumeGB = 100
	// defaultMaxBatchSize is the default maximum number of resources to process in GetRecommendations.
	defaultMaxBatchSize = 100
	// maxMaxBatchSize is the protocol hard cap for TargetResources in one request.
	maxMaxBatchSize = 100
	// EnvMaxBatchSize is the environment variable to override defaultMaxBatchSize.
	EnvMaxBatchSize = "FINFOCUS_MAX_BATCH_SIZE"
	// EnvStrictValidation is the environment variable to enable fail-fast validation.
	EnvStrictValidation = "FINFOCUS_STRICT_VALIDATION"
)

// Ensure AWSPublicPlugin implements RecommendationsProvider.
var _ pluginsdk.RecommendationsProvider = (*AWSPublicPlugin)(nil)

// ProcessingContext holds state during batch request processing.
type ProcessingContext struct {
	Scope      []*pbc.ResourceDescriptor
	Filter     *pbc.RecommendationFilter
	BatchStats BatchStats
}

// BatchStats tracks aggregation metrics for logging.
type BatchStats struct {
	TotalResources   int
	MatchedResources int
	TotalSavings     float64
}

// GetRecommendations generates cost optimization recommendations for the requested resources.
// It supports batch processing of resources provided in the target_resources field.
// For each matching resource, it populates correlation info (Id and Name) in the recommendation
// object by extracting the "resource_id" and "name" tags from the input ResourceDescriptor.
// This allows the caller to correlate recommendations back to their infrastructure definitions.
func (p *AWSPublicPlugin) GetRecommendations(
	ctx context.Context,
	req *pbc.GetRecommendationsRequest,
) (*pbc.GetRecommendationsResponse, error) {
	return p.getRecommendationsAt(ctx, req, time.Now())
}

func (p *AWSPublicPlugin) getRecommendationsAt( //nolint:gocognit,funlen
	ctx context.Context,
	req *pbc.GetRecommendationsRequest,
	start time.Time,
) (*pbc.GetRecommendationsResponse, error) {
	traceID := p.getTraceID(ctx)

	// FR-009: Return ERROR_CODE_INVALID_RESOURCE when request is nil
	if req == nil {
		err := p.newErrorWithID(traceID, codes.InvalidArgument,
			"missing request", pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
		p.logErrorWithID(traceID, "GetRecommendations", err, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
		return nil, err
	}

	// Validate batch size (max 100 resources per request)
	if len(req.GetTargetResources()) > p.maxBatchSize {
		err := p.newErrorWithID(traceID, codes.InvalidArgument,
			fmt.Sprintf("batch size %d exceeds maximum of %d", len(req.GetTargetResources()), p.maxBatchSize),
			pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
		p.logErrorWithID(traceID, "GetRecommendations", err, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
		return nil, err
	}

	// Normalize input into ProcessingContext (T006)
	pctx := p.normalizeInput(req)

	// Generate recommendations by iterating over scope (T007)
	var recommendations []*pbc.Recommendation
	var skippedCount int
	for _, resource := range pctx.Scope {
		// Provider check: only process AWS resources (T011)
		if resource.GetProvider() != "" && resource.GetProvider() != providerAWS {
			skippedCount++
			p.logger.Debug().
				Str("trace_id", traceID).
				Str("provider", resource.GetProvider()).
				Str("resource_type", resource.GetResourceType()).
				Str("reason", "non-AWS provider").
				Msg("skipping resource in recommendations batch")
			if p.strictValidation {
				err := p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("strict validation: unsupported provider %q (only %q supported)",
						resource.GetProvider(), providerAWS),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
				return nil, err
			}
			continue
		}

		// Apply filter criteria using AND logic (T010)
		if !p.matchesFilter(resource, pctx.Filter) {
			skippedCount++
			p.logger.Debug().
				Str("trace_id", traceID).
				Str("resource_type", resource.GetResourceType()).
				Str("sku", resource.GetSku()).
				Str("reason", "filter mismatch").
				Msg("skipping resource in recommendations batch")
			continue
		}

		pctx.BatchStats.MatchedResources++

		// Determine region (default to plugin's region if not specified)
		region := resource.GetRegion()
		if region == "" {
			region = p.region
		}

		// Generate recommendations based on resource type.
		// Use serviceResolver to cache normalized type (optimization: compute once per resource)
		resolver := newServiceResolver(resource.GetResourceType())
		service := resolver.ServiceType()
		var recs []*pbc.Recommendation

		switch service {
		case serviceEC2:
			recs = p.generateEC2Recommendations(
				resource.GetSku(), region, ExtractEC2AttributesFromTags(pricingTags(resource)))
		case serviceEBS:
			recs = p.getEBSRecommendations(resource.GetSku(), region, pricingTags(resource))
		case serviceRDS:
			lookup := extractRDSLookup(pricingTags(resource))
			recs = p.generateRDSRecommendations(resource.GetSku(), lookup, region)
		case serviceElastiCache, serviceLambda, serviceNATGW:
			recs = p.generateStaticServiceRecommendations(service, resource, region)
		case serviceEKS:
			// EKS clusters currently only get support lifecycle recommendations.
		default:
			// Log unsupported service types at debug level
			p.logger.Debug().
				Str("trace_id", traceID).
				Str("resource_type", resource.GetResourceType()).
				Str("detected_service", service).
				Str("reason", "unsupported service for recommendations").
				Msg("no recommendations generated for resource")
			if p.strictValidation {
				err := p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("strict validation: service %q does not support recommendations (resource_type: %s)",
						service, resource.GetResourceType()),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
				return nil, err
			}
		}

		if upgrade := p.supportUpgradeRecommendation(traceID, service, resource, region, start); upgrade != nil {
			recs = append(recs, upgrade)
		}

		// Populate correlation info: Native Id takes priority over tag (FR-001, FR-002, FR-003)
		for _, rec := range recs {
			if rec.GetResource() != nil {
				// Priority 1: Use native Id field from ResourceDescriptor (FR-001, FR-002)
				if id := strings.TrimSpace(resource.GetId()); id != "" {
					rec.Resource.Id = id
					p.logger.Trace().
						Str(pluginsdk.FieldTraceID, traceID).
						Str("id_source", "native").
						Str("id", id).
						Msg("using native ID for recommendation correlation")
				} else if resourceID := descriptorTags(resource)["resource_id"]; resourceID != "" {
					// Priority 2: Fall back to resource_id tag for backward compat (FR-003)
					rec.Resource.Id = resourceID
					p.logger.Trace().
						Str(pluginsdk.FieldTraceID, traceID).
						Str("id_source", "tag").
						Str("id", resourceID).
						Msg("using tag ID for recommendation correlation")
				}
				// Use name tag if available (FR-004 - unchanged)
				if name := descriptorTags(resource)["name"]; name != "" {
					rec.Resource.Name = name
				}
			} else { // Handle missing resource impact logging (rec.Resource is nil here)
				p.logger.Warn().
					Str("recommendation_id", rec.GetId()).
					Msg("recommendation missing resource data")
			}

			assignStableRecommendationID(resource, rec)

			if rec.GetImpact() != nil {
				pctx.BatchStats.TotalSavings += rec.GetImpact().GetEstimatedSavings()
			} else {
				resourceSKU := ""
				if rec.GetResource() != nil {
					resourceSKU = rec.GetResource().GetSku()
				}
				p.logger.Warn().
					Str("recommendation_id", rec.GetId()).
					Str("resource_sku", resourceSKU).
					Msg("recommendation missing impact data, skipping savings aggregation")
			}
		}

		recommendations = append(recommendations, recs...)
	}

	// The same identified resource twice would mint the same UUID twice.
	// Drop the copies before visibility so the response ids stay unique.
	recommendations = dedupeRecommendationIDs(recommendations)

	// Excluded ids are omitted even when include_dismissed is set. This plugin
	// stores no dismissals, so DismissedIDs stays empty.
	recommendations = pluginsdk.ApplyRecommendationVisibility(recommendations, pluginsdk.RecommendationVisibility{
		ExcludedIDs:      req.GetExcludedRecommendationIds(),
		IncludeDismissed: req.GetIncludeDismissed(),
	})

	// FR-010: Summary logging (one line per batch, not per resource)
	p.traceLogger(traceID, "GetRecommendations").Info().
		Int("total_resources", pctx.BatchStats.TotalResources).
		Int("matched_resources", pctx.BatchStats.MatchedResources).
		Int("recommendation_count", len(recommendations)).
		Int("skipped_resources", skippedCount).
		Float64("total_savings", recommendationSavings(recommendations)).
		Int64(pluginsdk.FieldDurationMs, time.Since(start).Milliseconds()).
		Msg("batch recommendations generated")

	return &pbc.GetRecommendationsResponse{
		Recommendations: recommendations,
		Summary:         pluginsdk.CalculateRecommendationSummary(recommendations, projectionPeriodMonthly),
	}, nil
}

// generateEC2Recommendations creates recommendations for an EC2 instance.
// Returns up to 2 recommendations: generation upgrade and/or Graviton migration.
// Both are priced with the instance's own OS and tenancy, and the Graviton
// migration is skipped for platforms that have no ARM build (Windows).
func (p *AWSPublicPlugin) generateEC2Recommendations(
	instanceType, region string,
	attrs EC2Attributes,
) []*pbc.Recommendation {
	var recommendations []*pbc.Recommendation

	// Generation upgrade (FR-002)
	if rec := p.getGenerationUpgradeRecommendation(instanceType, region, attrs); rec != nil {
		recommendations = append(recommendations, rec)
	}

	// Graviton migration (FR-003)
	if rec := p.getGravitonRecommendation(instanceType, region, attrs); rec != nil {
		recommendations = append(recommendations, rec)
	}

	return recommendations
}

// getGenerationUpgradeRecommendation returns a recommendation to upgrade to a newer
// EC2 instance generation if available and cost-effective.
// Implements FR-002, FR-005, FR-006, FR-011 from spec.md.
func (p *AWSPublicPlugin) getGenerationUpgradeRecommendation(
	instanceType, region string,
	attrs EC2Attributes,
) *pbc.Recommendation {
	family, size := parseInstanceType(instanceType)
	if family == "" {
		return nil
	}

	newFamily, exists := generationUpgradeMap[family]
	if !exists {
		return nil
	}

	newType := newFamily + "." + size

	currentPrice, found := p.pricing.EC2OnDemandPricePerHour(instanceType, attrs.OS, attrs.Tenancy)
	if !found {
		return nil
	}

	newPrice, found := p.pricing.EC2OnDemandPricePerHour(newType, attrs.OS, attrs.Tenancy)
	// FR-011: Only recommend when new price <= current price
	if !found || newPrice > currentPrice {
		return nil
	}

	// FR-005: Calculate monthly savings based on 730 hours/month
	currentMonthly := currentPrice * carbon.HoursPerMonth
	newMonthly := newPrice * carbon.HoursPerMonth
	savings := currentMonthly - newMonthly
	savingsPercent := 0.0
	if currentMonthly > 0 {
		savingsPercent = (savings / currentMonthly) * 100
	}

	// FR-006: Set confidence level to 0.9 (high) for generation upgrades
	confidence := confidenceHigh

	// Build reasoning with optional Graviton alternative note
	reasoning := []string{
		fmt.Sprintf("Newer %s instances offer better performance", newFamily),
		"Drop-in replacement with no architecture changes required",
	}

	// Check if there's a Graviton alternative for the recommended family
	gravitonFamily, hasGraviton := gravitonMap[newFamily]
	if hasGraviton && platformSupportsGraviton(attrs.OS) {
		gravitonType := gravitonFamily + "." + size
		reasoning = append(reasoning,
			fmt.Sprintf("Alternative: consider %s for ARM compatibility (~20%% additional savings)", gravitonType))
	}

	return &pbc.Recommendation{
		Id:         uuid.New().String(),
		Category:   pbc.RecommendationCategory_RECOMMENDATION_CATEGORY_COST,
		ActionType: pbc.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MODIFY,
		Resource: &pbc.ResourceRecommendationInfo{
			Provider:     providerAWS,
			ResourceType: serviceEC2,
			Region:       region,
			Sku:          instanceType,
		},
		ActionDetail: &pbc.Recommendation_Modify{
			Modify: &pbc.ModifyAction{
				ModificationType:  modTypeGenUpgrade,
				CurrentConfig:     map[string]string{recFieldInstanceType: instanceType},
				RecommendedConfig: map[string]string{recFieldInstanceType: newType},
			},
		},
		Impact: &pbc.RecommendationImpact{
			EstimatedSavings:  savings,
			Currency:          currencyUSD,
			ProjectionPeriod:  projectionPeriodMonthly,
			CurrentCost:       currentMonthly,
			ProjectedCost:     newMonthly,
			SavingsPercentage: savingsPercent,
		},
		Priority:        pbc.RecommendationPriority_RECOMMENDATION_PRIORITY_MEDIUM,
		ConfidenceScore: &confidence,
		Description: fmt.Sprintf("Upgrade from %s to %s for better performance at same or lower cost",
			instanceType, newType),
		Reasoning: reasoning,
		Source:    sourceAWSPublic,
	}
}

// platformSupportsGraviton reports whether an EC2 platform has an ARM build.
// Windows does not; Linux, RHEL, and SUSE do.
func platformSupportsGraviton(os string) bool {
	return os != platformWindows
}

// getGravitonRecommendation returns a recommendation to migrate to ARM-based
// Graviton instances if available and cost-effective.
// Implements FR-003, FR-007, FR-012 from spec.md.
func (p *AWSPublicPlugin) getGravitonRecommendation(
	instanceType, region string,
	attrs EC2Attributes,
) *pbc.Recommendation {
	if !platformSupportsGraviton(attrs.OS) {
		return nil
	}

	family, size := parseInstanceType(instanceType)
	if family == "" {
		return nil
	}

	gravitonFamily, exists := gravitonMap[family]
	if !exists {
		return nil
	}

	gravitonType := gravitonFamily + "." + size

	currentPrice, found := p.pricing.EC2OnDemandPricePerHour(instanceType, attrs.OS, attrs.Tenancy)
	if !found {
		return nil
	}

	gravitonPrice, found := p.pricing.EC2OnDemandPricePerHour(gravitonType, attrs.OS, attrs.Tenancy)
	// FR-011: Only recommend when new price <= current price
	if !found || gravitonPrice > currentPrice {
		return nil
	}

	// FR-005: Calculate monthly savings based on 730 hours/month
	currentMonthly := currentPrice * carbon.HoursPerMonth
	gravitonMonthly := gravitonPrice * carbon.HoursPerMonth
	savings := currentMonthly - gravitonMonthly
	savingsPercent := 0.0
	if currentMonthly > 0 {
		savingsPercent = (savings / currentMonthly) * 100
	}

	// FR-007: Set confidence level to 0.7 (medium) for Graviton recommendations
	confidence := confidenceMedium
	return &pbc.Recommendation{
		Id:         uuid.New().String(),
		Category:   pbc.RecommendationCategory_RECOMMENDATION_CATEGORY_COST,
		ActionType: pbc.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MODIFY,
		Resource: &pbc.ResourceRecommendationInfo{
			Provider:     providerAWS,
			ResourceType: serviceEC2,
			Region:       region,
			Sku:          instanceType,
		},
		ActionDetail: &pbc.Recommendation_Modify{
			Modify: &pbc.ModifyAction{
				ModificationType: modTypeGraviton,
				CurrentConfig:    map[string]string{recFieldInstanceType: instanceType, recFieldArchitecture: archX86},
				RecommendedConfig: map[string]string{
					recFieldInstanceType: gravitonType,
					recFieldArchitecture: archARM64,
				},
			},
		},
		Impact: &pbc.RecommendationImpact{
			EstimatedSavings:  savings,
			Currency:          currencyUSD,
			ProjectionPeriod:  projectionPeriodMonthly,
			CurrentCost:       currentMonthly,
			ProjectedCost:     gravitonMonthly,
			SavingsPercentage: savingsPercent,
		},
		Priority:        pbc.RecommendationPriority_RECOMMENDATION_PRIORITY_LOW,
		ConfidenceScore: &confidence,
		Description: fmt.Sprintf("Migrate from %s to %s (Graviton) for ~%.0f%% cost savings",
			instanceType, gravitonType, savingsPercent),
		Reasoning: []string{
			"Graviton instances are typically ~20% cheaper with comparable performance",
			"Requires validation that application supports ARM architecture",
		},
		// FR-012: Include relevant metadata (architecture warnings)
		Metadata: map[string]string{
			"architecture_change": "x86_64 -> arm64",
			"requires_validation": "Application must support ARM architecture",
		},
		Source: sourceAWSPublic,
	}
}

// getEBSRecommendations returns recommendations for EBS volume optimization.
// Currently supports gp2 to gp3 migration.
// Implements FR-004, FR-006 from spec.md.
func (p *AWSPublicPlugin) getEBSRecommendations(
	volumeType, region string,
	tags map[string]string,
) []*pbc.Recommendation {
	// Only recommend for gp2 volumes
	if volumeType != volumeTypeGP2 {
		return nil
	}

	// Extract size from tags, default to defaultEBSVolumeGB per edge case spec
	sizeGB := defaultEBSVolumeGB
	if sizeStr, sizeFound := tags["size"]; sizeFound {
		if parsed, err := strconv.Atoi(sizeStr); err == nil && parsed > 0 {
			sizeGB = parsed
		}
	} else if volSizeStr, volFound := tags["volume_size"]; volFound {
		if parsed, err := strconv.Atoi(volSizeStr); err == nil && parsed > 0 {
			sizeGB = parsed
		}
	}

	gp2Price, found := p.pricing.EBSPricePerGBMonth("gp2")
	if !found {
		return nil
	}

	gp3Price, found := p.pricing.EBSPricePerGBMonth(volumeTypeGP3)
	// FR-011: Only recommend when new price <= current price
	if !found || gp3Price > gp2Price {
		return nil
	}

	currentMonthly := gp2Price * float64(sizeGB)
	gp3Monthly := gp3Price * float64(sizeGB)
	savings := currentMonthly - gp3Monthly
	savingsPercent := 0.0
	if currentMonthly > 0 {
		savingsPercent = (savings / currentMonthly) * 100
	}

	// FR-006: Set confidence level to 0.9 (high) for EBS volume changes
	confidence := confidenceHigh
	return []*pbc.Recommendation{{
		Id:         uuid.New().String(),
		Category:   pbc.RecommendationCategory_RECOMMENDATION_CATEGORY_COST,
		ActionType: pbc.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MODIFY,
		Resource: &pbc.ResourceRecommendationInfo{
			Provider:     providerAWS,
			ResourceType: serviceEBS,
			Region:       region,
			Sku:          volumeType,
		},
		ActionDetail: &pbc.Recommendation_Modify{
			Modify: &pbc.ModifyAction{
				ModificationType: modTypeVolumeUpgrade,
				CurrentConfig: map[string]string{
					recFieldVolumeType: volumeTypeGP2,
					"size_gb":          strconv.Itoa(sizeGB),
				},
				RecommendedConfig: map[string]string{
					recFieldVolumeType: volumeTypeGP3,
					"size_gb":          strconv.Itoa(sizeGB),
				},
			},
		},
		Impact: &pbc.RecommendationImpact{
			EstimatedSavings:  savings,
			Currency:          currencyUSD,
			ProjectionPeriod:  projectionPeriodMonthly,
			CurrentCost:       currentMonthly,
			ProjectedCost:     gp3Monthly,
			SavingsPercentage: savingsPercent,
		},
		Priority:        pbc.RecommendationPriority_RECOMMENDATION_PRIORITY_MEDIUM,
		ConfidenceScore: &confidence,
		Description:     fmt.Sprintf("Upgrade %dGB gp2 volume to gp3 for ~%.0f%% cost savings", sizeGB, savingsPercent),
		Reasoning: []string{
			"gp3 volumes are ~20% cheaper than gp2",
			"gp3 provides better baseline performance (3000 IOPS, 125 MB/s)",
			"API-compatible change with no data migration required",
		},
		// FR-012: Include relevant metadata (performance info)
		Metadata: map[string]string{
			"baseline_iops":       "gp2: 100 IOPS/GB, gp3: 3000 IOPS (included)",
			"baseline_throughput": "gp2: 128-250 MB/s, gp3: 125 MB/s (included)",
		},
		Source: sourceAWSPublic,
	}}
}

// rdsLookup is what an RDS instance is priced by in recommendations: its
// engine, its declared license model, and its deployment option.
type rdsLookup struct {
	engine  rdsEngine
	license rdsLicenseModel
	multiAZ bool
}

// extractRDSLookup resolves the engine, the declared license model, and the
// deployment option from resource tags.
func extractRDSLookup(tags map[string]string) rdsLookup {
	engine := resolveRDSEngine(tags)
	return rdsLookup{engine: engine, license: parseRDSLicenseModel(tags), multiAZ: rdsMultiAZPriced(tags, engine)}
}

// rdsRecommendationRates looks up the hourly rate of the current RDS class
// and of a recommended target class.
//
// The current class is queried with the declared license model. The target
// is queried with the edition and license model of the current class's
// selected row, not the default preference: a target that sells the edition
// only as bring-your-own-license would otherwise be compared with a License
// included current class, and the license would count as savings. Both classes
// use the same deployment option.
//
// The rates are full hourly rates: an unbundled SQL Server class includes its
// separately billed license. ok is false when either rate, or either side's
// license, is missing.
func (p *AWSPublicPlugin) rdsRecommendationRates(
	instanceType, targetType string,
	lookup rdsLookup,
) (float64, float64, bool) {
	query := pricing.RDSInstanceQuery{
		InstanceType: instanceType,
		Engine:       lookup.engine.priceList,
		Edition:      lookup.engine.edition,
		LicenseModel: lookup.license.filter,
		MultiAZ:      lookup.multiAZ,
	}
	current, found := p.pricing.RDSInstancePrice(query)
	if !found {
		return 0, 0, false
	}
	query.InstanceType = targetType
	query.Edition = current.Edition
	query.LicenseModel = current.LicenseModel
	target, found := p.pricing.RDSInstancePrice(query)
	if !found || current.LicenseMissing || target.LicenseMissing {
		return 0, 0, false
	}
	return current.HourlyRate + current.LicenseHourly, target.HourlyRate + target.LicenseHourly, true
}

// generateRDSRecommendations creates recommendations for an RDS instance.
// Returns up to 2 recommendations: generation upgrade and/or Graviton migration.
// Graviton is only recommended for engines that support it (MySQL, PostgreSQL, MariaDB).
func (p *AWSPublicPlugin) generateRDSRecommendations(
	instanceType string,
	lookup rdsLookup,
	region string,
) []*pbc.Recommendation {
	var recommendations []*pbc.Recommendation

	// An engine the plugin does not price (Aurora, RDS Custom, a typo) would
	// be compared at MySQL rates, so it gets no recommendation.
	if lookup.engine.unsupported() {
		return nil
	}

	// Generation upgrade
	if rec := p.getRDSGenerationUpgradeRecommendation(instanceType, lookup, region); rec != nil {
		recommendations = append(recommendations, rec)
	}

	// Graviton migration (only for supported engines)
	if rdsGravitonSupportedEngines[lookup.engine.family] {
		if rec := p.getRDSGravitonRecommendation(instanceType, lookup, region); rec != nil {
			recommendations = append(recommendations, rec)
		}
	}

	return recommendations
}

// getRDSGenerationUpgradeRecommendation returns a recommendation to upgrade to a newer
// RDS instance generation if available and cost-effective.
func (p *AWSPublicPlugin) getRDSGenerationUpgradeRecommendation(
	instanceType string,
	lookup rdsLookup,
	region string,
) *pbc.Recommendation {
	engine := lookup.engine.family
	family, size := parseRDSInstanceType(instanceType)
	if family == "" {
		return nil
	}

	newFamily, exists := rdsGenerationUpgradeMap[family]
	if !exists {
		return nil
	}

	newType := newFamily + "." + size

	currentPrice, newPrice, ok := p.rdsRecommendationRates(instanceType, newType, lookup)
	if !ok || newPrice > currentPrice {
		return nil
	}

	currentMonthly := currentPrice * carbon.HoursPerMonth
	newMonthly := newPrice * carbon.HoursPerMonth
	savings := currentMonthly - newMonthly
	savingsPercent := 0.0
	if currentMonthly > 0 {
		savingsPercent = (savings / currentMonthly) * 100
	}

	confidence := confidenceHigh

	reasoning := []string{
		fmt.Sprintf("Newer %s instances offer better performance for %s", newFamily, engine),
		"Drop-in replacement with no architecture changes required",
	}

	// Check if there's a Graviton alternative for the recommended family
	if gravitonFamily, hasGraviton := rdsGravitonMap[newFamily]; hasGraviton && rdsGravitonSupportedEngines[engine] {
		gravitonType := gravitonFamily + "." + size
		reasoning = append(reasoning,
			fmt.Sprintf("Alternative: consider %s for ARM compatibility (~20%% additional savings)", gravitonType))
	}

	return &pbc.Recommendation{
		Id:         uuid.New().String(),
		Category:   pbc.RecommendationCategory_RECOMMENDATION_CATEGORY_COST,
		ActionType: pbc.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MODIFY,
		Resource: &pbc.ResourceRecommendationInfo{
			Provider:     providerAWS,
			ResourceType: serviceRDS,
			Region:       region,
			Sku:          instanceType,
		},
		ActionDetail: &pbc.Recommendation_Modify{
			Modify: &pbc.ModifyAction{
				ModificationType:  modTypeGenUpgrade,
				CurrentConfig:     map[string]string{recFieldInstanceType: instanceType, recFieldEngine: engine},
				RecommendedConfig: map[string]string{recFieldInstanceType: newType, recFieldEngine: engine},
			},
		},
		Impact: &pbc.RecommendationImpact{
			EstimatedSavings:  savings,
			Currency:          currencyUSD,
			ProjectionPeriod:  projectionPeriodMonthly,
			CurrentCost:       currentMonthly,
			ProjectedCost:     newMonthly,
			SavingsPercentage: savingsPercent,
		},
		Priority:        pbc.RecommendationPriority_RECOMMENDATION_PRIORITY_MEDIUM,
		ConfidenceScore: &confidence,
		Description: fmt.Sprintf("Upgrade RDS %s from %s to %s for better performance at same or lower cost",
			engine, instanceType, newType),
		Reasoning: reasoning,
		Source:    sourceAWSPublic,
	}
}

// getRDSGravitonRecommendation returns a recommendation to migrate to ARM-based
// Graviton RDS instances if available and cost-effective.
// Only called for engines that support Graviton (MySQL, PostgreSQL, MariaDB).
func (p *AWSPublicPlugin) getRDSGravitonRecommendation(
	instanceType string,
	lookup rdsLookup,
	region string,
) *pbc.Recommendation {
	engine := lookup.engine.family
	family, size := parseRDSInstanceType(instanceType)
	if family == "" {
		return nil
	}

	gravitonFamily, exists := rdsGravitonMap[family]
	if !exists {
		return nil
	}

	gravitonType := gravitonFamily + "." + size

	currentPrice, gravitonPrice, ok := p.rdsRecommendationRates(instanceType, gravitonType, lookup)
	if !ok || gravitonPrice > currentPrice {
		return nil
	}

	currentMonthly := currentPrice * carbon.HoursPerMonth
	gravitonMonthly := gravitonPrice * carbon.HoursPerMonth
	savings := currentMonthly - gravitonMonthly
	savingsPercent := 0.0
	if currentMonthly > 0 {
		savingsPercent = (savings / currentMonthly) * 100
	}

	confidence := confidenceMedium
	return &pbc.Recommendation{
		Id:         uuid.New().String(),
		Category:   pbc.RecommendationCategory_RECOMMENDATION_CATEGORY_COST,
		ActionType: pbc.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MODIFY,
		Resource: &pbc.ResourceRecommendationInfo{
			Provider:     providerAWS,
			ResourceType: serviceRDS,
			Region:       region,
			Sku:          instanceType,
		},
		ActionDetail: &pbc.Recommendation_Modify{
			Modify: &pbc.ModifyAction{
				ModificationType: modTypeGraviton,
				CurrentConfig: map[string]string{
					recFieldInstanceType: instanceType,
					recFieldEngine:       engine,
					recFieldArchitecture: archX86,
				},
				RecommendedConfig: map[string]string{
					recFieldInstanceType: gravitonType,
					recFieldEngine:       engine,
					recFieldArchitecture: archARM64,
				},
			},
		},
		Impact: &pbc.RecommendationImpact{
			EstimatedSavings:  savings,
			Currency:          currencyUSD,
			ProjectionPeriod:  projectionPeriodMonthly,
			CurrentCost:       currentMonthly,
			ProjectedCost:     gravitonMonthly,
			SavingsPercentage: savingsPercent,
		},
		Priority:        pbc.RecommendationPriority_RECOMMENDATION_PRIORITY_LOW,
		ConfidenceScore: &confidence,
		Description: fmt.Sprintf("Migrate RDS %s from %s to %s (Graviton) for ~%.0f%% cost savings",
			engine, instanceType, gravitonType, savingsPercent),
		Reasoning: []string{
			"Graviton RDS instances are typically ~20% cheaper with comparable performance",
			fmt.Sprintf("Validated: %s engine supports Graviton architecture", engine),
		},
		Metadata: map[string]string{
			"architecture_change": "x86_64 -> arm64",
			recFieldEngine:        engine,
		},
		Source: sourceAWSPublic,
	}
}

// matchesFilter checks if a resource matches the given filter criteria.
// Implements FR-005 (AND operation).
func (p *AWSPublicPlugin) matchesFilter(resource *pbc.ResourceDescriptor, filter *pbc.RecommendationFilter) bool {
	if filter == nil {
		return true
	}

	// Check Region
	if filter.GetRegion() != "" && filter.GetRegion() != resource.GetRegion() {
		return false
	}

	// Check ResourceType
	if filter.GetResourceType() != "" && filter.GetResourceType() != normalizeResourceType(resource.GetResourceType()) {
		return false
	}

	// Check Sku
	if filter.GetSku() != "" && filter.GetSku() != resource.GetSku() {
		return false
	}

	// Check Tags (if filter has tags, resource must have all of them with matching values)
	if filterTags := recommendationFilterTags(filter); len(filterTags) > 0 {
		resourceTags := descriptorTags(resource)
		for k, v := range filterTags {
			if resVal, ok := resourceTags[k]; !ok || resVal != v {
				return false
			}
		}
	}

	return true
}

// normalizeInput converts a GetRecommendationsRequest into a ProcessingContext.
// If TargetResources is populated, uses it as the scope.
// Otherwise, constructs a single-item scope from Filter fields (legacy mode).
//
// Filter types are normalized for comparison. Defensive copies of target
// resources retain the original type for estimators that distinguish subtypes.
func (p *AWSPublicPlugin) normalizeInput(req *pbc.GetRecommendationsRequest) *ProcessingContext {
	pctx := &ProcessingContext{}

	// Deep copy Filter to avoid mutating caller's object (thread-safety for concurrent gRPC calls)
	if req.GetFilter() != nil {
		if cloned, ok := proto.Clone(req.GetFilter()).(*pbc.RecommendationFilter); ok {
			pctx.Filter = cloned
		}
	}

	// Issue #124: Normalize filter resource type if present
	if pctx.Filter != nil && pctx.Filter.GetResourceType() != "" {
		pctx.Filter.ResourceType = normalizeResourceType(pctx.Filter.GetResourceType())
	}

	if len(req.GetTargetResources()) > 0 {
		// Batch mode: deep copy each ResourceDescriptor to avoid mutating caller's objects
		pctx.Scope = make([]*pbc.ResourceDescriptor, 0, len(req.GetTargetResources()))
		for _, res := range req.GetTargetResources() {
			if res == nil {
				continue
			}
			if cloned, ok := proto.Clone(res).(*pbc.ResourceDescriptor); ok && cloned != nil {
				pctx.Scope = append(pctx.Scope, cloned)
			}
		}
	} else if req.GetFilter() != nil && req.GetFilter().GetSku() != "" {
		// Legacy mode: construct single-item scope from Filter (already cloned above)
		pctx.Scope = []*pbc.ResourceDescriptor{{
			ResourceType: req.GetFilter().GetResourceType(),
			Sku:          pctx.Filter.GetSku(),
			Region:       pctx.Filter.GetRegion(),
			Tags:         copyTags(recommendationFilterTags(pctx.Filter)), // Deep copy to avoid sharing map
			Provider:     providerAWS,                                     // Implicit for this plugin
		}}
	}

	pctx.BatchStats.TotalResources = len(pctx.Scope)
	return pctx
}

// copyTags creates a shallow copy of a tags map.
// Returns nil if input is nil, preserving the distinction between nil and empty maps.
func copyTags(tags map[string]string) map[string]string {
	if tags == nil {
		return nil
	}
	result := make(map[string]string, len(tags))
	maps.Copy(result, tags)
	return result
}
