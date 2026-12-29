package pricing

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goccy/go-json"
	"github.com/rs/zerolog"
)

// currencyUSD is the currency code for all AWS public pricing data.
const currencyUSD = "USD"

// Pricing unit constants from AWS Price List API.
const (
	unitGBMonth     = "GB-Mo"
	unitGBMonthLong = "GB-month"
	unitHours       = "Hrs"
)

// locationTypeAWSRegion is the Price List locationType of in-region products,
// as opposed to "AWS Outposts", Local Zones, and Wavelength Zones.
const locationTypeAWSRegion = "AWS Region"

// EC2 product family identifiers from AWS Price List API.
const (
	productFamilyComputeInstance          = "Compute Instance"
	productFamilyComputeInstanceBareMetal = "Compute Instance (bare metal)"
	productFamilyNATGateway               = "NAT Gateway"
)

// isHourlyUnit reports whether the AWS pricing unit represents an hourly rate.
// AWS pricing data may use "hour", "hours", or "hrs" with varying capitalization.
func isHourlyUnit(unit string) bool {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "hour", "hours", "hrs":
		return true
	default:
		return false
	}
}

// isGBMonthUnit reports whether the AWS pricing unit is a per-GB-month rate.
// The AmazonEC2 offer lists io2 and io2a storage in "GB-month" and every other
// EBS volume type in "GB-Mo". Other spellings ("GB-Month" for DynamoDB backup,
// "GB-months" for ElastiCache Serverless) belong to data the plugin does not
// price through this check and are rejected.
func isGBMonthUnit(unit string) bool {
	return unit == unitGBMonth || unit == unitGBMonthLong
}

// elasticacheEngineNormalization maps user-input engine names (lowercase)
// to AWS canonical engine names used in pricing data.
// ElastiCache supports three engines: Redis, Memcached, and Valkey.
var elasticacheEngineNormalization = map[string]string{
	"redis":     "Redis",
	"memcached": "Memcached",
	"valkey":    "Valkey",
}

// PricingClient provides pricing data lookups.
type PricingClient interface {
	// Region returns the AWS region for this pricing data.
	Region() string

	// Currency returns the currency code (always "USD" for v1).
	Currency() string

	// EC2OnDemandPricePerHour returns hourly rate for an EC2 instance.
	// Returns (price, true) if found, (0, false) if not found.
	EC2OnDemandPricePerHour(instanceType, os, tenancy string) (float64, bool)

	// EBSPricePerGBMonth returns monthly rate per GB for an EBS volume.
	// Returns (price, true) if found, (0, false) if not found.
	EBSPricePerGBMonth(volumeType string) (float64, bool)

	// S3PricePerGBMonth returns monthly rate per GB for S3 storage.
	// Returns (price, true) if found, (0, false) if not found.
	S3PricePerGBMonth(storageClass string) (float64, bool)

	// RDSInstancePrice returns the rate of the RDS instance variant that
	// matches q: the instance class, the Price List engine (e.g. "MySQL",
	// "SQL Server"), the deployment option, and optional edition and license
	// model filters. A missing Multi-AZ row is never replaced by Single-AZ. With no
	// filters the default preference applies: License included, then
	// Marketplace, then no license, then bring-your-own; Standard editions
	// first. Returns (rate, true) if found, (zero, false) if not.
	RDSInstancePrice(q RDSInstanceQuery) (RDSInstanceRate, bool)

	// RDSStoragePricePerGBMonth returns monthly rate per GB for RDS storage.
	// volumeType: e.g., "gp2", "gp3", "io1"
	// multiAZ: true for the Multi-AZ rate, false for Single-AZ
	// Returns (price, true) if found, (0, false) if not found.
	RDSStoragePricePerGBMonth(volumeType string, multiAZ bool) (float64, bool)

	// EKSClusterPricePerHour returns hourly rate for EKS cluster control plane.
	// extendedSupport: true for extended support pricing, false for standard support.
	// Returns (price, true) if found, (0, false) if not found.
	EKSClusterPricePerHour(extendedSupport bool) (float64, bool)

	// LambdaPricePerRequest returns the cost per request (same for all architectures)
	// Returns (price, true) if found, (0, false) if not found.
	LambdaPricePerRequest() (float64, bool)

	// LambdaPricePerGBSecond returns the cost per GB-second of compute duration.
	// arch: "x86_64" or "arm64" (defaults to x86_64 if unrecognized)
	// Returns (price, true) if found, (0, false) if not found.
	LambdaPricePerGBSecond(arch string) (float64, bool)

	// DynamoDBOnDemandReadPrice returns the cost per read request unit.
	// Returns (price, true) if found, (0, false) if not found.
	DynamoDBOnDemandReadPrice() (float64, bool)

	// DynamoDBOnDemandWritePrice returns the cost per write request unit.
	// Returns (price, true) if found, (0, false) if not found.
	DynamoDBOnDemandWritePrice() (float64, bool)

	// DynamoDBStoragePricePerGBMonth returns the monthly rate per GB for table storage.
	// Returns (price, true) if found, (0, false) if not found.
	DynamoDBStoragePricePerGBMonth() (float64, bool)

	// DynamoDBProvisionedRCUPrice returns the cost per RCU-hour.
	// Returns (price, true) if found, (0, false) if not found.
	DynamoDBProvisionedRCUPrice() (float64, bool)

	// DynamoDBProvisionedWCUPrice returns the cost per WCU-hour.
	// Returns (price, true) if found, (0, false) if not found.
	DynamoDBProvisionedWCUPrice() (float64, bool)

	// ALBPricePerHour returns the fixed hourly rate for an Application Load Balancer.
	// Returns (price, true) if found, (0, false) if not found.
	ALBPricePerHour() (float64, bool)

	// ALBPricePerLCU returns the cost per LCU-hour for an Application Load Balancer.
	// Returns (price, true) if found, (0, false) if not found.
	ALBPricePerLCU() (float64, bool)

	// NLBPricePerHour returns the fixed hourly rate for a Network Load Balancer.
	// Returns (price, true) if found, (0, false) if not found.
	NLBPricePerHour() (float64, bool)

	// NLBPricePerNLCU returns the cost per NLCU-hour for a Network Load Balancer.
	// Returns (price, true) if found, (0, false) if not found.
	NLBPricePerNLCU() (float64, bool)

	// NATGatewayPrice returns the pricing for a NAT Gateway (hourly and data processing).
	// Returns (price, true) if found, (nil, false) if not found.
	NATGatewayPrice() (*NATGatewayPrice, bool)

	// PublicIPv4Price returns the hourly rates for a public IPv4 address, which is how an
	// Elastic IP is billed. Returns (price, true) if found, (nil, false) if not found.
	PublicIPv4Price() (*PublicIPv4Price, bool)

	// CloudWatchLogsIngestionTiers returns the tiered pricing for CloudWatch log ingestion.
	// Returns (tiers, true) if found, (nil, false) if not found.
	CloudWatchLogsIngestionTiers() ([]TierRate, bool)

	// CloudWatchLogsStoragePrice returns the per-GB-month rate for CloudWatch log storage.
	// Returns (price, true) if found, (0, false) if not found.
	CloudWatchLogsStoragePrice() (float64, bool)

	// CloudWatchMetricsTiers returns the tiered pricing for CloudWatch custom metrics.
	// Returns (tiers, true) if found, (nil, false) if not found.
	CloudWatchMetricsTiers() ([]TierRate, bool)

	// ElastiCacheOnDemandPricePerHour returns the hourly rate for an ElastiCache cache node.
	// instanceType: e.g., "cache.m5.large", "cache.t3.micro"
	// engine: "redis", "memcached", or "valkey" (case-insensitive)
	// Returns (price, true) if found, (0, false) if not found.
	ElastiCacheOnDemandPricePerHour(instanceType, engine string) (float64, bool)

	// RDSExtendedSupportRate returns the RDS extended support fee per vCPU-hour
	// for an engine (Price List name, e.g. "PostgreSQL"), an engine version
	// matched to a published major version, and a pricing year.
	// Returns (rate, true) if found, (RDSExtendedSupportRate{}, false) otherwise.
	RDSExtendedSupportRate(engine, engineVersion string, year ExtendedSupportYear) (RDSExtendedSupportRate, bool)

	// ElastiCacheExtendedSupportPricePerHour returns the extended support fee per
	// node hour for a node type, engine (case-insensitive), and pricing year.
	// Returns (price, true) if found, (0, false) if not found.
	ElastiCacheExtendedSupportPricePerHour(nodeType, engine string, year ExtendedSupportYear) (float64, bool)

	// FargateOnDemandRates returns the on-demand Linux Fargate vCPU-hour and
	// GiB-hour rates. Shared by EKS Fargate pods and ECS Fargate tasks.
	// architecture: "x86_64" (or empty) or "arm64".
	// Returns (rates, true) if both rates are found, (FargateRates{}, false) otherwise.
	FargateOnDemandRates(architecture string) (FargateRates, bool)

	// FargateWindowsOnDemandRates returns the on-demand Windows Fargate vCPU-hour,
	// GiB-hour, and per-vCPU OS license rates.
	//
	// Returns (rates, true) if all three rates are found, (FargateWindowsRates{}, false) otherwise.
	FargateWindowsOnDemandRates() (FargateWindowsRates, bool)

	// FargateEphemeralStoragePerGiBHour returns the on-demand price per GiB-hour
	// of Fargate ephemeral storage above the free 20 GiB.
	//
	// Returns (rate, true) if found, (0, false) otherwise.
	FargateEphemeralStoragePerGiBHour() (float64, bool)
	// EFSPrice returns the storage, throughput, and data access rates for Amazon EFS.
	// Returns (price, true) if the Standard storage rate was found, (nil, false) otherwise.
	EFSPrice() (*EFSPrice, bool)

	// PricingMetadata returns the embedded Price List header for one service
	// file (see Files). The bool is false when that file was not loaded.
	PricingMetadata(service string) (PricingMetadata, bool)

	// PricingAsOf returns the oldest publicationDate across loaded service files.
	// The string is empty when no file recorded a parseable date.
	PricingAsOf() string

	// NATGatewayOffer returns the embedded file that supplied NATGatewayPrice.
	// It is ServiceEC2 when the AmazonEC2 offer has an hourly rate, otherwise
	// ServiceVPC. Empty when NAT Gateway pricing was not loaded.
	NATGatewayOffer() string
}

