package plugin

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/internal/carbon"
)

// EstimateCost returns an estimated monthly cost for a resource based on its
// type and configuration attributes. This is the preferred method for pre-deployment
// cost estimation as it works with Pulumi resource types directly.
func (p *AWSPublicPlugin) EstimateCost(
	ctx context.Context,
	req *pbc.EstimateCostRequest,
) (*pbc.EstimateCostResponse, error) {
	start := time.Now()
	traceID := p.getTraceID(ctx)

	if req == nil {
		err := p.newErrorWithID(
			traceID,
			codes.InvalidArgument,
			"missing request",
			pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE,
		)
		p.logErrorWithID(traceID, "EstimateCost", err, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
		return nil, err
	}

	if req.GetResourceType() == "" {
		err := p.newErrorWithID(
			traceID,
			codes.InvalidArgument,
			"missing resource_type",
			pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE,
		)
		p.logErrorWithID(traceID, "EstimateCost", err, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
		return nil, err
	}

	// Parse Pulumi resource type (e.g., "aws:ec2/instance:Instance")
	resourceInfo, err := parsePulumiResourceType(req.GetResourceType())
	if err != nil {
		statusErr := p.newErrorWithID(
			traceID,
			codes.InvalidArgument,
			fmt.Sprintf("invalid resource_type format: %v", err),
			pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE,
		)
		p.logErrorWithID(traceID, "EstimateCost", statusErr, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
		return nil, statusErr
	}

	// Only support AWS resources
	if resourceInfo.provider != providerAWS {
		return &pbc.EstimateCostResponse{
			Currency:    currencyUSD,
			CostMonthly: 0,
		}, nil
	}

	// Extract attributes through the same lookup the projected-cost path uses.
	in := newAttributeInputs(req.GetAttributes())

	// Get region from attributes or use plugin's region
	region := p.region
	if regionVal, ok := in.String("region"); ok && regionVal != "" {
		region = regionVal
	} else if availZone, azFound := in.String("availabilityZone"); azFound && availZone != "" {
		// Extract region from AZ (e.g., "us-east-1a" -> "us-east-1")
		if len(availZone) > 1 {
			region = availZone[:len(availZone)-1]
		}
	}

	// Check region match
	if region != p.region {
		// Return $0 for wrong region (let the correct plugin handle it)
		return &pbc.EstimateCostResponse{
			Currency:    currencyUSD,
			CostMonthly: 0,
		}, nil
	}

	response := &pbc.EstimateCostResponse{Currency: currencyUSD}

	switch resourceInfo.module {
	case serviceEC2:
		response.CostMonthly = p.estimateEC2FromAttrs(traceID, resourceInfo.resource, in)
	case serviceEBS:
		response.CostMonthly = p.estimateEBSFromAttrs(traceID, resourceInfo.resource, in)
	default:
		if supportErr := p.estimateSupportLifecycle(ctx, req, region, response); supportErr != nil {
			return nil, supportErr
		}
	}

	p.traceLogger(traceID, "EstimateCost").Info().
		Str("pulumi_type", req.GetResourceType()).
		Str("aws_region", region).
		Float64(pluginsdk.FieldCostMonthly, response.GetCostMonthly()).
		Int64(pluginsdk.FieldDurationMs, time.Since(start).Milliseconds()).
		Msg("cost estimated")

	return response, nil
}

// estimateSupportLifecycle uses the projected-cost path for versioned resources
// with lifecycle pricing. EstimateCost's older unsupported cases return zero.
func (p *AWSPublicPlugin) estimateSupportLifecycle(
	ctx context.Context, req *pbc.EstimateCostRequest, region string, response *pbc.EstimateCostResponse,
) error {
	resourceType := req.GetResourceType()
	service := detectService(normalizeResourceType(resourceType))
	switch service {
	case serviceRDS, serviceElastiCache, serviceEKS:
	default:
		return nil
	}
	resource := &pbc.ResourceDescriptor{
		Provider: providerAWS, ResourceType: resourceType, Region: region, Attributes: req.GetAttributes(),
	}
	tags := pricingTags(resource)
	if strings.TrimSpace(tags[tagEngineVersion]) == "" {
		return nil
	}

	if service == serviceRDS {
		resource.Sku = extractAWSSKU(tags)
		if resource.GetSku() == "" && !lifecycleSKUOptional(service, resource) {
			return nil
		}
	}
	projection, err := p.GetProjectedCost(ctx, &pbc.GetProjectedCostRequest{Resource: resource})
	if err != nil {
		return err
	}
	response.Currency = projection.GetCurrency()
	response.CostMonthly = projection.GetCostPerMonth()
	response.SupportLifecycle = projection.GetSupportLifecycle()
	return nil
}

// resourceTypeInfo holds parsed Pulumi resource type information.
type resourceTypeInfo struct {
	provider string // e.g., "aws"
	module   string // e.g., "ec2"
	resource string // e.g., "Instance"
}

// parsePulumiResourceType parses a Pulumi resource type string.
// Format: "provider:module/resource:Type" (e.g., "aws:ec2/instance:Instance").
func parsePulumiResourceType(resourceType string) (*resourceTypeInfo, error) {
	// Split by first ":"
	provider, rest, found := strings.Cut(resourceType, ":")
	if !found {
		return nil, errors.New("invalid format: expected 'provider:module/resource:Type'")
	}

	// Split rest by "/" and ":"
	moduleName, resourceAndType, found := strings.Cut(rest, "/")
	if !found {
		return nil, errors.New("invalid format: expected module/resource:Type")
	}

	// Split resource:Type
	_, typeName, found := strings.Cut(resourceAndType, ":")
	if !found {
		return nil, errors.New("invalid format: expected resource:Type")
	}

	return &resourceTypeInfo{
		provider: provider,
		module:   moduleName,
		resource: typeName,
	}, nil
}

// getStringAttr extracts a string attribute from a protobuf Struct.
func getStringAttr(attrs *structpb.Struct, key string) (string, bool) {
	if attrs == nil || attrs.GetFields() == nil {
		return "", false
	}
	if val, ok := attrs.GetFields()[key]; ok {
		if strVal := val.GetStringValue(); strVal != "" {
			return strVal, true
		}
	}
	return "", false
}

// getNumberAttr extracts a numeric value from a protobuf Struct by key.
//
// It accepts both protobuf NumberValue and StringValue that can be parsed as numbers.
// Explicit zero values are treated as valid (returns 0, true).
//
// Returns (value, true) if the key exists with a valid number (including zero).
// Returns (0, false) if the key is missing or cannot be parsed as a number.
func getNumberAttr(attrs *structpb.Struct, key string) (float64, bool) {
	if attrs == nil || attrs.GetFields() == nil {
		return 0, false
	}
	if val, ok := attrs.GetFields()[key]; ok {
		// Check if this is a number value (including zero)
		switch v := val.GetKind().(type) {
		case *structpb.Value_NumberValue:
			return v.NumberValue, true
		case *structpb.Value_StringValue:
			// Also try string conversion for string representations of numbers
			if num, err := strconv.ParseFloat(v.StringValue, 64); err == nil {
				return num, true
			}
		}
	}
	return 0, false
}

// estimateEC2FromAttrs calculates EC2 cost from Pulumi attributes.
func (p *AWSPublicPlugin) estimateEC2FromAttrs(traceID, resourceName string, in resourceInputs) float64 {
	// Only handle Instance resources
	if resourceName != "Instance" {
		return 0
	}

	// Get instance type from attributes
	instanceType, ok := in.String("instanceType")
	if !ok || instanceType == "" {
		p.traceLogger(traceID, "EstimateCost").Debug().
			Msg("EC2 instance missing instanceType attribute")
		return 0
	}

	// Extract OS and tenancy using shared helper (FR-001, FR-003)
	ec2Attrs := ExtractEC2AttributesFromStruct(in.attrs)

	hourlyRate, found := p.pricing.EC2OnDemandPricePerHour(instanceType, ec2Attrs.OS, ec2Attrs.Tenancy)
	if !found {
		p.traceLogger(traceID, "EstimateCost").Debug().
			Str("instance_type", instanceType).
			Msg("EC2 instance type not found in pricing data")
		return 0
	}

	costMonthly := hourlyRate * carbon.HoursPerMonth

	// Add root EBS volume cost when rootBlockDevice attribute is present
	rootVol := ExtractRootVolumeFromStruct(in.attrs, *p.traceLogger(traceID, "EstimateCost"))
	if rootVol.Present {
		if ebsRate, ebsFound := p.pricing.EBSPricePerGBMonth(rootVol.VolumeType); ebsFound {
			costMonthly += ebsRate * float64(rootVol.SizeGB)
		}
	}

	return costMonthly
}

// estimateEBSFromAttrs calculates EBS cost from Pulumi attributes.
func (p *AWSPublicPlugin) estimateEBSFromAttrs(traceID, resourceName string, in resourceInputs) float64 {
	// Handle Volume resources
	if resourceName != "Volume" {
		return 0
	}

	// Get volume type from attributes (default to gp2)
	volumeType, ok := in.String("type", "volumeType")
	if !ok || volumeType == "" {
		volumeType = defaultRootVolumeType
	}

	// Get size from attributes (default to 8 GB)
	sizeGB := float64(defaultEBSGB)
	if size, sizeFound := in.Float("size", "volumeSize", "volume_size"); sizeFound && size > 0 {
		sizeGB = size
	}

	ratePerGBMonth, found := p.pricing.EBSPricePerGBMonth(volumeType)
	if !found {
		p.traceLogger(traceID, "EstimateCost").Debug().
			Str("volume_type", volumeType).
			Msg("EBS volume type not found in pricing data")
		return 0
	}

	return ratePerGBMonth * sizeGB
}
