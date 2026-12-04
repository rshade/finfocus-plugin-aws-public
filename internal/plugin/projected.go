package plugin

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk/mapping"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"

	"github.com/rshade/finfocus-plugin-aws-public/internal/carbon"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

const (
	defaultEBSGB      = 8
	defaultEBSGBStr   = "8"
	defaultRDSEngine  = rdsEngineMySQL
	defaultRDSStorage = volumeTypeGP2
	defaultRDSSizeGB  = 20
	defaultRDSSizeStr = "20"
)

// normalizeResourceType converts various resource type formats to a canonical form.
// Examples:
//   - "aws:ec2/instance:Instance" -> "ec2"
//   - "aws:ebs:Volume" -> "ebs"
//   - "aws:ec2/vpc:Vpc" -> "vpc"
//   - "ec2" -> "ec2"
func normalizeResourceType(resourceType string) string { //nolint:gocognit
	rt := strings.ToLower(resourceType)

	// Pattern: aws:<service>/...:... or aws:<service>:...
	if strings.HasPrefix(rt, "aws:") {
		// Special case: aws:ec2/volume is EBS
		if strings.Contains(rt, "ec2/volume") {
			return serviceEBS
		}
		// NAT Gateway must be detected before generic EC2 normalization.
		if strings.Contains(rt, "ec2/natgateway") || strings.HasPrefix(rt, "aws:natgateway") {
			return serviceNATGW
		}

		// Elastic IPs are billed, unlike the other aws:ec2/* networking types.
		if isElasticIPType(rt) {
			return serviceEIP
		}

		// IAM resources (prefix match)
		if strings.HasPrefix(rt, "aws:iam/") {
			return serviceIAM
		}

		// ASG: aws:autoscaling/group:Group
		if strings.Contains(rt, "autoscaling/group") {
			return serviceASG
		}

		// EKS Fargate pods must be detected before the generic eks service.
		if isEKSFargatePodType(rt) {
			return serviceEKSFargate
		}

		// ECS services must be detected before the zero-cost ecs/* patterns.
		if isECSServiceType(rt) {
			return serviceFargate
		}

		// Zero-cost EC2 networking resources (centralized in ZeroCostPulumiPatterns)
		// Use token-aware matching to avoid false positives (e.g., "ec2/vpc" matching "ec2/vpcEndpoint")
		awsSuffix := rt[4:] // Remove "aws:" prefix (already verified above)
		for pattern, service := range ZeroCostPulumiPatterns {
			// Pattern must be a complete path segment, followed by ":" (Pulumi type separator) or end of string
			if strings.HasPrefix(awsSuffix, pattern) {
				remaining := awsSuffix[len(pattern):]
				if remaining == "" || remaining[0] == ':' {
					return service
				}
			}
		}

		// EKS prices only the cluster. Zero-cost eks/* tokens are claimed by
		// ZeroCostPulumiPatterns above. Anything else stays unsupported.
		if eksPath, isEKS := strings.CutPrefix(awsSuffix, "eks/"); isEKS && eksPath != "" {
			switch {
			case eksPath == parentTagECSCluster || strings.HasPrefix(eksPath, parentTagECSCluster+":"):
				return serviceEKS
			case eksPath == "nodegroup" || strings.HasPrefix(eksPath, "nodegroup:"):
				return serviceEKSNodeGroup
			default:
				return resourceType
			}
		}

		// S3 prices only buckets. Policies and other s3/* types have no storage.
		if svc, ok := s3ServiceFromPath(awsSuffix, resourceType); ok {
			return svc
		}

		// EFS prices only the file system. Policies, backup policies, and
		// replication configurations share the service segment but have no
		// estimator, so they must not collapse into "efs".
		if efsPath, isEFS := strings.CutPrefix(awsSuffix, "efs/"); isEFS && efsPath != "" {
			if efsPath == "filesystem" || strings.HasPrefix(efsPath, "filesystem:") {
				return serviceEFS
			}
			return resourceType
		}

		parts := strings.Split(rt[4:], "/")
		if len(parts) > 0 {
			// Extract service from aws:<service>/...
			svcParts := strings.Split(parts[0], ":")
			svc := svcParts[0]
			switch svc {
			case serviceEC2,
				serviceEBS,
				serviceRDS,
				serviceLambda,
				serviceDynamoDB,
				serviceNATGW,
				serviceCloudWatch,
				serviceElastiCache,
				serviceEFS:
				return svc
			case "lb", serviceALB, serviceNLB:
				return serviceELB
			case "natgateway":
				return serviceNATGW
			}
		}
		// If it's an AWS resource but we don't recognize the service canonical form,
		// return the original string to preserve information for detectService fallback.
		return resourceType
	}

	return rt
}

// extractAWSSKU extracts AWS SKU from tags with priority matching SDK behavior.
// Uses SDK mapping.ExtractSKU with extended key list for backwards compatibility
// with both camelCase (SDK standard) and snake_case (legacy) property names.
//
// Priority order: instanceType > instance_class > instanceClass > type > volumeType > volume_type.
func extractAWSSKU(tags map[string]string) string {
	// Use SDK's generic ExtractSKU with extended key list for backwards compatibility.
	// This includes both SDK canonical keys (camelCase) and legacy snake_case variants.
	return mapping.ExtractSKU(tags,
		mapping.AWSKeyInstanceType,  // "instanceType" - EC2
		"instance_class",            // legacy snake_case for RDS
		mapping.AWSKeyInstanceClass, // "instanceClass" - RDS (SDK canonical)
		mapping.AWSKeyType,          // "type" - generic fallback
		mapping.AWSKeyVolumeType,    // "volumeType" - EBS (SDK canonical)
		"volume_type",               // legacy snake_case for EBS
	)
}

// RDS storage tag keys. FinFocus core forwards Pulumi inputs under their
// Pulumi names; the snake_case keys are kept for existing callers.
const (
	rdsTagStorageType       = "storageType"
	rdsTagStorageTypeLegacy = "storage_type"
	rdsTagStorageSize       = "allocatedStorage"
	rdsTagStorageSizeLegacy = "storage_size"
	rdsTagMultiAZ           = "multiAz"
	rdsTagMultiAZLegacy     = "multi_az"
)

// firstTag returns the first non-empty value among keys, checked in order.
// It returns "" when tags is nil or no key has a value.
func firstTag(tags map[string]string, keys ...string) string {
	for _, key := range keys {
		if v := tags[key]; v != "" {
			return v
		}
	}
	return ""
}

// extractAWSRegion extracts AWS region from tags with priority: region > availabilityZone.
// Delegates to SDK mapping.ExtractAWSRegion which handles AZ-to-region conversion.
func extractAWSRegion(tags map[string]string) string {
	return mapping.ExtractAWSRegion(tags)
}

// AWS Price List API databaseEngine attribute values used for RDS pricing lookups.
const (
	awsEngineMySQL      = "MySQL"
	awsEnginePostgreSQL = "PostgreSQL"
	awsEngineMariaDB    = "MariaDB"
	awsEngineOracle     = "Oracle"
	awsEngineSQLServer  = "SQL Server"
)

// engineNormalization maps user-friendly engine names to AWS pricing API identifiers.
// Multiple aliases (e.g., "postgres" and "postgresql") map to the same canonical name.
var engineNormalization = map[string]string{
	rdsEngineMySQL:      awsEngineMySQL,
	rdsEnginePostgres:   awsEnginePostgreSQL,
	rdsEnginePostgreSQL: awsEnginePostgreSQL,
	rdsEngineMariaDB:    awsEngineMariaDB,
	rdsEngineOracle:     awsEngineOracle,
	"oracle-se2":        awsEngineOracle,
	rdsEngineSQLServer:  awsEngineSQLServer,
	"sqlserver-ex":      awsEngineSQLServer,
	"sql-server":        awsEngineSQLServer,
}

// rdsEngine is the engine an RDS request is priced as.
type rdsEngine struct {
	// priceList is the Price List databaseEngine name used as the index key,
	// for example "PostgreSQL".
	priceList string
	// input is the lowercased engine input, empty when none was sent.
	input string
	// defaulted is true when the input was absent or not recognized, so MySQL
	// is priced instead.
	defaulted bool
}

// resolveRDSEngine maps the engine input to the Price List engine name.
// GetProjectedCost and GetPricingSpec both use it, so they look up the same
// index key. An absent or unrecognized engine is priced as MySQL.
func resolveRDSEngine(tags map[string]string) rdsEngine {
	input := strings.ToLower(tags["engine"])
	if name, ok := engineNormalization[input]; ok {
		return rdsEngine{priceList: name, input: input, defaulted: false}
	}
	return rdsEngine{priceList: awsEngineMySQL, input: input, defaulted: true}
}

// unsupported reports whether an engine was sent that the plugin does not
// price, as opposed to no engine at all.
func (e rdsEngine) unsupported() bool {
	return e.defaulted && e.input != ""
}

// validRDSStorageTypes contains the supported RDS storage volume types.
var validRDSStorageTypes = map[string]bool{
	volumeTypeGP2: true,
	volumeTypeGP3: true,
	"io1":         true,
	"io2":         true,
	"standard":    true,
}