// Client implements PricingClient with embedded JSON data.
type Client struct {
	region   string
	currency string
	logger   zerolog.Logger // Add zerolog logger

	// Thread-safe initialization
	once sync.Once
	err  error

	// In-memory pricing indexes (built on first access)
	ec2Index map[string]ec2Price
	ebsIndex map[string]ebsPrice
	s3Index  map[string]s3Price

	// RDS pricing indexes (key: "instanceType/engine" for instances, see rdsStorageKey for storage)
	rdsInstanceIndex map[string][]RDSInstanceVariant
	rdsStorageIndex  map[string]rdsStoragePrice

	// RDS extended support fee per vCPU-hour (key: "engine/majorVersion/year")
	rdsExtendedSupportIndex map[string]float64

	// SQL Server and Windows license fees on unbundled RDS classes (key:
	// operation, e.g. "CreateDBInstance:0012")
	rdsLicenseFees map[string]RDSLicenseFee

	// EKS pricing (single cluster rate)
	eksPricing *eksPrice

	// Lambda pricing (single rate per region)
	lambdaPricing *lambdaPrice

	// DynamoDB pricing (single rate per region)
	dynamoDBPricing *dynamoDBPrice

	// ELB pricing (single rate per region)
	elbPricing *elbPrice

	// NAT Gateway pricing (single rate per region), selected after parsing
	// from natGatewayEC2 (current AmazonEC2 offer) or natGatewayVPC (older
	// AmazonVPC offer). The EC2 and VPC parsers run concurrently, so each
	// writes only its own field.
	natGatewayPricing *NATGatewayPrice
	natGatewayEC2     *NATGatewayPrice
	natGatewayVPC     *NATGatewayPrice

	// Public IPv4 address pricing (Elastic IP), from the AmazonVPC offer.
	publicIPv4Pricing *PublicIPv4Price

	// CloudWatch pricing (tiered logs and metrics)
	cloudWatchPricing *cloudWatchPrice

	// ElastiCache pricing index (key: "instanceType:engine", e.g., "cache.m5.large:Redis")
	elasticacheIndex map[string]elasticacheInstancePrice

	// ElastiCache extended support fee per node hour (key: "instanceType:engine:year")
	elasticacheExtendedSupportIndex map[string]float64

	// Fargate on-demand rates by architecture ("x86_64", "arm64")
	fargateRates map[string]FargateRates

	// Fargate Windows rates and ephemeral storage rate (per GiB-hour)
	fargateWindows             FargateWindowsRates
	fargateWindowsFound        bool
	fargateEphemeralPerGiBHour float64
	// EFS pricing (single set of rates per region)
	efsPricing *EFSPrice

	// Price List headers, one field per parser goroutine.
	metaEC2         pricingRecord
	metaS3          pricingRecord
	metaRDS         pricingRecord
	metaEKS         pricingRecord
	metaLambda      pricingRecord
	metaDynamoDB    pricingRecord
	metaELB         pricingRecord
	metaVPC         pricingRecord
	metaCloudWatch  pricingRecord
	metaElastiCache pricingRecord
	metaECS         pricingRecord
	metaEFS         pricingRecord
	metaRDSLicense  pricingRecord
}

// NewClient creates a Client from embedded rawPricingJSON.
// NewClient creates and returns a new Client that provides pricing lookups.
// The provided logger is attached to the client and used for performance
// warnings during pricing lookups and other client-level diagnostics.
// It returns an initialized *Client or a non-nil error if initialization fails.
func NewClient(logger zerolog.Logger) (*Client, error) {
	c := &Client{
		logger: logger, // Initialize the logger
	}
	if err := c.init(); err != nil {
		return nil, err
	}
	return c, nil
}

// init parses embedded pricing data exactly once.
// Parsing is parallelized across services for faster initialization.
func (c *Client) init() error { //nolint:gocognit,gocyclo,cyclop,funlen // one parse and one validation branch per embedded service
	c.once.Do(func() {
		// Initialize indexes
		c.currency = currencyUSD
		c.region = "unknown"

		// Pre-allocate map capacities based on typical AWS pricing data volumes.
		// Capacity estimates derived from us-east-1 (largest region) with ~20-30% buffer for growth.
		// See GitHub issue #176 for sizing rationale.
		c.ec2Index = make(map[string]ec2Price, 100000)                       // ~90k EC2 products
		c.ebsIndex = make(map[string]ebsPrice, 50)                           // ~20-30 volume types
		c.s3Index = make(map[string]s3Price, 100)                            // ~50-100 storage classes
		c.rdsInstanceIndex = make(map[string][]RDSInstanceVariant, 5000)     // instance×engine combos
		c.rdsStorageIndex = make(map[string]rdsStoragePrice, 100)            // storage types
		c.elasticacheIndex = make(map[string]elasticacheInstancePrice, 1000) // node×engine combos
		c.rdsExtendedSupportIndex = make(map[string]float64, 32)             // engine×major×year
		c.rdsLicenseFees = make(map[string]RDSLicenseFee, 16)                // one per SQL Server operation
		c.elasticacheExtendedSupportIndex = make(map[string]float64, 200)    // node×engine×year
		c.fargateRates = make(map[string]FargateRates, 2)                    // x86_64 and arm64

		// Parse each service file in parallel for faster initialization.
		// Each parser writes to its own dedicated index(es), so no locking needed.
		// Region is captured from EC2 (largest/most reliable) after all parsing completes.
		//
		// Thread safety: zerolog.Logger is safe for concurrent use per
		// https://github.com/rs/zerolog#thread-safety ("zerolog's Logger is thread-safe")
		// so Error() and Warn() calls from multiple goroutines are safe.
		var wg sync.WaitGroup
		var regionMu sync.Mutex
		var ec2Region string
		start := time.Now()

		// Error collection for critical services.
		//
		// CRITICAL vs NON-CRITICAL Service failure policy (Issue #180):
		//
		// CRITICAL services (EC2, EBS):
		//   - Definition: Primary cost drivers, most commonly estimated services.
		//   - Failure Policy: Initialization FAILS if pricing data cannot be loaded.
		//   - Reasoning: Without EC2/EBS pricing, the plugin is functionally useless for most users.
		//
		// NON-CRITICAL services (S3, RDS, EKS, Lambda, DynamoDB, ELB, CloudWatch):
		//   - Definition: Specialized services, stubbed implementations, or secondary cost drivers.
		//   - Failure Policy: Initialization CONTINUES with a warning log.
		//   - Reasoning: A failure in a niche service should not prevent the plugin from estimating core resources.
		//
		// Promotion: Services can be promoted to "Critical" once they are fully stable and essential.
		var parseErrMu sync.Mutex
		var parseErrs []error

		// 1. Parse EC2 pricing (includes EBS volumes) - largest file, start first
		// EC2 is CRITICAL - failure to parse means $0 for all compute estimates
		wg.Go(func() {
			if region, _, err := c.parseEC2Pricing(rawEC2JSON); err != nil {
				parseErrMu.Lock()
				parseErrs = append(parseErrs, fmt.Errorf("EC2: %w", err))
				parseErrMu.Unlock()
				c.logger.Error().Err(err).Msg("failed to parse EC2 pricing")
			} else {
				// Issue #179: Use proper synchronization for shared variables
				regionMu.Lock()
				ec2Region = region
				regionMu.Unlock()
			}
		})

		// 2. Parse S3 pricing
		wg.Go(func() {
			if _, err := c.parseS3Pricing(rawS3JSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse S3 pricing")
			}
		})

		// 3. Parse RDS pricing
		wg.Go(func() {
			if _, err := c.parseRDSPricing(rawRDSJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse RDS pricing")
			}
		})

		// 4. Parse EKS pricing
		wg.Go(func() {
			if _, err := c.parseEKSPricing(rawEKSJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse EKS pricing")
			}
		})

		// 5. Parse Lambda pricing
		wg.Go(func() {
			if _, err := c.parseLambdaPricing(rawLambdaJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse Lambda pricing")
			}
		})

		// 6. Parse DynamoDB pricing
		wg.Go(func() {
			if _, err := c.parseDynamoDBPricing(rawDynamoDBJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse DynamoDB pricing")
			}
		})

		// 7. Parse ELB pricing
		wg.Go(func() {
			if _, err := c.parseELBPricing(rawELBJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse ELB pricing")
			}
		})

		// 8. Parse NAT Gateway pricing from the legacy AmazonVPC offer; the
		// current AmazonEC2 offer is handled by the EC2 parser.
		wg.Go(func() {
			if _, err := c.parseNATGatewayPricing(rawVPCJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse NAT Gateway pricing")
			}
		})

		// 8b. Parse public IPv4 address pricing (Elastic IP) from the AmazonVPC offer.
		wg.Go(func() {
			if err := c.parsePublicIPv4Pricing(rawVPCJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse public IPv4 pricing")
			}
		})

		// 9. Parse CloudWatch pricing
		wg.Go(func() {
			if _, err := c.parseCloudWatchPricing(rawCloudWatchJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse CloudWatch pricing")
			}
		})

		// 10. Parse ElastiCache pricing
		wg.Go(func() {
			if _, err := c.parseElastiCachePricing(rawElastiCacheJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse ElastiCache pricing")
			}
		})

		// 11. Parse Fargate pricing (AmazonECS offer)
		wg.Go(func() {
			if _, err := c.parseFargatePricing(rawECSJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse Fargate pricing")
			}
		})

		// 12. Parse EFS pricing
		wg.Go(func() {
			if _, err := c.parseEFSPricing(rawEFSJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse EFS pricing")
			}
		})

		// 13. Parse the SQL Server license fees for unbundled RDS classes
		wg.Go(func() {
			if _, err := c.parseRDSLicensePricing(rawRDSLicenseJSON); err != nil {
				c.logger.Error().Err(err).Msg("failed to parse RDS license fee pricing")
			}
		})

		// Wait for all parsing to complete
		wg.Wait()

		c.natGatewayPricing = selectNATGatewayPrice(c.natGatewayEC2, c.natGatewayVPC)

		// Log initialization duration for performance monitoring
		c.logger.Debug().
			Dur("init_duration_ms", time.Since(start)).
			Int("ec2_products", len(c.ec2Index)).
			Int("ebs_products", len(c.ebsIndex)).
			Bool("natgw_found", c.natGatewayPricing != nil).
			Bool("public_ipv4_found", c.publicIPv4Pricing != nil).
			Msg("Pricing data parsed")

		// Fail initialization if critical service parsing failed
		if len(parseErrs) > 0 {
			c.err = fmt.Errorf("pricing initialization failed: %v", parseErrs)
			return
		}

		// Set region from EC2 data (all services have the same region in a regional binary)
		if ec2Region != "" {
			c.region = ec2Region
		}

		// Validate critical EC2/EBS indexes are populated (prevents v0.0.10 regression)
		// For non-fallback builds (real regional binaries), empty indexes are fatal errors.
		// For fallback builds (region == "unknown"), empty indexes are expected for some services.
		isFallbackBuild := c.region == "unknown"

		if len(c.ec2Index) == 0 {
			if isFallbackBuild {
				c.logger.Debug().Msg("EC2 pricing index empty (expected for fallback build)")
			} else {
				c.err = errors.New("EC2 pricing index is empty - data corruption or filtering issue")
				c.logger.Error().Msg("EC2 pricing index is empty - failing initialization")
				return
			}
		}
		if len(c.ebsIndex) == 0 {
			if isFallbackBuild {
				c.logger.Debug().Msg("EBS pricing index empty (expected for fallback build)")
			} else {
				c.err = errors.New("EBS pricing index is empty - data corruption or filtering issue")
				c.logger.Error().Msg("EBS pricing index is empty - failing initialization")
				return
			}
		}

		// One Info line naming every loaded Price List snapshot.
		loaded := c.logger.Info().Str("region", c.region)
		for _, file := range Files() {
			meta, ok := c.PricingMetadata(file)
			if !ok {
				continue
			}
			loaded = loaded.Str(file+"_version", meta.Version).Str(file+"_publicationDate", meta.PublicationDate)
		}
		loaded.Msg("Embedded pricing metadata loaded")

		// Validate non-critical service pricing was loaded.
		// Missing pricing is logged as a warning but doesn't fail initialization.
		// Uses helper to reduce boilerplate while maintaining detailed logging.
		warnMissing := func(service, field string, value float64) {
			if value == 0 {
				c.logger.Warn().
					Str("region", c.region).
					Str("service", service).
					Str("field", field).
					Msg("pricing field not found in embedded data")
			}
		}

		// EKS pricing validation
		if c.eksPricing != nil {
			warnMissing("EKS", "StandardHourlyRate", c.eksPricing.StandardHourlyRate)
			warnMissing("EKS", "ExtendedHourlyPremium", c.eksPricing.ExtendedHourlyPremium)
		} else {
			c.logger.Warn().Str("region", c.region).Msg("EKS pricing not loaded")
		}

		// Lambda pricing validation
		if c.lambdaPricing != nil {
			warnMissing("Lambda", "RequestPrice", c.lambdaPricing.RequestPrice)
			warnMissing("Lambda", "X86GBSecondPrice", c.lambdaPricing.X86GBSecondPrice)
			warnMissing("Lambda", "ARMGBSecondPrice", c.lambdaPricing.ARMGBSecondPrice)
		} else {
			c.logger.Warn().Str("region", c.region).Msg("Lambda pricing not loaded")
		}

		// DynamoDB pricing validation
		if c.dynamoDBPricing != nil {
			warnMissing("DynamoDB", "OnDemandReadPrice", c.dynamoDBPricing.OnDemandReadPrice)
			warnMissing("DynamoDB", "OnDemandWritePrice", c.dynamoDBPricing.OnDemandWritePrice)
			warnMissing("DynamoDB", "StoragePrice", c.dynamoDBPricing.StoragePrice)
			warnMissing("DynamoDB", "ProvisionedRCUPrice", c.dynamoDBPricing.ProvisionedRCUPrice)
			warnMissing("DynamoDB", "ProvisionedWCUPrice", c.dynamoDBPricing.ProvisionedWCUPrice)
		} else {
			c.logger.Warn().Str("region", c.region).Msg("DynamoDB pricing not loaded")
		}

		// ELB pricing validation
		if c.elbPricing != nil {
			warnMissing("ELB", "ALBHourlyRate", c.elbPricing.ALBHourlyRate)
			warnMissing("ELB", "ALBLCURate", c.elbPricing.ALBLCURate)
			warnMissing("ELB", "NLBHourlyRate", c.elbPricing.NLBHourlyRate)
			warnMissing("ELB", "NLBNLCURate", c.elbPricing.NLBNLCURate)
		} else {
			c.logger.Warn().Str("region", c.region).Msg("ELB pricing not loaded")
		}

		// CloudWatch pricing validation
		if c.cloudWatchPricing != nil {
			warnMissing("CloudWatch", "LogsStorageRate", c.cloudWatchPricing.LogsStorageRate)
			if len(c.cloudWatchPricing.LogsIngestionTiers) == 0 {
				c.logger.Warn().
					Str("region", c.region).
					Str("service", "CloudWatch").
					Str("field", "LogsIngestionTiers").
					Msg("pricing field not found in embedded data")
			}
			if len(c.cloudWatchPricing.MetricsTiers) == 0 {
				c.logger.Warn().
					Str("region", c.region).
					Str("service", "CloudWatch").
					Str("field", "MetricsTiers").
					Msg("pricing field not found in embedded data")
			}
		} else {
			c.logger.Warn().Str("region", c.region).Msg("CloudWatch pricing not loaded")
		}

		// ElastiCache pricing validation
		if len(c.elasticacheIndex) == 0 {
			c.logger.Warn().Str("region", c.region).Msg("ElastiCache pricing not loaded")
		}

		// Fargate pricing validation
		if len(c.fargateRates) == 0 {
			c.logger.Warn().Str("region", c.region).Msg("Fargate pricing not loaded")
		}

		// RDS license fee validation: without it, unbundled SQL Server classes
		// are priced without their license and say so in billing_detail.
		if len(c.rdsLicenseFees) == 0 {
			c.logger.Warn().Str("region", c.region).Msg("RDS SQL Server license fees not loaded")
		}

		// EFS pricing validation
		if c.efsPricing != nil {
			warnMissing("EFS", "StandardGBMonth", c.efsPricing.StandardGBMonth)
			warnMissing("EFS", "IAGBMonth", c.efsPricing.IAGBMonth)
			warnMissing("EFS", "ProvisionedMiBpsMonth", c.efsPricing.ProvisionedMiBpsMonth)
		} else {
			c.logger.Warn().Str("region", c.region).Msg("EFS pricing not loaded")
		}
	})
	return c.err
}

// getOnDemandPrice extracts the OnDemand price for a SKU from parsed AWS pricing data.
//
// AWS Price List API returns a nested structure for pricing:
//
//	Terms["OnDemand"][SKU][OfferTermCode] -> term
//	  └── term.PriceDimensions[RateCode] -> priceDimension
//	        └── priceDimension.PricePerUnit["USD"] -> price string
//
// This function navigates this structure to find the USD price. A SKU with
// volume-tiered pricing (Lambda duration, S3 storage) carries one dimension per
// tier, and Go map iteration order is random, so the dimension is selected
// deterministically: the paid dimension with the lowest beginRange (the list
// price for the first tier), skipping $0 free-tier dimensions. If every
// dimension is $0 the lowest-beginning one is returned, so genuinely free
// products still report found=true. Ties are broken by rate code.
//
// Parameters:
//   - data: Parsed AWS pricing JSON containing Products and Terms
//   - sku: The product SKU to look up (unique identifier in AWS pricing)
//
// Returns:
//   - price: The USD price as a float64 (0 if not found or parse error)
//   - unit: The billing unit (e.g., "Hrs", "GB-Mo", "LCU-Hrs")
//   - found: True if a valid USD price was found and parsed successfully
//
// Used by all service parsers (EC2, S3, RDS, EKS, Lambda, DynamoDB, ELB) to extract
// prices from the raw AWS pricing data during initialization.
func getOnDemandPrice(data *awsPricing, sku string) (float64, string, bool) {
	termMap, ok := data.Terms["OnDemand"][sku]
	if !ok {
		return 0, "", false
	}

	var best *priceCandidate
	for _, term := range termMap {
		for _, dim := range term.PriceDimensions {
			c, valid := newPriceCandidate(dim)
			if valid && (best == nil || c.preferredOver(best)) {
				best = c
			}
		}
	}
	if best == nil {
		return 0, "", false
	}
	return best.amount, best.unit, true
}

// priceCandidate is one USD price dimension considered by getOnDemandPrice.
type priceCandidate struct {
	amount   float64
	unit     string
	begin    float64
	rateCode string
}

// newPriceCandidate parses a price dimension; ok is false when it has no
// parseable USD price. A missing or unparseable beginRange counts as 0.
func newPriceCandidate(dim priceDimension) (*priceCandidate, bool) {
	amountStr, hasUSD := dim.PricePerUnit[currencyUSD]
	if !hasUSD {
		return nil, false
	}
	amount, err := strconv.ParseFloat(amountStr, 64)
	if err != nil {
		return nil, false
	}
	begin, err := strconv.ParseFloat(dim.BeginRange, 64)
	if err != nil {
		begin = 0
	}
	return &priceCandidate{amount: amount, unit: dim.Unit, begin: begin, rateCode: dim.RateCode}, true
}

// preferredOver orders candidates: paid before free, then lower beginRange,
// then rate code.
func (c *priceCandidate) preferredOver(other *priceCandidate) bool {
	if (c.amount > 0) != (other.amount > 0) {
		return c.amount > 0
	}
	if c.begin != other.begin {
		return c.begin < other.begin
	}
	return c.rateCode < other.rateCode
}