// GetProjectedCost estimates the monthly cost for the given resource.
func (p *AWSPublicPlugin) GetProjectedCost( //nolint:funlen
	ctx context.Context,
	req *pbc.GetProjectedCostRequest,
) (*pbc.GetProjectedCostResponse, error) {
	start := time.Now()
	traceID := p.getTraceID(ctx)

	// Early nil check to create serviceResolver (optimization: compute once per request)
	if req == nil || req.GetResource() == nil {
		err := p.newErrorWithID(
			traceID,
			codes.InvalidArgument,
			"request and resource are required",
			pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE,
		)
		p.logErrorWithID(traceID, "GetProjectedCost", err, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
		return nil, err
	}

	resource := req.GetResource()

	// Create resolver early to cache normalized type across validation and routing.
	// This ensures detectService() is called exactly once per request (SC-002).
	resolver := newServiceResolver(resource.GetResourceType())

	// FR-009, FR-010: Use SDK validation + custom region check (US2).
	// The returned descriptor is the canonical copy: alias tags filled in and
	// an empty SKU derived where the service can do that. The caller's
	// request is left unchanged.
	validated, err := p.validateProjectedCostRequestWithResolver(ctx, req, resolver)
	if err != nil {
		errCode := extractErrorCode(err)
		p.logResourceErrorWithID(traceID, "GetProjectedCost", resource, resolver.ServiceType(), err, errCode)
		return nil, err
	}
	resource = validated

	// Test mode: Enhanced logging for request details (US3)
	if p.testMode {
		p.logger.Debug().
			Str(pluginsdk.FieldTraceID, traceID).
			Str("resource_type", resource.GetResourceType()).
			Str("sku", resource.GetSku()).
			Str("region", resource.GetRegion()).
			Str("provider", resource.GetProvider()).
			Msg("Test mode: request details")
	}

	// Route to appropriate estimator based on resource type
	var resp *pbc.GetProjectedCostResponse

	// Use cached service type from resolver (optimization: SC-002)
	serviceType := resolver.ServiceType()
	switch serviceType {
	case serviceEC2:
		resp, err = p.estimateEC2(traceID, resource, req)
	case serviceEBS:
		resp, err = p.estimateEBS(traceID, resource)
	case serviceRDS:
		resp, err = p.estimateRDS(traceID, resource)
	case serviceEKS:
		resp, err = p.estimateEKS(traceID, resource)
	case serviceEKSNodeGroup:
		resp, err = p.estimateEKSNodeGroup(traceID, resource)
	case serviceS3:
		resp, err = p.estimateS3(traceID, resource)
	case serviceLambda:
		resp, err = p.estimateLambda(traceID, resource)
	case serviceDynamoDB:
		resp, err = p.estimateDynamoDB(traceID, resource)
	case serviceELB:
		resp, err = p.estimateELB(traceID, resource)
	case serviceNATGW:
		resp, err = p.estimateNATGateway(traceID, resource)
	case serviceEIP:
		resp, err = p.estimateEIP(traceID, resource)
	case serviceCloudWatch:
		resp, err = p.estimateCloudWatch(traceID, resource)
	case serviceElastiCache:
		resp, err = p.estimateElastiCache(traceID, resource)
	case serviceASG:
		resp, err = p.estimateASG(traceID, resource)
	case serviceEKSFargate:
		resp, err = p.estimateEKSFargate(traceID, resource)
	case serviceEFS:
		resp, err = p.estimateEFS(traceID, resource)
	case serviceFargate:
		resp, err = p.estimateECSFargate(traceID, resource)
	case serviceVPC, serviceSecurityGroup, serviceSubnet, serviceIAM, serviceLaunchTmpl, serviceLaunchConfig,
		serviceECSTaskDef, serviceECSCluster,
		serviceEFSMountTarget, serviceEFSAccessPoint,
		serviceEKSAddon, serviceEKSAccessEntry, serviceEKSAccessPolicyAssociation,
		serviceEKSPodIdentityAssociation, serviceEKSIdentityProviderConfig, serviceEKSFargateProfile,
		serviceInternetGateway, serviceRouteTable, serviceRouteTableAssoc, serviceRoute, serviceAddressAssoc:
		// Zero-cost AWS networking, IAM, and configuration-only resources - no direct charges
		resp = p.estimateZeroCostResource(traceID, resource, serviceType)
	default:
		// Unknown resource type - return $0 with explanation
		resp = &pbc.GetProjectedCostResponse{
			CostPerMonth: 0,
			UnitPrice:    0,
			Currency:     currencyUSD,
			BillingDetail: fmt.Sprintf(
				"Resource type %q not supported for cost estimation",
				resource.GetResourceType(),
			),
		}
	}

	priced := true
	if err != nil {
		if pue, ok := errors.AsType[*PricingUnavailableError](err); ok {
			resp = &pbc.GetProjectedCostResponse{
				CostPerMonth:  0,
				UnitPrice:     0,
				Currency:      currencyUSD,
				BillingDetail: pue.BillingDetail,
			}
			priced = false
		} else {
			p.logResourceErrorWithID(
				traceID, "GetProjectedCost", resource, serviceType, err, pbc.ErrorCode_ERROR_CODE_UNSPECIFIED,
			)
			return nil, err
		}
	}
	if !responseUsedEmbeddedRate(resp) {
		priced = false
	}

	// Test mode: Enhanced logging for calculation result (US3)
	if p.testMode {
		p.logger.Debug().
			Str(pluginsdk.FieldTraceID, traceID).
			Float64("unit_price", resp.GetUnitPrice()).
			Float64("cost_per_month", resp.GetCostPerMonth()).
			Str("currency", resp.GetCurrency()).
			Str("billing_detail", resp.GetBillingDetail()).
			Msg("Test mode: calculation result")
	}

	p.stampProjectedFreshness(resp, serviceType, priced)

	// Log successful completion with all required fields
	p.traceLogger(traceID, "GetProjectedCost").Info().
		Str(pluginsdk.FieldResourceType, resource.GetResourceType()).
		Str("aws_service", resource.GetResourceType()).
		Str("aws_region", resource.GetRegion()).
		Interface("tags", sanitizeTagsForLogging(resource.GetTags())).
		Float64(pluginsdk.FieldCostMonthly, resp.GetCostPerMonth()).
		Int64(pluginsdk.FieldDurationMs, time.Since(start).Milliseconds()).
		Msg("cost calculated")

	return resp, nil
}

// estimateEC2 calculates the projected monthly cost for an EC2 instance.
// traceID is passed from the parent handler to ensure consistent trace correlation.
func (p *AWSPublicPlugin) estimateEC2( //nolint:funlen
	traceID string,
	resource *pbc.ResourceDescriptor,
	req *pbc.GetProjectedCostRequest,
) (*pbc.GetProjectedCostResponse, error) {
	// FR-012: Use resource.GetSku() first, fallback to tags extraction
	instanceType := resource.GetSku()
	if instanceType == "" {
		instanceType = extractAWSSKU(pricingTags(resource))
	}

	// Extract OS and tenancy using shared helper (FR-001, FR-002)
	ec2Attrs := ExtractEC2AttributesFromTags(pricingTags(resource))

	// FR-020: Lookup pricing using embedded data
	hourlyRate, found := p.pricing.EC2OnDemandPricePerHour(instanceType, ec2Attrs.OS, ec2Attrs.Tenancy)
	if !found {
		return nil, &PricingUnavailableError{
			Service:       "EC2",
			SKU:           instanceType,
			BillingDetail: fmt.Sprintf(PricingNotFoundTemplate, "EC2 instance type", instanceType),
		}
	}

	// Debug log successful lookup
	p.logger.Debug().
		Str("instance_type", instanceType).
		Str("aws_region", p.region).
		Str("pricing_source", "embedded").
		Float64("unit_price", hourlyRate).
		Msg("EC2 pricing lookup successful")

	// FR-021: Calculate monthly cost (730 hours/month)
	computeCost := hourlyRate * carbon.HoursPerMonth
	costPerMonth := computeCost
	billingDetail := fmt.Sprintf("On-demand %s, %s tenancy, 730 hrs/month", ec2Attrs.OS, ec2Attrs.Tenancy)

	// Root EBS volume cost. A nested rootBlockDevice attribute wins over the
	// tag map. pricingTags only overlays scalars, so the struct is read here.
	rootLogger := *p.traceLogger(traceID, "GetProjectedCost")
	rootVol := ExtractRootVolumeFromStruct(resource.GetAttributes(), rootLogger)
	if !rootVol.Present {
		rootVol = ExtractRootVolumeFromTags(pricingTags(resource), rootLogger)
	}
	var rootVolumeCost float64
	if rootVol.Present {
		if ebsRate, ebsFound := p.pricing.EBSPricePerGBMonth(rootVol.VolumeType); ebsFound {
			rootVolumeCost = ebsRate * float64(rootVol.SizeGB)
			costPerMonth += rootVolumeCost
			billingDetail += fmt.Sprintf(
				" + %dGB %s root volume ($%.2f/mo)",
				rootVol.SizeGB, rootVol.VolumeType, rootVolumeCost,
			)

			p.traceLogger(traceID, "GetProjectedCost").Debug().
				Str("volume_type", rootVol.VolumeType).
				Int("size_gb", rootVol.SizeGB).
				Float64("root_volume_cost", rootVolumeCost).
				Msg("Root EBS volume cost included in EC2 estimate")
		} else {
			p.traceLogger(traceID, "GetProjectedCost").Warn().
				Str("volume_type", rootVol.VolumeType).
				Msg("Root EBS volume type not found in pricing data, skipping root volume cost")
		}
	}

	// Track defaults for metadata enrichment
	var dt DefaultsTracker
	if rootVol.Present {
		if rootVol.TypeDefaulted {
			dt.Add("root_volume_type", defaultRootVolumeType, KindConfig)
		}
		if rootVol.SizeDefaulted {
			dt.Add("root_volume_size", defaultRootVolumeSizeGBStr, KindConfig)
		}
	}

	// FR-022, FR-023, FR-024: Return response with all required fields
	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  costPerMonth,
		UnitPrice:     hourlyRate,
		Currency:      currencyUSD,
		BillingDetail: billingDetail,
		Metadata:      dt.Metadata(),
	}

	// Carbon estimation: Calculate carbon footprint for EC2 instance
	var perResourceUtil *float64
	if u := resource.GetUtilizationPercentage(); u > 0 {
		perResourceUtil = &u
	}
	utilization := carbon.GetUtilization(req.GetUtilizationPercentage(), perResourceUtil)
	carbonGrams, carbonOK := p.carbonEstimator.EstimateCarbonGrams(
		instanceType, resource.GetRegion(), utilization, carbon.HoursPerMonth,
	)

	// Add root volume EBS carbon if applicable
	var rootCarbonGrams float64
	if rootVol.Present {
		rootCarbon, rootCarbonOK := p.ebsEstimator.EstimateCarbonGrams(carbon.EBSVolumeConfig{
			VolumeType: rootVol.VolumeType,
			SizeGB:     float64(rootVol.SizeGB),
			Region:     resource.GetRegion(),
			Hours:      carbon.HoursPerMonth,
		})
		if rootCarbonOK {
			rootCarbonGrams = rootCarbon
		}
	}

	totalCarbonGrams := carbonGrams + rootCarbonGrams
	if carbonOK || rootCarbonGrams > 0 {
		resp.ImpactMetrics = []*pbc.ImpactMetric{
			{
				Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
				Value: totalCarbonGrams,
				Unit:  carbonUnitGCO2e,
			},
		}

		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Str("instance_type", instanceType).
			Str("aws_region", resource.GetRegion()).
			Float64("utilization", utilization).
			Float64("compute_carbon_grams", carbonGrams).
			Float64("root_ebs_carbon_grams", rootCarbonGrams).
			Float64("total_carbon_grams", totalCarbonGrams).
			Msg("Carbon estimation successful")
	} else {
		// Unknown instance type for carbon - log warning but continue with financial cost
		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Str("instance_type", instanceType).
			Msg("Carbon estimation skipped - instance type not in CCF data")
	}

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:ec2:instance", resp)

	return resp, nil
}