// parseEC2Pricing parses EC2 pricing data including EBS volumes.
// Returns the detected region, pricing metadata, and any parsing error.
// The metadata result is asserted by parser tests. init reads the copy stored on the client.
//
//nolint:gocognit,unparam // tests read the metadata result; init uses the stored copy
func (c *Client) parseEC2Pricing(data []byte) (string, *PricingMetadata, error) {
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", nil, fmt.Errorf("failed to parse EC2 JSON: %w", err)
	}

	// Validate offerCode matches expected service (T031)
	if pricing.OfferCode != "AmazonEC2" {
		c.logger.Warn().
			Str("expected", "AmazonEC2").
			Str("actual", pricing.OfferCode).
			Msg("EC2 pricing data has unexpected offerCode")
	}

	meta := c.rememberPricing(ServiceEC2, pricing)

	var region string
	nat := &NATGatewayPrice{Currency: currencyUSD}
	instanceChoices := make(map[string]ec2Choice)
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		// Capture region from first product that has it
		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		// NAT Gateway products moved from the AmazonVPC offer to AmazonEC2.
		if prod.ProductFamily == productFamilyNATGateway {
			nat.applyProduct(&pricing, sku, attrs["usagetype"])
			continue
		}

		// EC2 Instances (includes bare metal which uses a different product family)
		if prod.ProductFamily == productFamilyComputeInstance ||
			prod.ProductFamily == productFamilyComputeInstanceBareMetal {
			c.considerEC2Instance(instanceChoices, &pricing, sku, attrs)
		}

		// EBS Volumes (included in EC2 pricing file). Only the Single-AZ,
		// first-tier SKU is indexed; on a remaining collision the lower rate
		// wins so the result never depends on map iteration order.
		if prod.ProductFamily == "Storage" {
			volType := attrs["volumeApiName"]
			if volType == "" || !isStandardEBSStorage(attrs) {
				continue
			}
			rate, unit, found := getOnDemandPrice(&pricing, sku)
			if found && isGBMonthUnit(unit) {
				prev, exists := c.ebsIndex[volType]
				if !exists || rate < prev.RatePerGBMonth {
					c.ebsIndex[volType] = ebsPrice{
						Unit:           unit,
						RatePerGBMonth: rate,
						Currency:       currencyUSD,
					}
				}
			}
		}
	}
	if nat.HourlyRate > 0 {
		nat.Offer = ServiceEC2
		c.natGatewayEC2 = nat
	}
	for key, choice := range instanceChoices {
		c.ec2Index[key] = choice.price
	}
	return region, &meta, nil
}

// ec2Choice is one Compute Instance candidate for an instanceType/OS/tenancy key.
type ec2Choice struct {
	price ec2Price
	rank  int
	sku   string
}

// considerEC2Instance keeps the On-Demand SKU with the best license rank.
// Capacity Block rows share the On-Demand usagetype and price at $0, so a
// marketoption other than OnDemand (or empty, for the fallback embed) is
// skipped. Equal ranks are broken by SKU, and a price disagreement is logged.
func (c *Client) considerEC2Instance(
	choices map[string]ec2Choice,
	pricing *awsPricing,
	sku string,
	attrs map[string]string,
) {
	instType := attrs["instanceType"]
	os := attrs["operatingSystem"]
	tenancy := attrs["tenancy"]
	capacityStatus := attrs["capacitystatus"]
	preInstalledSw := attrs["preInstalledSw"]
	if instType == "" || os == "" || tenancy == "" ||
		capacityStatus != "Used" ||
		(preInstalledSw != "NA" && preInstalledSw != "") {
		return
	}
	rank, eligible := ec2InstanceVariantRank(attrs)
	if !eligible {
		return
	}
	rate, unit, found := getOnDemandPrice(pricing, sku)
	if !found {
		return
	}
	key := fmt.Sprintf("%s/%s/%s", instType, os, tenancy)
	next := ec2Choice{
		price: ec2Price{Unit: unit, HourlyRate: rate, Currency: currencyUSD},
		rank:  rank,
		sku:   sku,
	}
	prev, seen := choices[key]
	if !seen || ec2ChoicePreferred(next, prev) {
		if seen && next.rank == prev.rank && next.price.HourlyRate != prev.price.HourlyRate {
			c.logger.Warn().
				Str("key", key).
				Str("kept_sku", next.sku).
				Str("dropped_sku", prev.sku).
				Float64("kept_rate", next.price.HourlyRate).
				Float64("dropped_rate", prev.price.HourlyRate).
				Msg("EC2 SKUs share a key and license rank with different prices")
		}
		choices[key] = next
		return
	}
	if next.rank == prev.rank && next.price.HourlyRate != prev.price.HourlyRate {
		c.logger.Warn().
			Str("key", key).
			Str("kept_sku", prev.sku).
			Str("dropped_sku", next.sku).
			Float64("kept_rate", prev.price.HourlyRate).
			Float64("dropped_rate", next.price.HourlyRate).
			Msg("EC2 SKUs share a key and license rank with different prices")
	}
}

// ec2ChoicePreferred reports whether next should replace prev.
// A lower license rank wins. The same rank keeps the lower SKU.
func ec2ChoicePreferred(next, prev ec2Choice) bool {
	if next.rank != prev.rank {
		return next.rank < prev.rank
	}
	return next.sku < prev.sku
}

// ec2InstanceVariantRank ranks license variants for one On-Demand key.
// Lower rank wins. Capacity Block and other market options are ineligible.
// An empty marketoption is the fallback embed, which publishes one SKU.
func ec2InstanceVariantRank(attrs map[string]string) (int, bool) {
	if market := attrs["marketoption"]; market != "" && market != "OnDemand" {
		return 0, false
	}
	switch attrs["licenseModel"] {
	case "No License required", "":
		return 0, true
	case "License Included - Infrastructure":
		return 1, true
	default:
		return 2, true
	}
}

// s3StorageClassByVolumeType maps a Price List volumeType to the S3 API
// storage class estimators look up. Other volume types, including Glacier
// Deep Archive staging, are not storage rates.
var s3StorageClassByVolumeType = map[string]string{
	"Standard":                            "STANDARD",
	"Standard - Infrequent Access":        "STANDARD_IA",
	"One Zone - Infrequent Access":        "ONEZONE_IA",
	"Amazon Glacier":                      "GLACIER",
	"Glacier Instant Retrieval":           "GLACIER_IR",
	"Intelligent-Tiering Frequent Access": "INTELLIGENT_TIERING",
	"Reduced Redundancy":                  "REDUCED_REDUNDANCY",
	"Express One Zone":                    "EXPRESS_ONEZONE",
}

// parseS3Pricing parses S3 pricing data.
// Returns the detected region and any parsing error.
//
//nolint:unparam // init uses the error; tests read the region
func (c *Client) parseS3Pricing(data []byte) (string, error) {
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse S3 JSON: %w", err)
	}
	c.rememberPricing(ServiceS3, pricing)

	// Validate offerCode matches expected service (T031)
	if pricing.OfferCode != "AmazonS3" {
		c.logger.Warn().
			Str("expected", "AmazonS3").
			Str("actual", pricing.OfferCode).
			Msg("S3 pricing data has unexpected offerCode")
	}

	var region string
	chosenSKU := make(map[string]string)
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		if prod.ProductFamily == "Storage" {
			storageClass, ok := s3StorageClassByVolumeType[attrs["volumeType"]]
			if !ok {
				continue
			}
			rate, unit, found := getOnDemandPrice(&pricing, sku)
			if !found || unit != unitGBMonth {
				continue
			}
			if prevSKU, seen := chosenSKU[storageClass]; seen && sku >= prevSKU {
				continue
			}
			chosenSKU[storageClass] = sku
			c.s3Index[storageClass] = s3Price{
				Unit:           unit,
				RatePerGBMonth: rate,
				Currency:       currencyUSD,
			}
		}
	}
	return region, nil
}

// parseRDSPricing parses RDS pricing data.
// Returns the detected region and any parsing error.
func (c *Client) parseRDSPricing(data []byte) (string, error) { //nolint:gocognit
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse RDS JSON: %w", err)
	}
	c.rememberPricing(ServiceRDS, pricing)

	// Validate offerCode matches expected service (T031)
	if pricing.OfferCode != "AmazonRDS" {
		c.logger.Warn().
			Str("expected", "AmazonRDS").
			Str("actual", pricing.OfferCode).
			Msg("RDS pricing data has unexpected offerCode")
	}

	var region string
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		// RDS Database Instances
		if prod.ProductFamily == "Database Instance" {
			instClass := attrs["instanceType"]
			engine := attrs["databaseEngine"]
			multiAZ, deploymentIndexed := rdsMultiAZDeployment(attrs["deploymentOption"])
			rank, eligible := rdsInstanceVariantRank(attrs)

			if instClass != "" && engine != "" && deploymentIndexed && eligible {
				key := fmt.Sprintf("%s/%s", instClass, engine)
				rate, unit, found := getOnDemandPrice(&pricing, sku)
				if !found || !isHourlyUnit(unit) {
					continue
				}
				c.rdsInstanceIndex[key] = append(c.rdsInstanceIndex[key], RDSInstanceVariant{
					MultiAZ:      multiAZ,
					LicenseModel: attrs["licenseModel"],
					Edition:      attrs["databaseEdition"],
					Rank:         rank,
					HourlyRate:   rate,
					VCPU:         positiveInt(attrs["vcpu"]),
					SKU:          sku,
					Unbundled:    attrs["unbundledLicensing"] == "TRUE",

					Operation:         attrs["operation"],
					WindowsMultiplier: windowsLicenseMultiplier(attrs["windowslicensemultiplier"]),
					InstanceUsage:     isRDSInstanceUsage(attrs["usagetype"]),
				})
			}
		}

		// RDS extended support fees carry no productFamily.
		if prod.ProductFamily == "" {
			c.indexRDSExtendedSupport(&pricing, sku, attrs)
		}

		// RDS Database Storage, by volume type and deployment option.
		if prod.ProductFamily == "Database Storage" && attrs["locationType"] == locationTypeAWSRegion {
			multiAZ, deploymentIndexed := rdsMultiAZDeployment(attrs["deploymentOption"])
			apiVolType, ok := rdsStorageVolumeType(attrs["volumeType"], attrs["usagetype"])
			if !ok || !deploymentIndexed {
				continue
			}
			key := rdsStorageKey(apiVolType, multiAZ)

			rate, unit, found := getOnDemandPrice(&pricing, sku)
			if found && unit == unitGBMonth {
				prev, exists := c.rdsStorageIndex[key]
				if !exists || rate < prev.RatePerGBMonth {
					c.rdsStorageIndex[key] = rdsStoragePrice{
						Unit:           unit,
						RatePerGBMonth: rate,
						Currency:       currencyUSD,
					}
				}
			}
		}
	}

	return region, nil
}

// rdsStorageVolumeType maps a Price List "Database Storage" volumeType and
// usagetype to the API volume type used as the storage index key.
//
// The Price List names newer volumes with a suffix ("General Purpose-GP3",
// "Provisioned IOPS-IO2") and upper-case usage types ("RDS:GP3-Storage",
// "RDS:PIOPS-Storage-IO2"), so the usage type is matched case-insensitively.
// Aurora storage ("General Purpose-Aurora") and other families are not mapped.
func rdsStorageVolumeType(volumeType, usageType string) (string, bool) {
	usage := strings.ToLower(usageType)
	switch volumeType {
	case "General Purpose", "General Purpose (SSD)", "General Purpose-GP3":
		if volumeType == "General Purpose-GP3" || strings.Contains(usage, "gp3") {
			return "gp3", true
		}
		return "gp2", true
	case "Provisioned IOPS", "Provisioned IOPS (SSD)", "Provisioned IOPS-IO2":
		if volumeType == "Provisioned IOPS-IO2" || strings.Contains(usage, "io2") {
			return "io2", true
		}
		return "io1", true
	case "Magnetic":
		return "standard", true
	default:
		return "", false
	}
}

// rdsInstanceVariantRank decides which of several "Database Instance" SKUs
// sharing an instanceType/databaseEngine key and deployment option is preferred. Lower rank wins;
// equal ranks are resolved by the lower hourly rate. eligible is false for SKUs
// that are never indexed.
//
// The index key carries no edition, license model or deployment model, while
// AWS publishes many SKUs per key for Oracle, SQL Server, Db2 and Aurora.
// Resolving them by map iteration order made prices vary between runs.
//
// Never indexed: RDS Custom (deploymentModel "Custom"), Outposts
// (locationType other than "AWS Region"), and Aurora I/O-Optimized
// (usagetype "InstanceUsageIOOptimized"), which pairs with a different
// storage price.
//
// Preference among the rest, most preferred first:
//  1. License model: "License included" (the full AWS bill when the caller
//     states no license), "Marketplace", engines that need no license, then
//     bring-your-own license or media.
//  2. Edition: "Standard" / "Standard Two" before any other edition.
func rdsInstanceVariantRank(attrs map[string]string) (int, bool) {
	if attrs["deploymentModel"] == "Custom" || attrs["locationType"] != locationTypeAWSRegion ||
		strings.Contains(attrs["usagetype"], "IOOptimized") {
		return 0, false
	}

	licenseRank := 3
	switch attrs["licenseModel"] {
	case RDSLicenseIncluded:
		licenseRank = 0
	case RDSLicenseMarketplace:
		licenseRank = 1
	case "No license required", "":
		licenseRank = 2
	}

	editionRank := 1
	switch attrs["databaseEdition"] {
	case "Standard", "Standard Two", "":
		editionRank = 0
	}

	return licenseRank*2 + editionRank, true
}

// parseEKSPricing parses EKS pricing data.
// Returns the detected region and any parsing error.
func (c *Client) parseEKSPricing(data []byte) (string, error) { //nolint:gocognit
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse EKS JSON: %w", err)
	}
	c.rememberPricing(ServiceEKS, pricing)

	// Validate offerCode matches expected service (T031)
	if pricing.OfferCode != "AmazonEKS" {
		c.logger.Warn().
			Str("expected", "AmazonEKS").
			Str("actual", pricing.OfferCode).
			Msg("EKS pricing data has unexpected offerCode")
	}

	var region string
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		if attrs["servicecode"] == "AmazonEKS" {
			operation := attrs["operation"]
			usageType := attrs["usagetype"]

			if c.eksPricing == nil {
				c.eksPricing = &eksPrice{
					Unit:     unitHours,
					Currency: currencyUSD,
				}
			}

			rate, unit, found := getOnDemandPrice(&pricing, sku)
			// AWS returns unit as "Hours", "Hrs", or "hours" depending on the product.
			if found && isHourlyUnit(unit) && rate > 0 {
				if operation == "ExtendedSupport" || strings.Contains(usageType, "extendedSupport") {
					c.eksPricing.ExtendedHourlyPremium = rate
				} else if operation == "CreateOperation" || strings.Contains(usageType, "perCluster") {
					// Standard cluster pricing: operation=CreateOperation, usageType contains "perCluster"
					c.eksPricing.StandardHourlyRate = rate
				}
			}
		}
	}
	return region, nil
}

// parseLambdaPricing parses Lambda pricing data.
// Returns the detected region and any parsing error.
func (c *Client) parseLambdaPricing(data []byte) (string, error) { //nolint:gocognit
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse Lambda JSON: %w", err)
	}
	c.rememberPricing(ServiceLambda, pricing)

	// Validate offerCode matches expected service (T031)
	if pricing.OfferCode != "AWSLambda" {
		c.logger.Warn().
			Str("expected", "AWSLambda").
			Str("actual", pricing.OfferCode).
			Msg("Lambda pricing data has unexpected offerCode")
	}

	var region string
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		// "Global-" usage types are the free-tier SKUs ($0 for the first 400k
		// GB-seconds / 1M requests); they share the group and unit of the paid
		// SKUs and would otherwise overwrite the list price with zero.
		if (prod.ProductFamily == "AWS Lambda" || prod.ProductFamily == "Serverless") &&
			!strings.HasPrefix(attrs["usagetype"], "Global-") {
			group := attrs["group"]

			if c.lambdaPricing == nil {
				c.lambdaPricing = &lambdaPrice{
					Currency: currencyUSD,
				}
			}

			rate, unit, found := getOnDemandPrice(&pricing, sku)
			if found {
				switch {
				case group == "AWS-Lambda-Requests" && unit == "Requests":
					c.lambdaPricing.RequestPrice = rate
				case group == "AWS-Lambda-Duration" && (unit == "Second" || unit == "Lambda-GB-Second"):
					c.lambdaPricing.X86GBSecondPrice = rate
				case group == "AWS-Lambda-Duration-ARM" && (unit == "Second" || unit == "Lambda-GB-Second"):
					c.lambdaPricing.ARMGBSecondPrice = rate
				}
			}
		}
	}
	return region, nil
}

// parseDynamoDBPricing parses DynamoDB pricing data.
// Returns the detected region and any parsing error.
func (c *Client) parseDynamoDBPricing(data []byte) (string, error) { //nolint:gocognit
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse DynamoDB JSON: %w", err)
	}
	c.rememberPricing(ServiceDynamoDB, pricing)

	// Validate offerCode matches expected service (T031)
	if pricing.OfferCode != "AmazonDynamoDB" {
		c.logger.Warn().
			Str("expected", "AmazonDynamoDB").
			Str("actual", pricing.OfferCode).
			Msg("DynamoDB pricing data has unexpected offerCode")
	}

	var region string
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		if attrs["servicecode"] == "AmazonDynamoDB" {
			if c.dynamoDBPricing == nil {
				c.dynamoDBPricing = &dynamoDBPrice{
					Currency: currencyUSD,
				}
			}

			rate, unit, found := getOnDemandPrice(&pricing, sku)
			if found {
				switch {
				case prod.ProductFamily == "Amazon DynamoDB PayPerRequest Throughput":
					group := attrs["group"]
					switch group {
					case "DDB-ReadUnits":
						c.dynamoDBPricing.OnDemandReadPrice = rate
					case "DDB-WriteUnits":
						c.dynamoDBPricing.OnDemandWritePrice = rate
					}
				case prod.ProductFamily == "Provisioned IOPS" || strings.Contains(prod.ProductFamily, "Throughput"):
					// Units are "ReadCapacityUnit-Hrs"/"WriteCapacityUnit-Hrs". The
					// Standard-IA table class ("IA-ReadCapacityUnit-Hrs") shares the
					// substring match and is excluded so the standard class is priced.
					usageType := attrs["usagetype"]
					hourly := isHourlyUnit(unit) || strings.HasSuffix(unit, "CapacityUnit-Hrs")
					switch {
					case !hourly || strings.Contains(usageType, "IA-"):
					case strings.Contains(usageType, "ReadCapacityUnit"):
						c.dynamoDBPricing.ProvisionedRCUPrice = rate
					case strings.Contains(usageType, "WriteCapacityUnit"):
						c.dynamoDBPricing.ProvisionedWCUPrice = rate
					}
				case prod.ProductFamily == "Database Storage":
					usageType := attrs["usagetype"]
					// Standard-IA (IA-TimedStorage-ByteHrs, including a region
					// prefix such as EU-IA-) is a different table class.
					if strings.Contains(usageType, "TimedStorage-ByteHrs") &&
						!strings.Contains(usageType, "IA-") && unit == unitGBMonth {
						c.dynamoDBPricing.StoragePrice = rate
					}
				}
			}
		}
	}
	return region, nil
}

// parseELBPricing parses ELB pricing data.
// Returns the detected region and any parsing error.
func (c *Client) parseELBPricing(data []byte) (string, error) { //nolint:gocognit
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse ELB JSON: %w", err)
	}
	c.rememberPricing(ServiceELB, pricing)

	// Validate offerCode matches expected service (T031)
	if pricing.OfferCode != "AWSELB" {
		c.logger.Warn().
			Str("expected", "AWSELB").
			Str("actual", pricing.OfferCode).
			Msg("ELB pricing data has unexpected offerCode")
	}

	var region string
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		if prod.ProductFamily == "Load Balancer-Application" || prod.ProductFamily == "Load Balancer-Network" {
			usageType := attrs["usagetype"]

			if c.elbPricing == nil {
				c.elbPricing = &elbPrice{
					Currency: currencyUSD,
				}
			}

			rate, unit, found := getOnDemandPrice(&pricing, sku)
			if found {
				switch prod.ProductFamily {
				case "Load Balancer-Application":
					if strings.HasSuffix(usageType, "LoadBalancerUsage") && !strings.Contains(usageType, "TS-") &&
						isHourlyUnit(unit) {
						c.elbPricing.ALBHourlyRate = rate
					} else if strings.HasSuffix(usageType, "LCUUsage") && !strings.Contains(usageType, "Outposts-") && !strings.Contains(usageType, "Reserved") &&
						unit == "LCU-Hrs" {
						c.elbPricing.ALBLCURate = rate
					}
				case "Load Balancer-Network":
					if strings.HasSuffix(usageType, "LoadBalancerUsage") && !strings.Contains(usageType, "TS-") &&
						isHourlyUnit(unit) {
						c.elbPricing.NLBHourlyRate = rate
					} else if strings.HasSuffix(usageType, "LCUUsage") && !strings.Contains(usageType, "Outposts-") && !strings.Contains(usageType, "Reserved") &&
						unit == "LCU-Hrs" {
						// AWS uses "LCUUsage" with "LCU-Hrs" for NLB capacity units too
						// The description differentiates: "Network load balancer capacity unit-hour"
						c.elbPricing.NLBNLCURate = rate
					}
				}
			}
		}
	}
	return region, nil
}