// estimateEBS calculates the projected monthly cost for an EBS volume.
// traceID is passed from the parent handler to ensure consistent trace correlation.
func (p *AWSPublicPlugin) estimateEBS(
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	// FR-012: Use resource.GetSku() first, fallback to tags extraction
	volumeType := resource.GetSku()
	if volumeType == "" {
		volumeType = extractAWSSKU(pricingTags(resource))
	}

	// FR-041 & FR-042: Extract size from tags, default to 8GB
	sizeGB := defaultEBSGB
	sizeAssumed := true

	if pricingTags(resource) != nil {
		if sizeStr, sizeFound := pricingTags(resource)["size"]; sizeFound {
			if size := p.validateNonNegativeInt64(traceID, "size", sizeStr); size > 0 {
				sizeGB = int(size)
				sizeAssumed = false
			}
		} else if volSizeStr, volFound := pricingTags(resource)["volume_size"]; volFound {
			if size := p.validateNonNegativeInt64(traceID, "volume_size", volSizeStr); size > 0 {
				sizeGB = int(size)
				sizeAssumed = false
			}
		}
	}

	// FR-020: Lookup pricing using embedded data
	ratePerGBMonth, found := p.pricing.EBSPricePerGBMonth(volumeType)
	if !found {
		return nil, &PricingUnavailableError{
			Service:       "EBS",
			SKU:           volumeType,
			BillingDetail: fmt.Sprintf(PricingNotFoundTemplate, "EBS volume type", volumeType),
		}
	}

	// Debug log successful lookup
	p.logger.Debug().
		Str("storage_type", volumeType).
		Str("aws_region", p.region).
		Str("pricing_source", "embedded").
		Float64("unit_price", ratePerGBMonth).
		Msg("EBS pricing lookup successful")

	// Calculate monthly cost
	costPerMonth := ratePerGBMonth * float64(sizeGB)

	// FR-043: Include assumption in billing_detail if size was defaulted
	var billingDetail string
	if sizeAssumed {
		billingDetail = fmt.Sprintf("%s volume, %d GB (defaulted), $%.4f/GB-month", volumeType, sizeGB, ratePerGBMonth)
	} else {
		billingDetail = fmt.Sprintf("%s volume, %d GB, $%.4f/GB-month", volumeType, sizeGB, ratePerGBMonth)
	}

	// Track defaults for metadata enrichment
	var dt DefaultsTracker
	if sizeAssumed {
		dt.Add("size", defaultEBSGBStr, KindConfig)
	}

	// FR-022, FR-023, FR-024: Build response
	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  costPerMonth,
		UnitPrice:     ratePerGBMonth,
		Currency:      currencyUSD,
		BillingDetail: billingDetail,
		Metadata:      dt.Metadata(),
	}

	// Carbon estimation for EBS volume
	carbonGrams, carbonOK := p.ebsEstimator.EstimateCarbonGrams(carbon.EBSVolumeConfig{
		VolumeType: volumeType,
		SizeGB:     float64(sizeGB),
		Region:     resource.GetRegion(),
		Hours:      HoursPerMonthProd,
	})

	if carbonOK {
		resp.ImpactMetrics = []*pbc.ImpactMetric{
			{
				Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
				Value: carbonGrams,
				Unit:  carbonUnitGCO2e,
			},
		}

		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Str("volume_type", volumeType).
			Int("size_gb", sizeGB).
			Str("aws_region", resource.GetRegion()).
			Float64("carbon_grams", carbonGrams).
			Msg("EBS carbon estimation successful")
	}

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:ebs:volume", resp)

	return resp, nil
}

// estimateS3 calculates projected monthly cost for S3 storage.
func (p *AWSPublicPlugin) estimateS3(
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	tags := pricingTags(resource)
	storageClass, classAssumed := s3StorageClass(resource)

	// Size is real usage. With none given, storage is usage-based and costs $0
	// until actual cost supplies the gigabytes.
	sizeGB := 0.0
	sizeKnown := false
	if sizeStr, ok := tags["size"]; ok {
		if size, err := strconv.ParseFloat(sizeStr, 64); err == nil && size > 0 {
			sizeGB = size
			sizeKnown = true
		}
	}

	// Lookup pricing using embedded data
	ratePerGBMonth, found := p.pricing.S3PricePerGBMonth(storageClass)
	if !found {
		return nil, &PricingUnavailableError{
			Service:       "S3",
			SKU:           storageClass,
			BillingDetail: fmt.Sprintf(PricingNotFoundTemplate, "S3 storage class", storageClass),
		}
	}

	// Debug log successful lookup
	p.logger.Debug().
		Str("storage_class", storageClass).
		Str("aws_region", p.region).
		Str("pricing_source", "embedded").
		Float64("unit_price", ratePerGBMonth).
		Msg("S3 pricing lookup successful")

	// Calculate monthly cost
	costPerMonth := ratePerGBMonth * sizeGB

	var billingDetail string
	if sizeKnown {
		billingDetail = fmt.Sprintf("S3 %s storage, %.0f GB, $%.4f/GB-month", storageClass, sizeGB, ratePerGBMonth)
	} else {
		billingDetail = fmt.Sprintf(
			"S3 %s storage is usage-based, $%.4f/GB-month (size comes from actual cost)",
			storageClass, ratePerGBMonth,
		)
	}

	var dt DefaultsTracker
	if classAssumed {
		dt.Add("storage_class", "STANDARD", KindConfig)
	}
	if !sizeKnown {
		dt.Add("size", "0", KindUsageZero)
	}

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  costPerMonth,
		UnitPrice:     ratePerGBMonth,
		Currency:      currencyUSD,
		BillingDetail: billingDetail,
		Metadata:      dt.Metadata(),
	}

	// Carbon estimation for S3 storage
	s3Estimator := carbon.NewS3Estimator()
	carbonGrams, carbonOK := s3Estimator.EstimateCarbonGrams(carbon.S3StorageConfig{
		StorageClass: storageClass,
		SizeGB:       sizeGB,
		Region:       resource.GetRegion(),
		Hours:        HoursPerMonthProd,
	})

	if carbonOK {
		resp.ImpactMetrics = []*pbc.ImpactMetric{
			{
				Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
				Value: carbonGrams,
				Unit:  carbonUnitGCO2e,
			},
		}

		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Str("storage_class", storageClass).
			Float64("size_gb", sizeGB).
			Str("aws_region", resource.GetRegion()).
			Float64("carbon_grams", carbonGrams).
			Msg("S3 carbon estimation successful")
	}

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:s3:bucket", resp)

	return resp, nil
}

// validateNonNegativeInt64 validates and parses an int64 tag value.
// Returns the parsed value (defaulting to 0 if negative) and logs a warning if invalid.
func (p *AWSPublicPlugin) validateNonNegativeInt64(traceID, tagName, value string) int64 {
	v, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		p.logger.Warn().
			Str(pluginsdk.FieldTraceID, traceID).
			Str("tag", tagName).
			Str("value", value).
			Msg("invalid integer value, defaulting to 0")
		return 0
	}
	if v < 0 {
		p.logger.Warn().
			Str(pluginsdk.FieldTraceID, traceID).
			Str("tag", tagName).
			Int64("value", v).
			Msg("negative value, defaulting to 0")
		return 0
	}
	return v
}

// validateNonNegativeFloat64 validates and parses a float64 tag value.
func (p *AWSPublicPlugin) validateNonNegativeFloat64(traceID, tagName, value string) float64 {
	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		p.logger.Warn().
			Str(pluginsdk.FieldTraceID, traceID).
			Str("tag", tagName).
			Str("value", value).
			Msg("invalid float value, defaulting to 0")
		return 0
	}
	if v < 0 {
		p.logger.Warn().
			Str(pluginsdk.FieldTraceID, traceID).
			Str("tag", tagName).
			Float64("value", v).
			Msg("negative value, defaulting to 0")
		return 0
	}
	return v
}