// parseNATGatewayPricing parses NAT Gateway prices from the AmazonVPC offer,
// where AWS published them before moving them to AmazonEC2. The result is a
// fallback for pricing data generated before that move; see
// selectNATGatewayPrice. Returns the detected region and any parsing error.
func (c *Client) parseNATGatewayPricing(data []byte) (string, error) {
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse VPC JSON: %w", err)
	}
	c.rememberPricing(ServiceVPC, pricing)

	// Validate offerCode matches expected service (T031)
	if pricing.OfferCode != "AmazonVPC" {
		c.logger.Warn().
			Str("expected", "AmazonVPC").
			Str("actual", pricing.OfferCode).
			Msg("VPC pricing data has unexpected offerCode")
	}

	var region string
	nat := &NATGatewayPrice{Currency: currencyUSD}
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		if prod.ProductFamily == productFamilyNATGateway {
			nat.applyProduct(&pricing, sku, attrs["usagetype"])
		}
	}
	if nat.HourlyRate > 0 {
		nat.Offer = ServiceVPC
		c.natGatewayVPC = nat
	}
	return region, nil
}

// applyProduct records a NAT Gateway product's price if it is the standard
// hourly or data-processing charge.
//
// Usage types are matched exactly after removing the optional region-code
// prefix, because the offer also lists regional NAT gateways
// ("RegionalNatGateway-Hours") and provisioned-bandwidth gateways
// ("NatGateway-Prvd-Bytes") whose names contain the standard ones.
func (n *NATGatewayPrice) applyProduct(data *awsPricing, sku, usageType string) {
	rate, unit, found := getOnDemandPrice(data, sku)
	if !found {
		return
	}
	switch natGatewayUsage(usageType) {
	case "NatGateway-Hours":
		if isHourlyUnit(unit) {
			n.HourlyRate = rate
		}
	case "NatGateway-Bytes":
		// The unit is "GB" in the AmazonEC2 offer and was "Quantity" in the
		// AmazonVPC offer; both are per-GB rates.
		// See: specs/001-nat-gateway-cost/research.md for verification.
		if unit == "Quantity" || unit == "GB" {
			n.DataProcessingRate = rate
		}
	}
}

// natGatewayUsage strips an optional leading region code ("USW2-", "EU-")
// from a NAT Gateway usage type. The prefix is inconsistent even within one
// region's data: us-east-1 lists "NatGateway-Bytes" but
// "USE1-RegionalNatGateway-Bytes".
func natGatewayUsage(usageType string) string {
	prefix, rest, found := strings.Cut(usageType, "-")
	if !found || !isRegionCodePrefix(prefix) {
		return usageType
	}
	return rest
}

// isRegionCodePrefix reports whether s looks like a Price List region code
// ("USE1", "USW2", "EU", "APN1"): upper-case letters and digits only.
func isRegionCodePrefix(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// selectNATGatewayPrice returns the NAT Gateway price to serve, preferring
// the current AmazonEC2 offer over the legacy AmazonVPC offer. A price
// without an hourly rate is incomplete and never selected.
func selectNATGatewayPrice(ec2, vpc *NATGatewayPrice) *NATGatewayPrice {
	for _, p := range []*NATGatewayPrice{ec2, vpc} {
		if p != nil && p.HourlyRate > 0 {
			return p
		}
	}
	return nil
}

// parseCloudWatchPricing parses CloudWatch pricing data for logs and metrics.
// Returns the detected region and any parsing error.
//
// CloudWatch pricing structure:
//   - Log Ingestion: productFamily="Data Payload", group="Ingested Logs", usagetype contains "DataProcessing-Bytes"
//   - Log Storage: productFamily="Storage Snapshot", usagetype contains "TimedStorage-ByteHrs"
//   - Metrics: productFamily="Metric", group="Metric", usagetype="CW:MetricMonitorUsage"
//   - Metrics use tiered pricing with beginRange/endRange in priceDimensions
func (c *Client) parseCloudWatchPricing(data []byte) (string, error) { //nolint:gocognit
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse CloudWatch JSON: %w", err)
	}
	c.rememberPricing(ServiceCloudWatch, pricing)

	// Validate offerCode matches expected service
	if pricing.OfferCode != "AmazonCloudWatch" {
		c.logger.Warn().
			Str("expected", "AmazonCloudWatch").
			Str("actual", pricing.OfferCode).
			Msg("CloudWatch pricing data has unexpected offerCode")
	}

	c.cloudWatchPricing = &cloudWatchPrice{
		Currency: currencyUSD,
	}

	var region string
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		// Log Ingestion pricing
		// Look for: productFamily="Data Payload", group="Ingested Logs", usagetype contains "DataProcessing-Bytes"
		if prod.ProductFamily == "Data Payload" {
			group := attrs["group"]
			usageType := attrs["usagetype"]

			// Standard log ingestion (not vended logs)
			if group == "Ingested Logs" && strings.Contains(usageType, "DataProcessing-Bytes") &&
				!strings.Contains(usageType, "VendedLog") {
				// Use extractTieredPricing for consistency with metrics and future-proofing.
				// Currently AWS log ingestion uses flat $0.50/GB (single tier), but this
				// approach will automatically adapt if AWS ever introduces volume-based tiers.
				tiers := c.extractTieredPricing(&pricing, sku)
				if len(tiers) > 0 {
					c.cloudWatchPricing.LogsIngestionTiers = tiers
				}
			}
		}

		// Log Storage pricing
		// Look for: productFamily="Storage Snapshot", usagetype contains "TimedStorage-ByteHrs"
		if prod.ProductFamily == "Storage Snapshot" {
			usageType := attrs["usagetype"]
			if strings.Contains(usageType, "TimedStorage-ByteHrs") {
				rate, unit, found := getOnDemandPrice(&pricing, sku)
				if found && unit == unitGBMonth && rate > 0 {
					c.cloudWatchPricing.LogsStorageRate = rate
				}
			}
		}

		// Metrics pricing (tiered)
		// Look for: productFamily="Metric", group="Metric", usagetype="CW:MetricMonitorUsage"
		if prod.ProductFamily == "Metric" {
			group := attrs["group"]
			usageType := attrs["usagetype"]

			// Standard custom metrics (not Container Insights or other specialized metrics)
			if group == "Metric" && usageType == "CW:MetricMonitorUsage" {
				tiers := c.extractTieredPricing(&pricing, sku)
				if len(tiers) > 0 {
					c.cloudWatchPricing.MetricsTiers = tiers
				}
			}
		}
	}
	return region, nil
}

// parseElastiCachePricing parses ElastiCache pricing data.
// Returns the detected region and any parsing error.
//
// ElastiCache pricing structure:
//   - Cache Instances: productFamily="Cache Instance", cacheEngine="Redis"|"Memcached"|"Valkey"
//   - Index key format: "{instanceType}:{engine}" (e.g., "cache.m5.large:Redis")
//
// This parser extracts on-demand hourly rates for cache nodes. The same node type
// has different prices depending on the cache engine (Redis vs Memcached vs Valkey).
func (c *Client) parseElastiCachePricing(data []byte) (string, error) {
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse ElastiCache JSON: %w", err)
	}
	c.rememberPricing(ServiceElastiCache, pricing)

	// Validate offerCode matches expected service
	if pricing.OfferCode != "AmazonElastiCache" {
		c.logger.Warn().
			Str("expected", "AmazonElastiCache").
			Str("actual", pricing.OfferCode).
			Msg("ElastiCache pricing data has unexpected offerCode")
	}

	var region string
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes

		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}

		if prod.ProductFamily != "Cache Instance" || attrs["locationType"] != locationTypeAWSRegion {
			continue
		}
		// Standard nodes and extended support node fees go to separate
		// indexes; sync-durability and Outposts SKUs share the node key and
		// are skipped.
		switch usage := attrs["usagetype"]; {
		case isExtendedSupportCacheNodeUsage(usage):
			c.indexElastiCacheExtendedSupport(&pricing, sku, attrs)
		case isStandardCacheNodeUsage(usage):
			c.indexElastiCacheNode(&pricing, sku, attrs)
		}
	}
	return region, nil
}

// indexElastiCacheNode adds one standard in-region cache node to the node
// index under "instanceType:engine" (e.g., "cache.m5.large:Redis").
func (c *Client) indexElastiCacheNode(pricing *awsPricing, sku string, attrs map[string]string) {
	instanceType, engine := attrs["instanceType"], attrs["cacheEngine"]
	if instanceType == "" || engine == "" {
		return
	}
	rate, unit, found := getOnDemandPrice(pricing, sku)
	// AWS returns unit as "Hrs" for hourly pricing.
	if !found || !isHourlyUnit(unit) || rate <= 0 {
		return
	}
	c.elasticacheIndex[fmt.Sprintf("%s:%s", instanceType, engine)] = elasticacheInstancePrice{
		Unit:       unit,
		HourlyRate: rate,
		Currency:   currencyUSD,
	}
}

// EFS usage types after the optional region prefix (for example "USE1-") is removed.
const (
	efsUsageStandard      = "TimedStorage-ByteHrs"
	efsUsageIA            = "IATimedStorage-ByteHrs"
	efsUsageIAElastic     = "IATimedStorage-ET-ByteHrs"
	efsUsageArchive       = "ArchiveTimedStorage-ByteHrs"
	efsUsageOneZone       = "TimedStorage-Z-ByteHrs"
	efsUsageOneZoneIA     = "IATimedStorage-Z-ByteHrs"
	efsUsageElasticAccess = "ETDataAccess-Bytes"
	efsUsageIAAccess      = "IADataAccess-Bytes"
	efsUsageArchiveAccess = "ArchiveDataAccess-Bytes"
	efsUsageProvisionedTP = "ProvisionedTP-MiBpsHrs"
)