// estimateDynamoDB calculates projected monthly cost for DynamoDB tables.
func (p *AWSPublicPlugin) estimateDynamoDB( //nolint:gocognit,funlen // length from defaults tracking across two capacity modes
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	var dt DefaultsTracker

	capacityMode := strings.ToLower(resource.GetSku())
	if capacityMode == "" {
		capacityMode = "on-demand"
		dt.Add("capacity_mode", "on-demand", KindConfig)
	}

	var readUnits, writeUnits int64
	var storageGB float64
	storageTagPresent := false
	var billingDetail string
	var unitPrice float64

	// Extract common storage
	if pricingTags(resource) != nil {
		if s, ok := pricingTags(resource)["storage_gb"]; ok {
			storageGB = p.validateNonNegativeFloat64(traceID, "storage_gb", s)
			storageTagPresent = true
		}
	}
	if !storageTagPresent {
		dt.Add("storage_gb", "0", KindUsageZero)
	}

	storagePrice, storageFound := p.pricing.DynamoDBStoragePricePerGBMonth()
	storageCost := storageGB * storagePrice
	var unavailable []string
	if !storageFound {
		p.logger.Warn().
			Str(pluginsdk.FieldTraceID, traceID).
			Str("component", "Storage").
			Msg("DynamoDB storage pricing unavailable")
		unavailable = append(unavailable, "Storage")
	}

	if capacityMode == "provisioned" {
		// Provisioned Mode
		rcuTagPresent, wcuTagPresent := false, false
		if pricingTags(resource) != nil {
			if s, ok := pricingTags(resource)["read_capacity_units"]; ok {
				readUnits = p.validateNonNegativeInt64(traceID, "read_capacity_units", s)
				rcuTagPresent = true
			}
			if s, ok := pricingTags(resource)["write_capacity_units"]; ok {
				writeUnits = p.validateNonNegativeInt64(traceID, "write_capacity_units", s)
				wcuTagPresent = true
			}
		}
		if !rcuTagPresent {
			dt.Add("read_capacity_units", "0", KindUsageZero)
		}
		if !wcuTagPresent {
			dt.Add("write_capacity_units", "0", KindUsageZero)
		}

		rcuPrice, rcuFound := p.pricing.DynamoDBProvisionedRCUPrice()
		wcuPrice, wcuFound := p.pricing.DynamoDBProvisionedWCUPrice()
		unitPrice = rcuPrice // Use RCU as primary unit price

		if !rcuFound {
			p.logger.Warn().
				Str(pluginsdk.FieldTraceID, traceID).
				Str("component", "RCU").
				Msg("DynamoDB provisioned RCU pricing unavailable")
			unavailable = append(unavailable, "RCU")
		}
		if !wcuFound {
			p.logger.Warn().
				Str(pluginsdk.FieldTraceID, traceID).
				Str("component", "WCU").
				Msg("DynamoDB provisioned WCU pricing unavailable")
			unavailable = append(unavailable, "WCU")
		}

		// Monthly cost = (RCU * 730 * price) + (WCU * 730 * price) + (Storage * price)
		rcuCost := float64(readUnits) * 730 * rcuPrice
		wcuCost := float64(writeUnits) * 730 * wcuPrice
		totalCost := rcuCost + wcuCost + storageCost

		billingDetail = fmt.Sprintf("DynamoDB provisioned, %d RCUs, %d WCUs, 730 hrs/month, %.0fGB storage",
			readUnits, writeUnits, storageGB)

		if len(unavailable) > 0 {
			billingDetail += fmt.Sprintf(" (pricing unavailable: %s)", strings.Join(unavailable, ", "))
		}

		// FR-007 & US3: Explicitly mention zero/missing inputs if total cost is 0
		if totalCost == 0 {
			billingDetail += " (missing or zero usage inputs)"
		}

		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Str("capacity_mode", "provisioned").
			Int64("rcu", readUnits).
			Int64("wcu", writeUnits).
			Float64("storage_gb", storageGB).
			Msg("DynamoDB provisioned lookup successful")

		resp := &pbc.GetProjectedCostResponse{
			CostPerMonth:  totalCost,
			UnitPrice:     unitPrice,
			Currency:      currencyUSD,
			BillingDetail: billingDetail,
			Metadata:      dt.Metadata(),
		}

		// Carbon estimation for DynamoDB (storage-based)
		dynamoEstimator := carbon.NewDynamoDBEstimator()
		carbonGrams, carbonOK := dynamoEstimator.EstimateCarbonGrams(carbon.DynamoDBTableConfig{
			SizeGB: storageGB,
			Region: resource.GetRegion(),
			Hours:  HoursPerMonthProd,
		})

		if carbonOK && storageGB > 0 {
			resp.ImpactMetrics = []*pbc.ImpactMetric{
				{
					Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
					Value: carbonGrams,
					Unit:  carbonUnitGCO2e,
				},
			}

			p.traceLogger(traceID, "GetProjectedCost").Debug().
				Float64("storage_gb", storageGB).
				Str("aws_region", resource.GetRegion()).
				Float64("carbon_grams", carbonGrams).
				Msg("DynamoDB carbon estimation successful")
		}

		// Apply growth hint enrichment
		setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:dynamodb:table", resp)

		return resp, nil
	}

	// Default to On-Demand Mode
	readTagPresent, writeTagPresent := false, false
	if pricingTags(resource) != nil {
		if s, ok := pricingTags(resource)["read_requests_per_month"]; ok {
			readUnits = p.validateNonNegativeInt64(traceID, "read_requests_per_month", s)
			readTagPresent = true
		}
		if s, ok := pricingTags(resource)["write_requests_per_month"]; ok {
			writeUnits = p.validateNonNegativeInt64(traceID, "write_requests_per_month", s)
			writeTagPresent = true
		}
	}
	if !readTagPresent {
		dt.Add("read_requests_per_month", "0", KindUsageZero)
	}
	if !writeTagPresent {
		dt.Add("write_requests_per_month", "0", KindUsageZero)
	}

	readPrice, readFound := p.pricing.DynamoDBOnDemandReadPrice()
	writePrice, writeFound := p.pricing.DynamoDBOnDemandWritePrice()
	unitPrice = storagePrice // Use storage as primary unit price for on-demand

	if !readFound {
		p.logger.Warn().
			Str(pluginsdk.FieldTraceID, traceID).
			Str("component", "Read").
			Msg("DynamoDB on-demand read pricing unavailable")
		unavailable = append(unavailable, "Read")
	}
	if !writeFound {
		p.logger.Warn().
			Str(pluginsdk.FieldTraceID, traceID).
			Str("component", "Write").
			Msg("DynamoDB on-demand write pricing unavailable")
		unavailable = append(unavailable, "Write")
	}

	// Monthly cost = (Reads * readPrice) + (Writes * writePrice) + (Storage * storagePrice)
	// Prices are per request unit
	readCost := float64(readUnits) * readPrice
	writeCost := float64(writeUnits) * writePrice
	totalCost := readCost + writeCost + storageCost

	billingDetail = fmt.Sprintf("DynamoDB on-demand, %d reads, %d writes, %.0fGB storage",
		readUnits, writeUnits, storageGB)

	if len(unavailable) > 0 {
		billingDetail += fmt.Sprintf(" (pricing unavailable: %s)", strings.Join(unavailable, ", "))
	}

	// FR-007 & US3: Explicitly mention zero/missing inputs if total cost is 0
	if totalCost == 0 {
		billingDetail += " (missing or zero usage inputs)"
	}

	p.logger.Debug().
		Str("capacity_mode", "on-demand").
		Int64("read_units", readUnits).
		Int64("write_units", writeUnits).
		Float64("storage_gb", storageGB).
		Msg("DynamoDB on-demand lookup successful")

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  totalCost,
		UnitPrice:     unitPrice,
		Currency:      currencyUSD,
		BillingDetail: billingDetail,
		Metadata:      dt.Metadata(),
	}

	// Carbon estimation for DynamoDB (storage-based)
	dynamoEstimator := carbon.NewDynamoDBEstimator()
	carbonGrams, carbonOK := dynamoEstimator.EstimateCarbonGrams(carbon.DynamoDBTableConfig{
		SizeGB: storageGB,
		Region: resource.GetRegion(),
		Hours:  HoursPerMonthProd,
	})

	if carbonOK && storageGB > 0 {
		resp.ImpactMetrics = []*pbc.ImpactMetric{
			{
				Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
				Value: carbonGrams,
				Unit:  carbonUnitGCO2e,
			},
		}

		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Float64("storage_gb", storageGB).
			Str("aws_region", resource.GetRegion()).
			Float64("carbon_grams", carbonGrams).
			Msg("DynamoDB carbon estimation successful")
	}

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:dynamodb:table", resp)

	return resp, nil
}

// parseNonNegativeTag parses a tag value as a non-negative float64.
// Returns the parsed value and true if the tag exists and is valid.
func parseNonNegativeTag(tags map[string]string, key string) (float64, bool) {
	s, ok := tags[key]
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

// extractCapacityUnits reads capacity unit values from resource tags for ELB pricing.
// For ALB it looks for lcu_per_hour, for NLB it looks for nlcu_per_hour, with a
// generic capacity_units fallback. Returns the parsed value and whether a tag was found.
func extractCapacityUnits(
	tags map[string]string, lbType string, logger zerolog.Logger, traceID string,
) (float64, bool) {
	if tags == nil {
		return 0, false
	}

	// Specific tags take precedence
	specificTag := "nlcu_per_hour"
	if lbType == serviceALB {
		specificTag = "lcu_per_hour"
	}

	if v, ok := parseNonNegativeTag(tags, specificTag); ok {
		warnHighCapacityUnits(v, logger, traceID)
		return v, true
	}

	// Generic fallback
	if v, ok := parseNonNegativeTag(tags, "capacity_units"); ok {
		warnHighCapacityUnits(v, logger, traceID)
		return v, true
	}

	return 0, false
}

// warnHighCapacityUnits logs a warning if capacity units exceed the threshold.
func warnHighCapacityUnits(capacityUnits float64, logger zerolog.Logger, traceID string) {
	const warnCapacityUnitThreshold = 1000.0
	if capacityUnits > warnCapacityUnitThreshold {
		logger.Warn().
			Str(pluginsdk.FieldTraceID, traceID).
			Float64("capacity_units", capacityUnits).
			Float64("threshold", warnCapacityUnitThreshold).
			Msg("Capacity units unusually high - verify this is intentional")
	}
}

// estimateELB calculates projected monthly cost for load balancers.
func (p *AWSPublicPlugin) estimateELB(
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	// Gateway load balancers have no price in this plugin. Check before the
	// ALB default so a "gateway" or "gwlb" SKU is never billed as an ALB.
	skuLower := strings.ToLower(strings.TrimSpace(resource.GetSku()))
	if skuLower == skuGWLB || strings.Contains(skuLower, "gateway") {
		return &pbc.GetProjectedCostResponse{
			CostPerMonth:  0,
			UnitPrice:     0,
			Currency:      currencyUSD,
			BillingDetail: detailGWLBUnsupported,
		}, nil
	}

	// 1. Identify Load Balancer Type (ALB vs NLB)
	// Default to ALB per clarification
	lbType := serviceALB
	if strings.Contains(skuLower, serviceNLB) || strings.Contains(skuLower, "network") {
		lbType = serviceNLB
	} else if strings.Contains(skuLower, serviceALB) || strings.Contains(skuLower, "application") {
		lbType = serviceALB
	}

	// 2. Extract Capacity Units from Tags
	capacityUnits, tagFound := extractCapacityUnits(pricingTags(resource), lbType, p.logger, traceID)

	// 3. Lookup Pricing
	var fixedRate, cuRate float64
	var fixedFound, cuFound bool
	var cuMetricName string

	if lbType == serviceALB {
		fixedRate, fixedFound = p.pricing.ALBPricePerHour()
		cuRate, cuFound = p.pricing.ALBPricePerLCU()
		cuMetricName = "LCU"
	} else {
		fixedRate, fixedFound = p.pricing.NLBPricePerHour()
		cuRate, cuFound = p.pricing.NLBPricePerNLCU()
		cuMetricName = "NLCU"
	}

	if !fixedFound || !cuFound {
		return nil, &PricingUnavailableError{
			Service:       "ELB",
			SKU:           strings.ToUpper(lbType),
			BillingDetail: fmt.Sprintf(PricingUnavailableTemplate, strings.ToUpper(lbType), p.region),
		}
	}

	// 4. Calculate Costs
	fixedMonthly := carbon.HoursPerMonth * fixedRate
	cuMonthly := carbon.HoursPerMonth * capacityUnits * cuRate
	totalMonthly := fixedMonthly + cuMonthly

	// 5. Build Billing Detail
	billingDetail := fmt.Sprintf("%s, 730 hrs/month, %.1f %s avg/hr",
		strings.ToUpper(lbType), capacityUnits, cuMetricName)

	p.logger.Debug().
		Str("lb_type", lbType).
		Float64("capacity_units", capacityUnits).
		Str("aws_region", p.region).
		Float64("fixed_rate", fixedRate).
		Float64("cu_rate", cuRate).
		Float64("total_cost", totalMonthly).
		Msg("ELB cost estimated")

	// Track defaults for metadata enrichment
	var dt DefaultsTracker
	if capacityUnits == 0 && !tagFound {
		dt.Add("capacity_units", "0", KindUsageZero)
	}

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  totalMonthly,
		UnitPrice:     fixedRate, // Using fixed hourly as primary unit price
		Currency:      currencyUSD,
		BillingDetail: billingDetail,
		Metadata:      dt.Metadata(),
	}

	// Apply growth hint enrichment
	setGrowthHint(
		p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(),
		"aws:elasticloadbalancing:loadbalancer",
		resp,
	)

	return resp, nil
}

// estimateRDS calculates the projected monthly cost for an RDS instance.
// traceID is passed from the parent handler to ensure consistent trace correlation.
func (p *AWSPublicPlugin) estimateRDS( //nolint:funlen
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	// FR-012: Use resource.GetSku() first, fallback to tags extraction
	instanceType := resource.GetSku()
	if instanceType == "" {
		instanceType = extractAWSSKU(pricingTags(resource))
	}

	tags := pricingTags(resource)
	engine := resolveRDSEngine(tags)
	normalizedEngine := engine.priceList
	engineDefaulted := engine.defaulted

	support, err := parseExtendedSupportRequest(tags)
	if err != nil {
		return nil, p.newErrorWithID(traceID, codes.InvalidArgument, err.Error(),
			pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
	}

	storageType := strings.ToLower(firstTag(tags, rdsTagStorageType, rdsTagStorageTypeLegacy))
	storageDefaulted := false
	if !validRDSStorageTypes[storageType] {
		storageType = defaultRDSStorage
		storageDefaulted = true
	}

	storageSizeGB := defaultRDSSizeGB
	sizeDefaulted := true
	sizeStr := firstTag(tags, rdsTagStorageSize, rdsTagStorageSizeLegacy)
	if size, ok := parsePositiveInt(sizeStr); ok {
		storageSizeGB = size
		sizeDefaulted = false
	} else if sizeStr != "" {
		p.traceLogger(traceID, "GetProjectedCost").Warn().
			Str("field", "rds_storage_size").
			Str("value", sizeStr).
			Msg("invalid RDS storage size, defaulting to 20GB")
	}

	// Multi-AZ affects carbon estimation only
	multiAZ := strings.EqualFold(firstTag(tags, rdsTagMultiAZ, rdsTagMultiAZLegacy), "true")

	// Lookup instance hourly rate
	hourlyRate, found := p.pricing.RDSOnDemandPricePerHour(instanceType, normalizedEngine)
	if !found {
		return nil, &PricingUnavailableError{
			Service:       "RDS",
			SKU:           instanceType,
			BillingDetail: fmt.Sprintf(PricingNotFoundTemplate, "RDS instance type", instanceType),
		}
	}

	// Lookup storage rate
	storageRate, storageFound := p.pricing.RDSStoragePricePerGBMonth(storageType)
	if !storageFound {
		// Storage type not found, use 0 for storage cost
		storageRate = 0
	}

	// Debug log successful lookup
	p.logger.Debug().
		Str("instance_type", instanceType).
		Str("engine", normalizedEngine).
		Str("storage_type", storageType).
		Int("storage_size_gb", storageSizeGB).
		Str("aws_region", p.region).
		Str("pricing_source", "embedded").
		Float64("unit_price", hourlyRate).
		Float64("storage_rate", storageRate).
		Msg("RDS pricing lookup successful")

	// Calculate monthly costs
	instanceCostPerMonth := hourlyRate * carbon.HoursPerMonth
	storageCostPerMonth := storageRate * float64(storageSizeGB)
	totalCostPerMonth := instanceCostPerMonth + storageCostPerMonth

	engineVersion := tags[tagEngineVersion]
	fee := p.rdsExtendedSupportFee(support, engine, instanceType, engineVersion)
	p.logSkippedFee(traceID, skippedFeeLog{
		service:      serviceRDS,
		engine:       engine.input,
		pricedEngine: normalizedEngine,
		version:      engineVersion,
	}, fee)
	var breakdown map[string]float64
	if fee.priced() {
		breakdown = map[string]float64{
			breakdownCompute:         instanceCostPerMonth,
			breakdownStorage:         storageCostPerMonth,
			breakdownExtendedSupport: fee.monthly,
		}
		totalCostPerMonth += fee.monthly
	}

	// Build billing detail message
	var billingDetail string
	defaultNotes := []string{}
	if engineDefaulted {
		defaultNotes = append(defaultNotes, "engine defaulted to MySQL")
	}
	if storageDefaulted {
		defaultNotes = append(defaultNotes, "storage type defaulted")
	}
	if sizeDefaulted {
		defaultNotes = append(defaultNotes, "size defaulted to 20GB")
	}

	if len(defaultNotes) > 0 {
		billingDetail = fmt.Sprintf("RDS %s %s, 730 hrs/month + %dGB %s storage (%s)",
			instanceType, normalizedEngine, storageSizeGB, storageType, strings.Join(defaultNotes, ", "))
	} else {
		billingDetail = fmt.Sprintf("RDS %s %s, 730 hrs/month + %dGB %s storage",
			instanceType, normalizedEngine, storageSizeGB, storageType)
	}
	billingDetail = fee.billingDetail(billingDetail)

	// Track defaults for metadata enrichment
	var dt DefaultsTracker
	if engineDefaulted {
		dt.Add("engine", defaultRDSEngine, KindConfig)
	}
	if storageDefaulted {
		dt.Add("storage_type", defaultRDSStorage, KindConfig)
	}
	if sizeDefaulted {
		dt.Add("storage_size", defaultRDSSizeStr, KindConfig)
	}
	if fee.priced() && support.yearDefaulted {
		dt.Add(tagExtendedSupportYear, string(pricing.ExtendedSupportYears1To2), KindConfig)
	}

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  totalCostPerMonth,
		UnitPrice:     hourlyRate,
		Currency:      currencyUSD,
		BillingDetail: billingDetail,
		Metadata:      dt.Metadata(),
		CostBreakdown: breakdown,
	}

	// Carbon estimation for RDS instance (compute + storage)
	rdsEstimator := carbon.NewRDSEstimator()
	carbonGrams, carbonOK := rdsEstimator.EstimateCarbonGrams(carbon.RDSInstanceConfig{
		InstanceType:  instanceType,
		Region:        resource.GetRegion(),
		MultiAZ:       multiAZ,
		StorageType:   storageType,
		StorageSizeGB: float64(storageSizeGB),
		Utilization:   carbon.DefaultUtilization, // Use CCF default (50%)
		Hours:         HoursPerMonthProd,
	})

	if carbonOK {
		resp.ImpactMetrics = []*pbc.ImpactMetric{
			{
				Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
				Value: carbonGrams,
				Unit:  carbonUnitGCO2e,
			},
		}

		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Str("instance_type", instanceType).
			Int("storage_size_gb", storageSizeGB).
			Bool("multi_az", multiAZ).
			Str("aws_region", resource.GetRegion()).
			Float64("carbon_grams", carbonGrams).
			Msg("RDS carbon estimation successful")
	}

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:rds:instance", resp)

	return resp, nil
}

// estimateASG calculates projected monthly cost for an Auto Scaling Group.
// ASGs have no direct AWS charge; cost is the aggregate of managed EC2 instances:
// cost = EC2 hourly rate × desired_capacity × 730 hours/month.
func (p *AWSPublicPlugin) estimateASG(
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	attrs, dt, err := ExtractASGAttributes(resource)
	if err != nil {
		return nil, err
	}

	hourlyRate, found := p.pricing.EC2OnDemandPricePerHour(attrs.InstanceType, attrs.OS, defaultTenancy)
	if !found {
		return nil, &PricingUnavailableError{
			Service:       "ASG",
			SKU:           attrs.InstanceType,
			BillingDetail: fmt.Sprintf(PricingNotFoundTemplate, "EC2 instance type", attrs.InstanceType),
		}
	}

	monthlyCost := hourlyRate * float64(attrs.DesiredCapacity) * HoursPerMonthProd

	billingDetail := fmt.Sprintf("ASG: %d× %s On-demand %s, 730 hrs/month",
		attrs.DesiredCapacity, attrs.InstanceType, attrs.OS)
	if attrs.InstanceTypeFrom != "" {
		billingDetail += " (" + attrs.InstanceTypeFrom + ")"
	}
	if attrs.DesiredCapacity == 0 {
		billingDetail += " (zero instances)"
	}

	tags := pricingTags(resource)
	if _, hasMixed := tags["mixed_instances_policy"]; hasMixed ||
		newResourceInputs(resource).Present("mixedInstancesPolicy", "mixed_instances_policy") {
		billingDetail += " (mixed instance policies not yet supported, using primary instance type)"
	}

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  monthlyCost,
		UnitPrice:     hourlyRate,
		Currency:      currencyUSD,
		BillingDetail: billingDetail,
		Metadata:      dt.Metadata(),
	}

	asgEstimator := carbon.NewASGEstimator()
	totalCarbon, carbonOK := asgEstimator.EstimateCarbonGrams(carbon.ASGConfig{
		InstanceType:    attrs.InstanceType,
		Region:          resource.GetRegion(),
		DesiredCapacity: attrs.DesiredCapacity,
		Utilization:     carbon.DefaultUtilization,
		Hours:           carbon.HoursPerMonth,
	})
	if carbonOK && totalCarbon > 0 {
		resp.ImpactMetrics = []*pbc.ImpactMetric{
			{
				Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
				Value: totalCarbon,
				Unit:  "gCO2e",
			},
		}
		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Float64("carbon_grams", totalCarbon).
			Int("instance_count", attrs.DesiredCapacity).
			Msg("ASG carbon estimation successful")
	}

	setGrowthHint(
		p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(),
		"aws:autoscaling:autoScalingGroup",
		resp,
	)

	return resp, nil
}

// s3ServiceFromPath routes an aws:s3/ token. Only bucket and bucketv2 are storage.
func s3ServiceFromPath(awsSuffix, original string) (string, bool) {
	s3Path, isS3 := strings.CutPrefix(awsSuffix, "s3/")
	if !isS3 || s3Path == "" {
		return "", false
	}
	if s3Path == "bucket" || strings.HasPrefix(s3Path, "bucket:") ||
		s3Path == "bucketv2" || strings.HasPrefix(s3Path, "bucketv2:") {
		return serviceS3, true
	}
	return original, true
}

// isS3BucketType reports a bucket token without matching bucketPolicy.
func isS3BucketType(resourceTypeLower string) bool {
	if strings.Contains(resourceTypeLower, "s3/bucket:") || strings.HasSuffix(resourceTypeLower, "s3/bucket") {
		return true
	}
	return strings.Contains(resourceTypeLower, "s3/bucketv2:") ||
		strings.HasSuffix(resourceTypeLower, "s3/bucketv2")
}

// detectService maps a provider resource type string to a normalized service identifier.
// The input resourceType is expected to be normalized by normalizeResourceType().
func detectService(resourceType string) string { //nolint:gocognit // one branch per supported service
	// Fast path for canonical forms
	switch resourceType {
	case serviceEC2,
		serviceEBS,
		serviceRDS,
		serviceS3,
		serviceLambda,
		serviceDynamoDB,
		serviceEKS,
		serviceEKSNodeGroup,
		serviceELB,
		serviceNATGW,
		serviceCloudWatch,
		serviceElastiCache,
		serviceEFS,
		serviceEIP:
		return resourceType
	case "elastic_ip", "elastic-ip", "elasticip":
		return serviceEIP
	case serviceASG, "autoscaling":
		return serviceASG
	case serviceEKSFargate:
		return serviceEKSFargate
	case serviceFargate, "ecs", "ecs_service", "ecs-service":
		return serviceFargate
	case serviceALB, serviceNLB:
		return serviceELB
	case "nat_gateway", "nat-gateway", "natgateway":
		return serviceNATGW
	}

	// Zero-cost networking resources (no direct AWS charges)
	// Defined centrally in ZeroCostServices (constants.go)
	if IsZeroCostService(resourceType) {
		return resourceType
	}

	// Fallback for legacy patterns if normalization didn't catch them
	resourceTypeLower := strings.ToLower(resourceType)

	if strings.Contains(resourceTypeLower, "ec2/instance") {
		return serviceEC2
	}
	if strings.Contains(resourceTypeLower, "ebs/volume") || strings.Contains(resourceTypeLower, "ec2/volume") {
		return serviceEBS
	}
	if strings.Contains(resourceTypeLower, "rds/instance") {
		return serviceRDS
	}
	if strings.Contains(resourceTypeLower, "ecs/service") {
		return serviceFargate
	}
	if containsTypeToken(resourceTypeLower, "eks/cluster") {
		return serviceEKS
	}
	if isS3BucketType(resourceTypeLower) {
		return serviceS3
	}
	if strings.Contains(resourceTypeLower, "lambda/function") {
		return serviceLambda
	}
	if strings.Contains(resourceTypeLower, "dynamodb/table") {
		return serviceDynamoDB
	}
	if strings.Contains(resourceTypeLower, "lb/loadbalancer") ||
		strings.Contains(resourceTypeLower, "alb/loadbalancer") ||
		strings.Contains(resourceTypeLower, "nlb/loadbalancer") {
		return serviceELB
	}
	if strings.Contains(resourceTypeLower, "ec2/natgateway") {
		return serviceNATGW
	}
	if strings.Contains(resourceTypeLower, "cloudwatch/loggroup") ||
		strings.Contains(resourceTypeLower, "cloudwatch/logstream") ||
		strings.Contains(resourceTypeLower, "cloudwatch/metricalarm") {
		return serviceCloudWatch
	}
	if strings.Contains(resourceTypeLower, "elasticache/") {
		return serviceElastiCache
	}
	if strings.Contains(resourceTypeLower, "efs/filesystem:") ||
		strings.HasSuffix(resourceTypeLower, "efs/filesystem") {
		return serviceEFS
	}
	if strings.Contains(resourceTypeLower, "iam/") {
		return serviceIAM
	}
	if strings.Contains(resourceTypeLower, "autoscaling/group") {
		return serviceASG
	}

	return resourceType
}