// EFS Price List identifiers.
const (
	unitMiBpsMonth           = "MiBps-Mo"
	unitGB                   = "GB"
	productFamilyStorage     = "Storage"
	productFamilyProvTP      = "Provisioned Throughput"
	efsAccessTypeRead        = "Read"
	efsAccessTypeWrite       = "Write"
	efsThroughputProvisioned = "Provisioned"
)

// efsUsageMatches reports whether a usagetype equals want once an optional
// region prefix such as "USE1-" is ignored. The dash boundary keeps
// "IATimedStorage-ByteHrs" from matching "TimedStorage-ByteHrs".
func efsUsageMatches(usagetype, want string) bool {
	return usagetype == want || strings.HasSuffix(usagetype, "-"+want)
}

// setEFSAccessRate stores rate in read or write depending on the access type.
func setEFSAccessRate(read, write *float64, isRead bool, rate float64) {
	if isRead {
		*read = rate
		return
	}
	*write = rate
}

// parseEFSPricing parses Amazon EFS pricing data.
// Returns the detected region and any parsing error.
//
// EFS pricing structure:
//   - Storage: productFamily="Storage", rates per GB-Mo keyed by usagetype
//     (Standard, IA, IA with Elastic Throughput, Archive, One Zone, One Zone IA)
//   - Storage data access: unit GB, accessType Read or Write, for Elastic
//     Throughput (ETDataAccess), IA and Archive
//   - Provisioned Throughput: throughputClass="Provisioned", unit MiBps-Mo
//
// The *-SmallFiles overhead SKUs are not matched because the usagetype
// comparison is exact.
func (c *Client) parseEFSPricing(data []byte) (string, error) { //nolint:gocognit,funlen
	var pricing awsPricing
	if err := json.Unmarshal(data, &pricing); err != nil {
		return "", fmt.Errorf("failed to parse EFS JSON: %w", err)
	}
	c.rememberPricing(ServiceEFS, pricing)

	if pricing.OfferCode != "AmazonEFS" {
		c.logger.Warn().
			Str("expected", "AmazonEFS").
			Str("actual", pricing.OfferCode).
			Msg("EFS pricing data has unexpected offerCode")
	}

	price := &EFSPrice{Currency: currencyUSD}
	var region string
	for sku, prod := range pricing.Products {
		attrs := prod.Attributes
		if region == "" && attrs["regionCode"] != "" {
			region = attrs["regionCode"]
		}
		if attrs["locationType"] != locationTypeAWSRegion {
			continue
		}
		rate, unit, found := getOnDemandPrice(&pricing, sku)
		if !found {
			continue
		}
		usage := attrs["usagetype"]

		switch prod.ProductFamily {
		case productFamilyStorage:
			switch unit {
			case unitGBMonth:
				switch {
				case efsUsageMatches(usage, efsUsageStandard):
					price.StandardGBMonth = rate
				case efsUsageMatches(usage, efsUsageIA):
					price.IAGBMonth = rate
				case efsUsageMatches(usage, efsUsageIAElastic):
					price.IAElasticGBMonth = rate
				case efsUsageMatches(usage, efsUsageArchive):
					price.ArchiveGBMonth = rate
				case efsUsageMatches(usage, efsUsageOneZone):
					price.OneZoneGBMonth = rate
				case efsUsageMatches(usage, efsUsageOneZoneIA):
					price.OneZoneIAGBMonth = rate
				}
			case unitGB:
				isRead := attrs["accessType"] == efsAccessTypeRead
				if !isRead && attrs["accessType"] != efsAccessTypeWrite {
					continue
				}
				switch {
				case efsUsageMatches(usage, efsUsageElasticAccess):
					setEFSAccessRate(&price.ElasticReadGB, &price.ElasticWriteGB, isRead, rate)
				case efsUsageMatches(usage, efsUsageIAAccess):
					setEFSAccessRate(&price.IAReadGB, &price.IAWriteGB, isRead, rate)
				case efsUsageMatches(usage, efsUsageArchiveAccess):
					setEFSAccessRate(&price.ArchiveReadGB, &price.ArchiveWriteGB, isRead, rate)
				}
			}
		case productFamilyProvTP:
			if attrs["throughputClass"] == efsThroughputProvisioned &&
				efsUsageMatches(usage, efsUsageProvisionedTP) && unit == unitMiBpsMonth {
				price.ProvisionedMiBpsMonth = rate
			}
		}
	}

	c.efsPricing = price
	return region, nil
}

// extractTieredPricing extracts tiered pricing from a SKU's price dimensions.
// AWS CloudWatch uses beginRange/endRange to define pricing tiers.
// Returns sorted tiers from lowest to highest upper bound.
func (c *Client) extractTieredPricing(data *awsPricing, sku string) []TierRate {
	termMap, ok := data.Terms["OnDemand"][sku]
	if !ok {
		return nil
	}

	var tiers []TierRate
	for _, term := range termMap {
		for _, dim := range term.PriceDimensions {
			amountStr, hasUSD := dim.PricePerUnit[currencyUSD]
			if !hasUSD {
				continue
			}
			rate, err := strconv.ParseFloat(amountStr, 64)
			if err != nil || rate == 0 {
				continue
			}

			// Parse endRange - "Inf" means unlimited
			var upperBound float64
			if dim.EndRange == "Inf" || dim.EndRange == "" {
				upperBound = math.MaxFloat64
			} else {
				upperBound, err = strconv.ParseFloat(dim.EndRange, 64)
				if err != nil {
					continue
				}
			}

			tiers = append(tiers, TierRate{
				UpTo: upperBound,
				Rate: rate,
			})
		}
	}

	// Sort by upper bound (ascending)
	sort.Slice(tiers, func(i, j int) bool {
		return tiers[i].UpTo < tiers[j].UpTo
	})

	return tiers
}

// Region returns the AWS region for this pricing data.
func (c *Client) Region() string {
	_ = c.init() // Ensure initialization
	return c.region
}

// Currency returns the currency code.
func (c *Client) Currency() string {
	_ = c.init() // Ensure initialization
	return c.currency
}

// EC2OnDemandPricePerHour returns hourly rate for an EC2 instance.
func (c *Client) EC2OnDemandPricePerHour(instanceType, os, tenancy string) (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "EC2").
				Str("instance_type", instanceType).
				Str("os", os).
				Str("tenancy", tenancy).
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}

	key := fmt.Sprintf("%s/%s/%s", instanceType, os, tenancy)
	price, found := c.ec2Index[key]
	if !found {
		return 0, false
	}
	return price.HourlyRate, true
}

// EBSPricePerGBMonth returns monthly rate per GB for an EBS volume.
func (c *Client) EBSPricePerGBMonth(volumeType string) (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "EBS").
				Str("volume_type", volumeType).
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}

	price, found := c.ebsIndex[volumeType]
	if !found {
		return 0, false
	}
	return price.RatePerGBMonth, true
}

// S3PricePerGBMonth returns monthly rate per GB for S3 storage.
func (c *Client) S3PricePerGBMonth(storageClass string) (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "S3").
				Str("storage_class", storageClass).
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}

	price, found := c.s3Index[storageClass]
	if !found {
		return 0, false
	}
	return price.RatePerGBMonth, true
}

// RDSInstancePrice returns the rate of the RDS instance variant that matches q.
// See PricingClient.RDSInstancePrice.
func (c *Client) RDSInstancePrice(q RDSInstanceQuery) (RDSInstanceRate, bool) {
	if err := c.init(); err != nil {
		return RDSInstanceRate{}, false
	}
	return SelectRDSInstanceRate(c.rdsInstanceIndex[q.InstanceType+"/"+q.Engine], q, c.rdsLicenseFees)
}

// RDSStoragePricePerGBMonth returns monthly rate per GB for RDS storage.
// volumeType: e.g., "gp2", "gp3", "io1", "standard". multiAZ selects the
// Multi-AZ rate, which covers both copies of each GB.
func (c *Client) RDSStoragePricePerGBMonth(volumeType string, multiAZ bool) (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "RDS_Storage").
				Str("volume_type", volumeType).
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}

	price, found := c.rdsStorageIndex[rdsStorageKey(volumeType, multiAZ)]
	if !found {
		return 0, false
	}
	return price.RatePerGBMonth, true
}

// EKSClusterPricePerHour returns hourly rate for EKS cluster control plane.
// extendedSupport: true for extended support pricing, false for standard support.
func (c *Client) EKSClusterPricePerHour(extendedSupport bool) (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "EKS").
				Bool("extended_support", extendedSupport).
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}

	if c.eksPricing == nil || c.eksPricing.StandardHourlyRate <= 0 {
		return 0, false
	}
	if !extendedSupport {
		return c.eksPricing.StandardHourlyRate, true
	}

	// The Price List extended-support row is a surcharge on every cluster hour.
	if c.eksPricing.ExtendedHourlyPremium <= 0 {
		return 0, false
	}
	return c.eksPricing.StandardHourlyRate + c.eksPricing.ExtendedHourlyPremium, true
}

// LambdaPricePerRequest returns the cost per request for AWS Lambda invocations.
// The rate is sourced from AWS Price List API product family "AWS Lambda" with
// group "AWS-Lambda-Requests". Standard pricing is $0.20 per 1 million requests
// ($0.0000002 per request) as of December 2025.
// Returns (price, true) if found, (0, false) if not found.
func (c *Client) LambdaPricePerRequest() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "Lambda").
				Str("metric", "Requests").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}

	if c.lambdaPricing == nil || c.lambdaPricing.RequestPrice == 0 {
		return 0, false
	}
	return c.lambdaPricing.RequestPrice, true
}