// estimateEKS calculates projected monthly cost for EKS clusters.
// EKS has a simple fixed hourly rate per cluster (standard or extended support).
func (p *AWSPublicPlugin) estimateEKS(
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	// Determine support type from resource SKU or tags
	// SKU = "cluster" (standard) or "cluster-extended" (extended support)
	// OR use tags: tags["support_type"] == "extended" (case-insensitive)
	supportTypeExplicit := resource.GetSku() == "cluster-extended" || resource.GetSku() == "cluster" ||
		(pricingTags(resource) != nil && pricingTags(resource)["support_type"] != "")
	extendedSupport := resource.GetSku() == "cluster-extended" ||
		(pricingTags(resource) != nil && strings.EqualFold(pricingTags(resource)["support_type"], "extended"))

	// Look up EKS pricing based on support type
	hourlyRate, found := p.pricing.EKSClusterPricePerHour(extendedSupport)
	if !found {
		return nil, &PricingUnavailableError{
			Service:       "EKS",
			SKU:           resource.GetSku(),
			BillingDetail: fmt.Sprintf(PricingUnavailableTemplate, "EKS", p.region),
		}
	}

	// Debug log successful lookup
	p.logger.Debug().
		Str("aws_region", p.region).
		Bool("extended_support", extendedSupport).
		Float64("hourly_rate", hourlyRate).
		Msg("EKS pricing lookup successful")

	// Calculate monthly cost (730 hours/month)
	costPerMonth := hourlyRate * carbon.HoursPerMonth

	// Determine support type description
	supportType := "standard support"
	if extendedSupport {
		supportType = "extended support"
	}

	// Track defaults for metadata enrichment
	var dt DefaultsTracker
	if !supportTypeExplicit {
		dt.Add("support_type", "standard", KindConfig)
	}

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth: costPerMonth,
		UnitPrice:    hourlyRate,
		Currency:     currencyUSD,
		BillingDetail: fmt.Sprintf(
			"EKS cluster (%s), 730 hrs/month (control plane only, excludes worker nodes)",
			supportType,
		),
		Metadata: dt.Metadata(),
	}

	// Carbon estimation for EKS (control plane is shared, returns 0)
	eksEstimator := carbon.NewEKSEstimator()
	carbonGrams, _ := eksEstimator.EstimateCarbonGrams(carbon.EKSClusterConfig{
		Region: resource.GetRegion(),
	})

	// EKS control plane carbon is shared infrastructure, so we always include
	// the metric with value 0 and explain in billing detail that worker nodes
	// should be estimated as EC2 instances.
	resp.ImpactMetrics = []*pbc.ImpactMetric{
		{
			Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
			Value: carbonGrams, // 0 for control plane
			Unit:  carbonUnitGCO2e,
		},
	}

	p.logger.Debug().
		Str("aws_region", resource.GetRegion()).
		Float64("carbon_grams", carbonGrams).
		Msg("EKS carbon estimation: control plane is shared infrastructure (0 gCO2e)")

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:eks:cluster", resp)

	return resp, nil
}

// estimateLambda calculates projected monthly cost for Lambda functions.
// Uses request count and GB-seconds from resource tags.
func (p *AWSPublicPlugin) estimateLambda( //nolint:gocognit,funlen
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	// 1. Determine Memory (SKU -> MB)
	memoryMB := 128
	memoryDefaulted := false
	if resource.GetSku() != "" {
		if mem, err := strconv.Atoi(resource.GetSku()); err == nil && mem > 0 {
			memoryMB = mem
		} else {
			memoryDefaulted = true
		}
	} else {
		memoryDefaulted = true
	}

	// 2. Extract Usage Tags (Requests, Duration, Architecture)
	requestsPerMonth := int64(0)
	avgDurationMs := 100
	architecture := archX86 // Default to x86_64 per FR-011
	requestsDefaulted := true
	durationDefaulted := true
	archDefaulted := true

	if pricingTags(resource) != nil {
		if reqStr, ok := pricingTags(resource)["requests_per_month"]; ok {
			if reqs, err := strconv.ParseInt(reqStr, 10, 64); err == nil && reqs >= 0 {
				requestsPerMonth = reqs
				requestsDefaulted = false
			}
		}
		if durStr, ok := pricingTags(resource)["avg_duration_ms"]; ok {
			if dur, err := strconv.Atoi(durStr); err == nil && dur > 0 {
				avgDurationMs = dur
				durationDefaulted = false
			}
		}
		// FR-011: Read architecture from tags
		if archStr, archFound := pricingTags(resource)["arch"]; archFound && archStr != "" {
			architecture = archStr
			archDefaulted = false
		} else if archFull, fullFound := pricingTags(resource)["architecture"]; fullFound && archFull != "" {
			architecture = archFull
			archDefaulted = false
		}
	}

	// 3. Lookup Pricing (with architecture)
	reqPrice, reqFound := p.pricing.LambdaPricePerRequest()
	gbSecPrice, gbSecFound := p.pricing.LambdaPricePerGBSecond(architecture)

	if !reqFound || !gbSecFound {
		return nil, &PricingUnavailableError{
			Service:       "Lambda",
			SKU:           architecture,
			BillingDetail: fmt.Sprintf(PricingUnavailableTemplate, "Lambda", p.region),
		}
	}

	// 4. Calculate Costs
	// Memory (GB) = Memory (MB) / 1024
	memoryGB := float64(memoryMB) / 1024.0
	// Duration (Seconds) = Duration (ms) / 1000
	durationSeconds := float64(avgDurationMs) / 1000.0
	// Total GB-Seconds = Memory (GB) * Duration (Seconds) * Request Count
	totalGBSec := memoryGB * durationSeconds * float64(requestsPerMonth)

	requestCost := float64(requestsPerMonth) * reqPrice
	computeCost := totalGBSec * gbSecPrice
	totalCost := requestCost + computeCost

	// 5. Build Billing Detail
	var notes []string
	if memoryDefaulted {
		notes = append(notes, "memory defaulted")
	}
	if requestsDefaulted {
		notes = append(notes, "requests defaulted")
	}
	if durationDefaulted {
		notes = append(notes, "duration defaulted")
	}
	if archDefaulted {
		notes = append(notes, "arch defaulted to x86_64")
	}

	// Normalize architecture display name for consistent billing details.
	// User input "arm" is normalized to "arm64" to match AWS Lambda's official
	// architecture naming (x86_64, arm64). This ensures billing details are
	// consistent regardless of whether the user specifies "arm" or "arm64".
	archDisplay := archX86
	if strings.ToLower(architecture) == archARM64 || strings.ToLower(architecture) == archARM {
		archDisplay = archARM64
	}

	detail := fmt.Sprintf("Lambda %dMB (%s), %d requests/month, %dms avg duration",
		memoryMB, archDisplay, requestsPerMonth, avgDurationMs)
	if len(notes) > 0 {
		detail += fmt.Sprintf(" (%s)", strings.Join(notes, ", "))
	}
	detail += fmt.Sprintf(", %.0f GB-seconds", totalGBSec)

	p.logger.Debug().
		Int("memory_mb", memoryMB).
		Str("architecture", archDisplay).
		Int64("requests", requestsPerMonth).
		Int("duration_ms", avgDurationMs).
		Float64("gb_seconds", totalGBSec).
		Float64("total_cost", totalCost).
		Msg("Lambda cost estimated")

	// Track defaults for metadata enrichment
	var dt DefaultsTracker
	if memoryDefaulted {
		dt.Add("memory_mb", "128", KindConfig)
	}
	if archDefaulted {
		dt.Add("arch", archX86, KindConfig)
	}
	if durationDefaulted {
		dt.Add("avg_duration_ms", "100", KindConfig)
	}
	if requestsDefaulted {
		dt.Add("requests_per_month", "0", KindUsageZero)
	}

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  totalCost,
		UnitPrice:     gbSecPrice, // Using GB-second price as unit price
		Currency:      currencyUSD,
		BillingDetail: detail,
		Metadata:      dt.Metadata(),
	}

	// Carbon estimation for Lambda function
	lambdaEstimator := carbon.NewLambdaEstimator()
	carbonGrams, carbonOK := lambdaEstimator.EstimateCarbonGrams(carbon.LambdaFunctionConfig{
		MemoryMB:     memoryMB,
		DurationMs:   avgDurationMs,
		Invocations:  requestsPerMonth,
		Architecture: archDisplay,
		Region:       resource.GetRegion(),
	})

	if carbonOK {
		resp.ImpactMetrics = []*pbc.ImpactMetric{
			{
				Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
				Value: carbonGrams,
				Unit:  carbonUnitGCO2e,
			},
		}

		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Int("memory_mb", memoryMB).
			Str("architecture", archDisplay).
			Int64("invocations", requestsPerMonth).
			Str("aws_region", resource.GetRegion()).
			Float64("carbon_grams", carbonGrams).
			Msg("Lambda carbon estimation successful")
	}

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:lambda:function", resp)

	return resp, nil
}

// estimateNATGateway calculates projected monthly cost for VPC NAT Gateways.
// Combines fixed hourly cost and variable data processing cost.
func (p *AWSPublicPlugin) estimateNATGateway(
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	// 1. Lookup Pricing
	pricing, found := p.pricing.NATGatewayPrice()
	if !found {
		return nil, &PricingUnavailableError{
			Service:       "NATGateway",
			SKU:           p.region,
			BillingDetail: fmt.Sprintf(PricingUnavailableTemplate, "NAT Gateway", p.region),
		}
	}

	// 2. Extract and Validate Data Processed Tag
	dataProcessedGB := 0.0
	tagPresent := false
	if pricingTags(resource) != nil {
		if val, ok := pricingTags(resource)["data_processed_gb"]; ok {
			tagPresent = true
			if val == "" {
				return nil, p.newErrorWithID(
					traceID,
					codes.InvalidArgument,
					"tag 'data_processed_gb' is present but empty",
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE,
				)
			}
			parsed, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return nil, p.newErrorWithID(
					traceID,
					codes.InvalidArgument,
					fmt.Sprintf("invalid value for 'data_processed_gb': %q is not a valid number", val),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE,
				)
			}
			if parsed < 0 {
				return nil, p.newErrorWithID(
					traceID,
					codes.InvalidArgument,
					fmt.Sprintf("invalid value for 'data_processed_gb': %.2f cannot be negative", parsed),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE,
				)
			}
			dataProcessedGB = parsed
		}
	}

	// 3. Calculate Costs
	hourlyCost := pricing.HourlyRate * carbon.HoursPerMonth
	processingCost := dataProcessedGB * pricing.DataProcessingRate
	totalCost := hourlyCost + processingCost

	// 4. Build Billing Detail
	detail := fmt.Sprintf("NAT Gateway, %d hrs/month ($%.3f/hr)", int(carbon.HoursPerMonth), pricing.HourlyRate)
	switch {
	case tagPresent && dataProcessedGB > 0:
		detail += fmt.Sprintf(" + %.2f GB data processed ($%.3f/GB)", dataProcessedGB, pricing.DataProcessingRate)
	case tagPresent && dataProcessedGB == 0:
		detail += " (0 GB data processed)"
	default:
		detail += " (data processing cost not included; use 'data_processed_gb' tag to estimate)"
	}

	p.logger.Debug().
		Float64("hourly_rate", pricing.HourlyRate).
		Float64("data_rate", pricing.DataProcessingRate).
		Float64("data_gb", dataProcessedGB).
		Float64("total_cost", totalCost).
		Msg("NAT Gateway cost estimated")

	// Track defaults for metadata enrichment
	var dt DefaultsTracker
	if !tagPresent {
		dt.Add("data_processed_gb", "0", KindUsageZero)
	}

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  totalCost,
		UnitPrice:     pricing.HourlyRate, // Using hourly rate as primary unit price
		Currency:      currencyUSD,
		BillingDetail: detail,
		Metadata:      dt.Metadata(),
	}

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:ec2:nat-gateway", resp)

	return resp, nil
}

// calculateTieredCost calculates the total cost for a quantity using tiered pricing.
// Tiers are processed in order of their upper bounds (already sorted by parsing).
// For each tier, we calculate the portion that falls within that tier's range.
//
// Example for CloudWatch metrics with 50,000 metrics:
//   - Tier 1: First 10,000 @ $0.30 = $3,000
//   - Tier 2: Next 40,000 @ $0.10 = $4,000
//   - Total: $7,000
func calculateTieredCost(quantity float64, tiers []pricing.TierRate) float64 {
	if len(tiers) == 0 || quantity <= 0 {
		return 0
	}

	totalCost := 0.0
	previousUpperBound := 0.0

	for _, tier := range tiers {
		// This check handles the case where we've already processed all the quantity
		// in earlier tiers. This can occur when:
		// 1. The quantity falls entirely within the first tier (quantity < tier1.UpTo)
		// 2. We've iterated past the tier containing the quantity
		// Without this guard, we'd incorrectly add $0 for subsequent tiers (since
		// tierQuantity would be 0 or negative after clamping).
		if quantity <= previousUpperBound {
			// Already processed all quantity
			break
		}

		// Calculate quantity in this tier
		tierLowerBound := previousUpperBound
		tierUpperBound := tier.UpTo
		if tierUpperBound > quantity {
			tierUpperBound = quantity
		}

		tierQuantity := tierUpperBound - tierLowerBound
		if tierQuantity > 0 {
			totalCost += tierQuantity * tier.Rate
		}

		previousUpperBound = tier.UpTo
	}

	return totalCost
}

const (
	detailGWLBUnsupported  = "Gateway Load Balancer (GWLB) pricing is not supported"
	detailAlarmUnsupported = "CloudWatch alarm pricing is not supported"
)

// isCloudWatchAlarm reports Pulumi and Terraform metric-alarm types.
// Log groups stay on the logs estimator. The normalized service name is
// "cloudwatch" for both, so this checks the original resource type.
func isCloudWatchAlarm(resourceType string) bool {
	rt := strings.ToLower(resourceType)
	return strings.Contains(rt, "metricalarm") ||
		strings.Contains(rt, "metric_alarm") ||
		strings.Contains(rt, "metric-alarm")
}

// estimateCloudWatch calculates projected monthly cost for CloudWatch resources.
// Supports log ingestion, log storage, and custom metrics.
//
// SKU values:
//   - "logs" or empty: Logs only (ingestion + storage)
//   - "metrics": Custom metrics only
//   - "combined": Both logs and metrics
//
// Tags:
//   - log_ingestion_gb: GB of logs ingested per month
//   - log_storage_gb: GB of logs stored
//   - custom_metrics: Number of custom metrics
func (p *AWSPublicPlugin) estimateCloudWatch( //nolint:gocognit,gocyclo,cyclop,funlen // complexity from defaults tracking
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	if isCloudWatchAlarm(resource.GetResourceType()) {
		return &pbc.GetProjectedCostResponse{
			CostPerMonth:  0,
			UnitPrice:     0,
			Currency:      currencyUSD,
			BillingDetail: detailAlarmUnsupported,
		}, nil
	}

	var dt DefaultsTracker

	skuDefaulted := resource.GetSku() == ""
	sku := strings.ToLower(resource.GetSku())
	if sku == "" {
		sku = skuLogs // Default to logs estimation
	}

	// Extract tag values with safe defaults
	logIngestionGB := 0.0
	logStorageGB := 0.0
	customMetrics := 0.0
	logIngestionTagPresent := false
	logStorageTagPresent := false
	customMetricsTagPresent := false

	if pricingTags(resource) != nil {
		// Parse log_ingestion_gb
		if val, ok := pricingTags(resource)["log_ingestion_gb"]; ok && val != "" {
			logIngestionTagPresent = true
			parsed, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return nil, p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("invalid value for 'log_ingestion_gb': %q is not a valid number", val),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
			}
			if parsed < 0 {
				return nil, p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("invalid value for 'log_ingestion_gb': %.2f cannot be negative", parsed),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
			}
			logIngestionGB = parsed
		}

		// Parse log_storage_gb
		if val, ok := pricingTags(resource)["log_storage_gb"]; ok && val != "" {
			logStorageTagPresent = true
			parsed, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return nil, p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("invalid value for 'log_storage_gb': %q is not a valid number", val),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
			}
			if parsed < 0 {
				return nil, p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("invalid value for 'log_storage_gb': %.2f cannot be negative", parsed),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
			}
			logStorageGB = parsed
		}

		// Parse custom_metrics
		if val, ok := pricingTags(resource)["custom_metrics"]; ok && val != "" {
			customMetricsTagPresent = true
			parsed, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return nil, p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("invalid value for 'custom_metrics': %q is not a valid number", val),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
			}
			if parsed < 0 || parsed > 1e6 {
				return nil, p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("invalid value for 'custom_metrics': %g must be between 0 and 1000000", parsed),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
			}
			customMetrics = parsed
		}
	}

	// Calculate costs based on SKU. lookedUp is true only after an embedded
	// rate is read. A zero total is not that signal.
	var totalCost float64
	var details []string
	lookedUp := false

	// Logs cost calculation
	if sku == skuLogs || sku == skuCombined {
		ingestionCost := 0.0
		storageCost := 0.0

		// Log ingestion (tiered pricing)
		if logIngestionGB > 0 {
			tiers, found := p.pricing.CloudWatchLogsIngestionTiers()
			if found {
				lookedUp = true
				ingestionCost = calculateTieredCost(logIngestionGB, tiers)
				details = append(details, fmt.Sprintf("%.2f GB logs ingested ($%.2f)", logIngestionGB, ingestionCost))
			} else {
				details = append(
					details,
					fmt.Sprintf(PricingUnavailableTemplate, "CloudWatch Logs ingestion", p.region),
				)
			}
		}

		// Log storage (flat rate)
		if logStorageGB > 0 {
			storageRate, found := p.pricing.CloudWatchLogsStoragePrice()
			if found {
				lookedUp = true
				storageCost = logStorageGB * storageRate
				details = append(
					details,
					fmt.Sprintf("%.2f GB logs stored @ $%.4f/GB-mo ($%.2f)", logStorageGB, storageRate, storageCost),
				)
			} else {
				details = append(details, fmt.Sprintf(PricingUnavailableTemplate, "CloudWatch Logs storage", p.region))
			}
		}

		totalCost += ingestionCost + storageCost
	}

	// Metrics cost calculation
	if sku == skuMetrics || sku == skuCombined {
		metricsCost := 0.0

		if customMetrics > 0 {
			tiers, found := p.pricing.CloudWatchMetricsTiers()
			if found {
				lookedUp = true
				metricsCost = calculateTieredCost(customMetrics, tiers)
				details = append(details, fmt.Sprintf("%.0f custom metrics ($%.2f)", customMetrics, metricsCost))
			} else {
				details = append(details, fmt.Sprintf(PricingUnavailableTemplate, "CloudWatch Metrics", p.region))
			}
		}

		totalCost += metricsCost
	}

	// Build billing detail
	var billingDetail string
	if len(details) > 0 {
		billingDetail = "CloudWatch: " + strings.Join(details, ", ")
	} else {
		// No usage provided
		billingDetail = "CloudWatch: No usage specified (use tags: log_ingestion_gb, log_storage_gb, custom_metrics)"
	}

	p.logger.Debug().
		Str("sku", sku).
		Float64("log_ingestion_gb", logIngestionGB).
		Float64("log_storage_gb", logStorageGB).
		Float64("custom_metrics", customMetrics).
		Float64("total_cost", totalCost).
		Msg("CloudWatch cost estimated")

	// Track defaults for metadata enrichment
	if skuDefaulted {
		dt.Add("sku", skuLogs, KindConfig)
	}
	if (sku == skuLogs || sku == skuCombined) && !logIngestionTagPresent {
		dt.Add("log_ingestion_gb", "0", KindUsageZero)
	}
	if (sku == skuLogs || sku == skuCombined) && !logStorageTagPresent {
		dt.Add("log_storage_gb", "0", KindUsageZero)
	}
	if (sku == skuMetrics || sku == skuCombined) && !customMetricsTagPresent {
		dt.Add("custom_metrics", "0", KindUsageZero)
	}

	meta := dt.Metadata()
	if meta == nil {
		meta = map[string]string{}
	}
	meta[metadataKeyEmbeddedLookup] = ""
	if lookedUp {
		meta[metadataKeyEmbeddedLookup] = embeddedLookupOK
	}
	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  totalCost,
		UnitPrice:     0, // No single unit price for CloudWatch (multi-component)
		Currency:      currencyUSD,
		BillingDetail: billingDetail,
		Metadata:      meta,
	}

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:cloudwatch:metric", resp)

	return resp, nil
}