// LambdaPricePerGBSecond returns the cost per GB-second of compute duration.
// The rate is sourced from AWS Price List API product family "Serverless" with
// group "AWS-Lambda-Duration" (x86) or "AWS-Lambda-Duration-ARM" (arm64).
// This represents the compute cost based on allocated memory and execution time.
//
// Architecture pricing (as of December 2025):
//   - x86_64: ~$0.0000166667 per GB-second
//   - arm64:  ~$0.0000133334 per GB-second (~20% cheaper)
//
// arch parameter accepts: "x86_64", "arm64", "x86", "arm" (defaults to x86_64)
// Returns (price, true) if found, (0, false) if not found.
func (c *Client) LambdaPricePerGBSecond(arch string) (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "Lambda").
				Str("metric", "GB-Second").
				Str("architecture", arch).
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}

	if c.lambdaPricing == nil {
		return 0, false
	}

	// Normalize architecture string and select appropriate price
	switch strings.ToLower(arch) {
	case "arm64", "arm":
		if c.lambdaPricing.ARMGBSecondPrice > 0 {
			return c.lambdaPricing.ARMGBSecondPrice, true
		}
		// Fall back to x86 if ARM pricing not available
		if c.lambdaPricing.X86GBSecondPrice > 0 {
			return c.lambdaPricing.X86GBSecondPrice, true
		}
		return 0, false
	default:
		// x86_64, x86, or any unrecognized value defaults to x86
		if c.lambdaPricing.X86GBSecondPrice > 0 {
			return c.lambdaPricing.X86GBSecondPrice, true
		}
		return 0, false
	}
}

// DynamoDBOnDemandReadPrice returns the cost per read request unit.
// Returns (price, true) if found, (0, false) if not found.
func (c *Client) DynamoDBOnDemandReadPrice() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "DynamoDB").
				Str("metric", "OnDemandRead").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.dynamoDBPricing == nil || c.dynamoDBPricing.OnDemandReadPrice == 0 {
		return 0, false
	}
	return c.dynamoDBPricing.OnDemandReadPrice, true
}

// DynamoDBOnDemandWritePrice returns the cost per write request unit.
// Returns (price, true) if found, (0, false) if not found.
func (c *Client) DynamoDBOnDemandWritePrice() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "DynamoDB").
				Str("metric", "OnDemandWrite").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.dynamoDBPricing == nil || c.dynamoDBPricing.OnDemandWritePrice == 0 {
		return 0, false
	}
	return c.dynamoDBPricing.OnDemandWritePrice, true
}

// DynamoDBStoragePricePerGBMonth returns the monthly rate per GB for table storage.
// Returns (price, true) if found, (0, false) if not found.
func (c *Client) DynamoDBStoragePricePerGBMonth() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "DynamoDB").
				Str("metric", "Storage").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.dynamoDBPricing == nil || c.dynamoDBPricing.StoragePrice == 0 {
		return 0, false
	}
	return c.dynamoDBPricing.StoragePrice, true
}

// DynamoDBProvisionedRCUPrice returns the cost per RCU-hour.
// Returns (price, true) if found, (0, false) if not found.
func (c *Client) DynamoDBProvisionedRCUPrice() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "DynamoDB").
				Str("metric", "ProvisionedRCU").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.dynamoDBPricing == nil || c.dynamoDBPricing.ProvisionedRCUPrice == 0 {
		return 0, false
	}
	return c.dynamoDBPricing.ProvisionedRCUPrice, true
}

// DynamoDBProvisionedWCUPrice returns the cost per WCU-hour.
// Returns (price, true) if found, (0, false) if not found.
func (c *Client) DynamoDBProvisionedWCUPrice() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "DynamoDB").
				Str("metric", "ProvisionedWCU").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.dynamoDBPricing == nil || c.dynamoDBPricing.ProvisionedWCUPrice == 0 {
		return 0, false
	}
	return c.dynamoDBPricing.ProvisionedWCUPrice, true
}

// ALBPricePerHour returns the fixed hourly rate for an Application Load Balancer.
func (c *Client) ALBPricePerHour() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "ELB").
				Str("lb_type", "ALB").
				Str("metric", "FixedHourly").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.elbPricing == nil || c.elbPricing.ALBHourlyRate == 0 {
		return 0, false
	}
	return c.elbPricing.ALBHourlyRate, true
}

// ALBPricePerLCU returns the cost per LCU-hour for an Application Load Balancer.
func (c *Client) ALBPricePerLCU() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "ELB").
				Str("lb_type", "ALB").
				Str("metric", "LCU").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.elbPricing == nil || c.elbPricing.ALBLCURate == 0 {
		return 0, false
	}
	return c.elbPricing.ALBLCURate, true
}

// NLBPricePerHour returns the fixed hourly rate for a Network Load Balancer.
func (c *Client) NLBPricePerHour() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "ELB").
				Str("lb_type", "NLB").
				Str("metric", "FixedHourly").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.elbPricing == nil || c.elbPricing.NLBHourlyRate == 0 {
		return 0, false
	}
	return c.elbPricing.NLBHourlyRate, true
}

// NLBPricePerNLCU returns the cost per NLCU-hour for a Network Load Balancer.
func (c *Client) NLBPricePerNLCU() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "ELB").
				Str("lb_type", "NLB").
				Str("metric", "NLCU").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.elbPricing == nil || c.elbPricing.NLBNLCURate == 0 {
		return 0, false
	}
	return c.elbPricing.NLBNLCURate, true
}

// NATGatewayPrice returns the pricing for a NAT Gateway.
func (c *Client) NATGatewayPrice() (*NATGatewayPrice, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "NATGateway").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return nil, false
	}
	if c.natGatewayPricing == nil || c.natGatewayPricing.HourlyRate == 0 {
		return nil, false
	}
	return c.natGatewayPricing, true
}

// CloudWatchLogsIngestionTiers returns the tiered pricing for CloudWatch log ingestion.
// Returns (tiers, true) if found, (nil, false) if not found.
func (c *Client) CloudWatchLogsIngestionTiers() ([]TierRate, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "CloudWatch").
				Str("metric", "LogsIngestionTiers").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return nil, false
	}
	if c.cloudWatchPricing == nil || len(c.cloudWatchPricing.LogsIngestionTiers) == 0 {
		return nil, false
	}
	// Return a copy to prevent callers from modifying shared pricing data
	result := make([]TierRate, len(c.cloudWatchPricing.LogsIngestionTiers))
	copy(result, c.cloudWatchPricing.LogsIngestionTiers)
	return result, true
}

// CloudWatchLogsStoragePrice returns the per-GB-month rate for CloudWatch log storage.
// Returns (price, true) if found, (0, false) if not found.
func (c *Client) CloudWatchLogsStoragePrice() (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "CloudWatch").
				Str("metric", "LogsStorage").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}
	if c.cloudWatchPricing == nil || c.cloudWatchPricing.LogsStorageRate == 0 {
		return 0, false
	}
	return c.cloudWatchPricing.LogsStorageRate, true
}

// CloudWatchMetricsTiers returns the tiered pricing for CloudWatch custom metrics.
// Returns (tiers, true) if found, (nil, false) if not found.
func (c *Client) CloudWatchMetricsTiers() ([]TierRate, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "CloudWatch").
				Str("metric", "MetricsTiers").
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return nil, false
	}
	if c.cloudWatchPricing == nil || len(c.cloudWatchPricing.MetricsTiers) == 0 {
		return nil, false
	}
	// Return a copy to prevent callers from modifying shared pricing data
	result := make([]TierRate, len(c.cloudWatchPricing.MetricsTiers))
	copy(result, c.cloudWatchPricing.MetricsTiers)
	return result, true
}

// ElastiCacheOnDemandPricePerHour returns the hourly rate for an ElastiCache cache node.
//
// Parameters:
//   - instanceType: The cache node type (e.g., "cache.m5.large", "cache.t3.micro")
//   - engine: The cache engine, case-insensitive ("redis", "memcached", "valkey")
//
// Engine names are normalized to AWS canonical format:
//   - "redis", "Redis", "REDIS" -> "Redis"
//   - "memcached", "Memcached" -> "Memcached"
//   - "valkey", "Valkey" -> "Valkey"
//
// Returns (price, true) if found, (0, false) if not found. or engine unknown.
func (c *Client) ElastiCacheOnDemandPricePerHour(instanceType, engine string) (float64, bool) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		if elapsed > 50*time.Millisecond {
			c.logger.Warn().
				Str("resource_type", "ElastiCache").
				Str("instance_type", instanceType).
				Str("engine", engine).
				Dur("elapsed", elapsed).
				Msg("pricing lookup took too long")
		}
	}()

	if err := c.init(); err != nil {
		return 0, false
	}

	// Normalize engine name to AWS canonical format
	normalizedEngine, ok := elasticacheEngineNormalization[strings.ToLower(engine)]
	if !ok {
		// Unknown engine - return not found
		return 0, false
	}

	// Build index key: "instanceType:engine"
	key := fmt.Sprintf("%s:%s", instanceType, normalizedEngine)
	price, found := c.elasticacheIndex[key]
	if !found {
		return 0, false
	}
	return price.HourlyRate, true
}

// isStandardEBSStorage reports whether an EBS Storage product carries the
// list rate for a Single-AZ volume in the region. AWS also publishes Multi-AZ
// gp3 and io2 storage (ebsAzConfiguration "multi-az-1", billed at 2x) and
// ".tier2" rates for gp3a and io2a consumed storage over 500 GB under the same
// volumeApiName. Offers published before Multi-AZ EBS omit ebsAzConfiguration.
func isStandardEBSStorage(attrs map[string]string) bool {
	if attrs["locationType"] != locationTypeAWSRegion {
		return false
	}
	if az := attrs["ebsAzConfiguration"]; az != "" && az != "single-az" {
		return false
	}
	return !strings.Contains(attrs["usagetype"], ".tier")
}

// isStandardCacheNodeUsage reports whether an ElastiCache usagetype is a
// standard on-demand node: "NodeUsage:<type>" in us-east-1, or
// "<REGION>-NodeUsage:<type>" elsewhere (e.g. "USW2-NodeUsage:cache.t3.micro").
// Variants insert a qualifier before "NodeUsage" ("USE1-ExtendedSupportYr3-",
// "USE1-SyncDurability-", "USW2-Outpost-") and are rejected.
func isStandardCacheNodeUsage(usageType string) bool {
	prefix, _, found := strings.Cut(usageType, ":")
	if !found {
		return false
	}
	parts := strings.Split(prefix, "-")
	return parts[len(parts)-1] == "NodeUsage" && len(parts) <= 2
}

// EFSPrice returns the storage, throughput, and data access rates for Amazon EFS.
func (c *Client) EFSPrice() (*EFSPrice, bool) {
	if err := c.init(); err != nil {
		return nil, false
	}
	if c.efsPricing == nil || c.efsPricing.StandardGBMonth == 0 {
		return nil, false
	}
	return c.efsPricing, true
}