// estimateElastiCache calculates projected monthly cost for ElastiCache clusters.
//
// ElastiCache pricing is based on:
//   - Node type (e.g., cache.m5.large, cache.t3.micro)
//   - Cache engine (Redis, Memcached, Valkey)
//   - Number of nodes (default: 1)
//
// Cost formula: hourly_rate × num_nodes × 730 hours/month
//
// Required fields:
//   - resource SKU: The cache node type (e.g., "cache.m5.large")
//
// Optional tags:
//   - "engine": Cache engine - "redis" (default), "memcached", or "valkey" (open-source Redis fork)
//   - "num_nodes" or "num_cache_nodes": Number of cache nodes (default: 1)
func (p *AWSPublicPlugin) estimateElastiCache( //nolint:gocognit,funlen
	traceID string,
	resource *pbc.ResourceDescriptor,
) (*pbc.GetProjectedCostResponse, error) {
	// Extract node type from SKU
	nodeType := resource.GetSku()
	if nodeType == "" {
		// Try extracting from tags using extractAWSSKU pattern
		nodeType = extractAWSSKU(pricingTags(resource))
	}
	if nodeType == "" {
		return nil, p.newErrorWithID(traceID, codes.InvalidArgument,
			"ElastiCache node type not specified: use 'sku' field or 'instanceType' tag",
			pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
	}

	// Extract engine (default: redis)
	engine := "redis"
	engineDefaulted := true
	if pricingTags(resource) != nil {
		if val, ok := pricingTags(resource)["engine"]; ok && val != "" {
			engine = strings.ToLower(val)
			engineDefaulted = false
		}
	}

	support, supportErr := parseExtendedSupportRequest(pricingTags(resource))
	if supportErr != nil {
		return nil, p.newErrorWithID(traceID, codes.InvalidArgument, supportErr.Error(),
			pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
	}

	// Extract number of nodes (default: 1)
	numNodes := 1
	nodesDefaulted := true
	if pricingTags(resource) != nil {
		// Try num_nodes first, then num_cache_nodes
		nodeCountStr := ""
		if val, nodeFound := pricingTags(resource)["num_nodes"]; nodeFound && val != "" {
			nodeCountStr = val
		} else if cacheVal, cacheFound := pricingTags(resource)["num_cache_nodes"]; cacheFound && cacheVal != "" {
			nodeCountStr = cacheVal
		}
		if nodeCountStr != "" {
			nodesDefaulted = false
			parsed, err := strconv.Atoi(nodeCountStr)
			if err != nil {
				return nil, p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("invalid value for node count: %q is not a valid integer", nodeCountStr),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
			}
			if parsed < 1 || parsed > 1000 {
				return nil, p.newErrorWithID(traceID, codes.InvalidArgument,
					fmt.Sprintf("invalid value for node count: %d must be between 1 and 1000", parsed),
					pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
			}
			numNodes = parsed
		}
	}

	// Look up hourly rate from pricing client
	hourlyRate, found := p.pricing.ElastiCacheOnDemandPricePerHour(nodeType, engine)
	if !found {
		return nil, &PricingUnavailableError{
			Service:       "ElastiCache",
			SKU:           nodeType,
			BillingDetail: fmt.Sprintf(PricingNotFoundTemplate, fmt.Sprintf("ElastiCache %s node", engine), nodeType),
		}
	}

	// Calculate monthly cost: hourly_rate × num_nodes × hours_per_month
	computeCost := hourlyRate * float64(numNodes) * carbon.HoursPerMonth
	monthlyCost := computeCost

	fee := p.elastiCacheExtendedSupportFee(support, nodeType, engine, numNodes)
	p.logSkippedFee(traceID, skippedFeeLog{
		service:      serviceElastiCache,
		engine:       engine,
		pricedEngine: displayCacheEngine(engine),
		version:      "",
	}, fee)
	var breakdown map[string]float64
	if fee.priced() {
		breakdown = map[string]float64{
			breakdownCompute:         computeCost,
			breakdownExtendedSupport: fee.monthly,
		}
		monthlyCost += fee.monthly
	}

	// Build billing detail
	var billingDetail string
	if numNodes == 1 {
		billingDetail = fmt.Sprintf("ElastiCache %s (%s), 1 node, 730 hrs/month", nodeType, engine)
	} else {
		billingDetail = fmt.Sprintf("ElastiCache %s (%s), %d nodes, 730 hrs/month", nodeType, engine, numNodes)
	}
	billingDetail = fee.billingDetail(billingDetail)

	p.logger.Debug().
		Str("node_type", nodeType).
		Str("engine", engine).
		Int("num_nodes", numNodes).
		Float64("hourly_rate", hourlyRate).
		Float64("monthly_cost", monthlyCost).
		Msg("ElastiCache cost estimated")

	// Track defaults for metadata enrichment
	var dt DefaultsTracker
	if engineDefaulted {
		dt.Add("engine", "redis", KindConfig)
	}
	if nodesDefaulted {
		dt.Add("num_nodes", "1", KindConfig)
	}
	if fee.priced() && support.yearDefaulted {
		dt.Add(tagExtendedSupportYear, string(pricing.ExtendedSupportYears1To2), KindConfig)
	}

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  monthlyCost,
		UnitPrice:     hourlyRate,
		Currency:      currencyUSD,
		BillingDetail: billingDetail,
		Metadata:      dt.Metadata(),
		CostBreakdown: breakdown,
	}

	// Carbon estimation for ElastiCache cluster
	elasticacheEstimator := carbon.NewElastiCacheEstimator()
	carbonGrams, carbonOK := elasticacheEstimator.EstimateCarbonGrams(carbon.ElastiCacheConfig{
		NodeType:    nodeType,
		Engine:      engine,
		Nodes:       numNodes,
		Region:      resource.GetRegion(),
		Utilization: carbon.DefaultUtilization, // Use CCF default (50%)
		Hours:       carbon.HoursPerMonth,
	})

	if carbonOK {
		resp.ImpactMetrics = []*pbc.ImpactMetric{
			{
				Kind:  pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT,
				Value: carbonGrams,
				Unit:  carbonUnitGCO2e,
			},
		}

		p.traceLogger(traceID, "GetProjectedCost").Debug().
			Str("node_type", nodeType).
			Int("num_nodes", numNodes).
			Str("aws_region", resource.GetRegion()).
			Float64("carbon_grams", carbonGrams).
			Msg("ElastiCache carbon estimation successful")
	}

	// Apply growth hint enrichment
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), "aws:elasticache:cluster", resp)

	return resp, nil
}

// zeroCostResourceDescriptions provides billing detail messages for resources with no direct AWS charges.
var zeroCostResourceDescriptions = map[string]string{
	serviceVPC:           "VPC has no direct hourly or monthly charge. Costs may apply for associated resources (NAT Gateway, VPN, etc.)",
	serviceSecurityGroup: "Security Groups have no direct charge. They are a free networking feature.",
	serviceSubnet:        "Subnets have no direct charge. Costs may apply for data transfer between AZs.",
	serviceIAM:           "IAM resources (users, roles, policies) have no direct charge. They are a free AWS feature.",
	serviceLaunchTmpl:    "Launch Templates are configuration-only resources with no direct charge. Costs apply to instances launched from them.",
	serviceLaunchConfig:  "Launch Configurations are configuration-only resources with no direct charge. Costs apply to instances launched from them.",
	serviceECSTaskDef:    "ECS task definitions are configuration-only resources with no direct charge. Costs apply to the services that run them.",
	serviceECSCluster:    "ECS clusters have no direct charge. Costs apply to the tasks and instances that run in them.",

	serviceEFSMountTarget: "EFS mount targets have no direct charge. Costs apply to the file system storage and throughput.",
	serviceEFSAccessPoint: "EFS access points have no direct charge. Costs apply to the file system storage and throughput.",

	serviceInternetGateway: "Internet Gateways have no direct charge. Data transfer and public IPv4 addresses are billed separately.",
	serviceRouteTable:      "Route Tables have no direct charge. They are a free networking feature.",
	serviceRouteTableAssoc: "Route Table associations have no direct charge. They are a free networking feature.",
	serviceRoute:           "Routes have no direct charge. They are a free networking feature.",
	serviceAddressAssoc:    "Elastic IP associations have no direct charge. The address itself is billed by the hour.",

	serviceEKSAddon:                   "EKS add-ons have no EKS charge. They run on the cluster's nodes, which are billed separately. AWS Marketplace add-on fees are not included.",
	serviceEKSAccessEntry:             "EKS access entries have no direct charge.",
	serviceEKSAccessPolicyAssociation: "EKS access policy associations have no direct charge.",
	serviceEKSPodIdentityAssociation:  "EKS Pod Identity associations have no direct charge.",
	serviceEKSIdentityProviderConfig:  "EKS identity provider configs have no direct charge.",
	serviceEKSFargateProfile:          "Fargate profiles have no charge. Fargate bills each pod's vCPU and memory.",
}

// estimateZeroCostResource returns a $0 cost estimate for AWS resources that have no direct charges.
// These include VPC, Security Groups, and Subnets - fundamental networking resources that are
// free to create but may have associated costs from other resources.
func (p *AWSPublicPlugin) estimateZeroCostResource(
	traceID string,
	resource *pbc.ResourceDescriptor,
	serviceType string,
) *pbc.GetProjectedCostResponse {
	description, ok := zeroCostResourceDescriptions[serviceType]
	if !ok {
		description = fmt.Sprintf("%s has no direct AWS charge", serviceType)
	}

	p.logger.Debug().
		Str(pluginsdk.FieldTraceID, traceID).
		Str("service_type", serviceType).
		Str("original_resource_type", resource.GetResourceType()).
		Msg("Zero-cost resource estimated")

	resp := &pbc.GetProjectedCostResponse{
		CostPerMonth:  0,
		UnitPrice:     0,
		Currency:      currencyUSD,
		BillingDetail: description,
	}

	// Apply growth hint enrichment (static for networking resources)
	setGrowthHint(p.logger.With().Str(pluginsdk.FieldTraceID, traceID).Logger(), resource.GetResourceType(), resp)

	return resp
}

// containsTypeToken reports whether token appears in s as a complete type
// path segment: it must end at the Pulumi type separator ":" or at the end of
// the string, so "eks/cluster" does not match "eks/clusterPolicy".
func containsTypeToken(s, token string) bool {
	for offset := 0; ; {
		i := strings.Index(s[offset:], token)
		if i < 0 {
			return false
		}
		end := offset + i + len(token)
		if end == len(s) || s[end] == ':' {
			return true
		}
		offset += i + 1
	}
}
