package pricing

// awsPricing represents the structure of the official AWS Price List API JSON response.
// It contains metadata, products catalog, and pricing terms.
type awsPricing struct {
	FormatVersion   string                                `json:"formatVersion"`
	Disclaimer      string                                `json:"disclaimer"`
	OfferCode       string                                `json:"offerCode"`
	Version         string                                `json:"version"`
	PublicationDate string                                `json:"publicationDate"`
	Products        map[string]product                    `json:"products"`
	Terms           map[string]map[string]map[string]term `json:"terms"` // Type -> SKU -> OfferTermCode -> Term
}

// product represents an AWS product entry in the pricing data.
// Each product has a SKU, family classification, and attributes.
type product struct {
	Sku           string            `json:"sku"`
	ProductFamily string            `json:"productFamily"`
	Attributes    map[string]string `json:"attributes"`
}

// term represents a pricing term offer (e.g., OnDemand, Reserved).
// Contains offer details and associated price dimensions.
type term struct {
	OfferTermCode   string                    `json:"offerTermCode"`
	Sku             string                    `json:"sku"`
	EffectiveDate   string                    `json:"effectiveDate"`
	PriceDimensions map[string]priceDimension `json:"priceDimensions"`
}

// priceDimension represents a specific pricing dimension within a term.
// Contains rate information, unit of measure, and price per unit by currency.
type priceDimension struct {
	RateCode     string            `json:"rateCode"`
	Description  string            `json:"description"`
	BeginRange   string            `json:"beginRange"`
	EndRange     string            `json:"endRange"`
	Unit         string            `json:"unit"`
	PricePerUnit map[string]string `json:"pricePerUnit"` // Currency -> Amount (string)
	AppliesTo    []string          `json:"appliesTo"`
}

// ec2Price represents the hourly compute cost for EC2 instances.
// Distilled from raw AWS pricing JSON for fast lookups.
type ec2Price struct {
	Unit       string
	HourlyRate float64
	Currency   string
}

// ebsPrice represents the per-GB-month storage cost for EBS volumes.
// Distilled from raw AWS pricing JSON for fast lookups.
type ebsPrice struct {
	Unit           string
	RatePerGBMonth float64
	Currency       string
}

// s3Price represents the per-GB-month storage cost for S3 buckets.
// Distilled from raw AWS pricing JSON for fast lookups.
type s3Price struct {
	Unit           string
	RatePerGBMonth float64
	Currency       string
}

// Price List licenseModel values for RDS instance rows.
const (
	RDSLicenseIncluded    = "License included"
	RDSLicenseBYOL        = "Bring your own license"
	RDSLicenseBYOM        = "Bring your own media"
	RDSLicenseMarketplace = "Marketplace"
)

// RDSInstanceVariant is one eligible "Database Instance" Price List row for an
// instance class and engine. AWS publishes a Single-AZ and usually a Multi-AZ
// row, and for Oracle, SQL Server and Db2 one of each per license model and
// edition; the index keeps all of them.
type RDSInstanceVariant struct {
	// MultiAZ is true for a "Multi-AZ" row (a primary and one standby) and
	// false for a "Single-AZ" row. HourlyRate covers every node of the row.
	MultiAZ bool
	// LicenseModel is the Price List licenseModel, for example
	// "License included" or "Bring your own license".
	LicenseModel string
	// Edition is the Price List databaseEdition, for example "Standard Two".
	// It is empty for engines without editions.
	Edition string
	// Rank is the default preference from rdsInstanceVariantRank; lower wins.
	Rank int
	// HourlyRate is the on-demand USD rate per instance hour.
	HourlyRate float64
	// VCPU is the row's vcpu attribute, 0 when it is not a positive integer.
	// It counts one node, also on a Multi-AZ row.
	// It varies by engine for some classes (SQL Server reports fewer vCPUs
	// than MySQL from 2xlarge up on several Intel classes).
	VCPU int
	// SKU is the Price List product SKU, the last tie-break.
	SKU string
	// Unbundled is true for rows with unbundledLicensing "TRUE": the SQL
	// Server license is billed separately from this instance rate.
	Unbundled bool
	// Operation is the row's operation ("CreateDBInstance:0012"), which keys
	// its SQL Server and Windows license fees in AmazonRDSOCPULicenseFees.
	Operation string
	// WindowsMultiplier is the row's windowslicensemultiplier, 1 when absent
	// or invalid.
	WindowsMultiplier float64
	// InstanceUsage is true for an instance-hour row ("InstanceUsage:", or
	// "Multi-AZUsage:" and "MirrorUsage:" for Multi-AZ). AWS repeats most
	// rows with usage type "UnusedBox:" at the same rate but without the
	// unbundledLicensing flag, so selection prefers the InstanceUsage row.
	InstanceUsage bool
}

// RDSLicenseFee is the per-vCPU-hour license charge AWS bills separately on
// an unbundled SQL Server class, from the AmazonRDSOCPULicenseFees offer.
type RDSLicenseFee struct {
	// SQLServerPerVCPUHour is the SQL Server license rate; 0 for bring your
	// own media and Developer editions, which pay only the Windows fee.
	SQLServerPerVCPUHour float64
	// WindowsPerVCPUHour is the Windows license rate. In RDSInstanceRate it
	// already includes the row's Windows license multiplier.
	WindowsPerVCPUHour float64
}

// RDSInstanceQuery selects an RDS instance variant. Empty Edition or
// LicenseModel fields match any variant, and the default rank decides.
type RDSInstanceQuery struct {
	// InstanceType is the RDS class, for example "db.m5.large".
	InstanceType string
	// Engine is the Price List databaseEngine, for example "SQL Server".
	Engine string
	// Edition is the Price List databaseEdition to require, or "".
	Edition string
	// LicenseModel is the Price List licenseModel to require, or "".
	LicenseModel string
	// MultiAZ requires a Multi-AZ row when true and a Single-AZ row when
	// false. Neither is ever returned in place of the other.
	MultiAZ bool
}

// RDSInstanceRate is the price of the RDS instance variant a query selected.
type RDSInstanceRate struct {
	// HourlyRate is the instance rate from the selected row.
	HourlyRate float64
	// VCPU is the selected row's vCPU count, 0 when unknown.
	VCPU int
	// Edition is the selected row's databaseEdition.
	Edition string
	// LicenseModel is the selected row's licenseModel.
	LicenseModel string
	// Unbundled is true when the selected row bills the license separately.
	Unbundled bool
	// BYOLHourly is the rate of the most preferred bring-your-own-license row
	// with the selected row's edition and deployment, 0 when there is none. The difference
	// from a License included HourlyRate is the license share.
	BYOLHourly float64
	// AlternativeModels is the number of distinct license models sold for the
	// class, engine, and selected edition. Above 1, a query without a
	// LicenseModel chose one of several models by the default preference.
	AlternativeModels int
	// LicenseHourly is the separately billed license charge per hour for an
	// unbundled row: VCPU x (SQL Server + Windows x multiplier). It is 0 for
	// a bundled row, whose HourlyRate already includes the license.
	LicenseHourly float64
	// LicenseFee is the per-vCPU-hour rate behind LicenseHourly.
	LicenseFee RDSLicenseFee
	// LicenseMissing is true for an unbundled row whose license charge could
	// not be resolved (no rate for its operation, or no vCPU count).
	LicenseMissing bool
}

// ExtendedSupportYear is an AWS extended support pricing year bucket.
type ExtendedSupportYear string

const (
	// ExtendedSupportYears1To2 is the rate for the first two years of extended
	// support (Price List "Year 1, Year 2" for RDS, "Yr1_Yr2" for ElastiCache).
	ExtendedSupportYears1To2 ExtendedSupportYear = "1-2"
	// ExtendedSupportYear3 is the rate for the third year of extended support
	// (Price List "Year 3" for RDS, "Yr3" for ElastiCache).
	ExtendedSupportYear3 ExtendedSupportYear = "3"
)

// RDSExtendedSupportRate is the RDS extended support fee for one engine major
// version and pricing year.
type RDSExtendedSupportRate struct {
	// MajorVersion is the published engine major version that matched the
	// requested engine version, for example "8.0" or "11".
	MajorVersion string
	// PerVCPUHour is the fee in USD per vCPU per hour.
	PerVCPUHour float64
}

// rdsStoragePrice represents the per-GB-month cost for RDS storage.
type rdsStoragePrice struct {
	Unit           string
	RatePerGBMonth float64
	Currency       string
}

// eksPrice represents the hourly cost for EKS cluster control plane.
// EKS offers two support tiers with different pricing:
//   - Standard support: ~$0.10/cluster-hour
//   - Extended support: standard price plus ~$0.50/cluster-hour
type eksPrice struct {
	Unit                  string
	StandardHourlyRate    float64 // Standard support hourly rate
	ExtendedHourlyPremium float64 // Extended support surcharge per cluster-hour
	Currency              string
}

// lambdaPrice holds the regional pricing configuration for AWS Lambda.
// Derived from AWS Pricing API product families "Serverless" and "AWS Lambda".
// Lambda pricing varies by architecture (x86 vs ARM/Graviton2), with ARM being
// approximately 20% cheaper for compute duration.
type lambdaPrice struct {
	// RequestPrice is the cost per request (same for both architectures).
	// Source: Product Family "AWS Lambda", Group "AWS-Lambda-Requests"
	// Typical rate: $0.20 per 1M requests ($0.0000002 per request)
	RequestPrice float64

	// X86GBSecondPrice is the cost per GB-second for x86_64 architecture.
	// Source: Product Family "Serverless", Group "AWS-Lambda-Duration"
	// Typical rate: ~$0.0000166667 per GB-second
	X86GBSecondPrice float64

	// ARMGBSecondPrice is the cost per GB-second for arm64 (Graviton2) architecture.
	// Source: Product Family "Serverless", Group "AWS-Lambda-Duration-ARM"
	// Typical rate: ~$0.0000133334 per GB-second (~20% cheaper than x86)
	ARMGBSecondPrice float64

	// Currency code (e.g., "USD")
	Currency string
}

// dynamoDBPrice holds the regional pricing configuration for Amazon DynamoDB.
// Derived from AWS Pricing API for service AmazonDynamoDB.
type dynamoDBPrice struct {
	// OnDemandReadPrice is the cost per read request unit.
	// Source: Product Family "Amazon DynamoDB PayPerRequest Throughput", Group "DDB-ReadUnits"
	OnDemandReadPrice float64

	// OnDemandWritePrice is the cost per write request unit.
	// Source: Product Family "Amazon DynamoDB PayPerRequest Throughput", Group "DDB-WriteUnits"
	OnDemandWritePrice float64

	// ProvisionedRCUPrice is the cost per RCU-hour.
	// Source: Product Family "Provisioned IOPS", UsageType containing "ReadCapacityUnit"
	ProvisionedRCUPrice float64

	// ProvisionedWCUPrice is the cost per WCU-hour.
	// Source: Product Family "Provisioned IOPS", UsageType containing "WriteCapacityUnit"
	ProvisionedWCUPrice float64

	// StoragePrice is the cost per GB-month of table storage.
	// Source: Product Family "Database Storage", UsageType containing "TimedStorage-ByteHrs"
	StoragePrice float64

	// Currency code (e.g., "USD")
	Currency string
}

// elbPrice represents the regional pricing for Elastic Load Balancers (ALB and NLB).
// Derived from AWS Pricing API for service AWSELB.
type elbPrice struct {
	// ALBHourlyRate is the fixed hourly cost for an Application Load Balancer.
	ALBHourlyRate float64
	// ALBLCURate is the cost per LCU-hour for an Application Load Balancer.
	ALBLCURate float64
	// NLBHourlyRate is the fixed hourly cost for a Network Load Balancer.
	NLBHourlyRate float64
	// NLBNLCURate is the cost per NLCU-hour for a Network Load Balancer.
	NLBNLCURate float64
	// Currency is the pricing currency (e.g., "USD").
	Currency string
}

// NATGatewayPrice represents the regional pricing for VPC NAT Gateways.
// Derived from AWS Pricing API for service AmazonVPC.
type NATGatewayPrice struct {
	// HourlyRate is the fixed hourly cost for a NAT Gateway.
	// Source: Product Family "NAT Gateway", usageType containing "NatGateway-Hours"
	HourlyRate float64

	// DataProcessingRate is the cost per GB of data processed.
	// Source: Product Family "NAT Gateway", usageType containing "NatGateway-Bytes"
	DataProcessingRate float64

	// Currency code (e.g., "USD")
	Currency string

	// Offer is the embedded file that supplied this price: ServiceEC2 or ServiceVPC.
	// selectNATGatewayPrice keeps the offer of the price it selects.
	Offer string
}

// PricingMetadata is the AWS Price List header captured while a service file
// is parsed. Callers use it as a freshness stamp. It is not a second decode
// of the embedded JSON.
type PricingMetadata struct {
	// FormatVersion is the Price List format, usually "aws_v1".
	FormatVersion string
	// Version is the AWS pricing data version (timestamp-based, e.g., "20251218235654").
	// Fallback embeds use "fallback".
	Version string
	// PublicationDate is the RFC3339 timestamp when AWS published this pricing data.
	PublicationDate string
	// OfferCode identifies the AWS service (e.g., "AmazonEC2", "AWSELB").
	OfferCode string
}

// TierRate represents a single tier in AWS's tiered pricing structure.
// Used for services with volume-based pricing like CloudWatch logs and metrics.
type TierRate struct {
	// UpTo is the upper bound of this tier in GB (for logs) or count (for metrics).
	// Use math.MaxFloat64 for the final tier with no upper bound.
	UpTo float64
	// Rate is the price per unit ($/GB for logs, $/metric for metrics).
	Rate float64
}

// elasticacheInstancePrice represents the hourly cost for an ElastiCache cache node.
// This is the primary pricing unit for ElastiCache - all cost calculations multiply
// this rate by node count and hours (730 per month).
// Derived from AWS Pricing API for service AmazonElastiCache, Product Family "Cache Instance".
type elasticacheInstancePrice struct {
	// Unit is the billing unit, expected to be "Hrs" for hourly pricing.
	Unit string
	// HourlyRate is the on-demand cost per hour in USD.
	HourlyRate float64
	// Currency is the pricing currency (e.g., "USD").
	Currency string
}

// cloudWatchPrice holds the regional pricing configuration for Amazon CloudWatch.
// Derived from AWS Pricing API for service AmazonCloudWatch.
type cloudWatchPrice struct {
	// LogsIngestionTiers contains tiered pricing for log ingestion.
	// AWS uses volume-based tiers: first 10TB @ $0.50, next 20TB @ $0.25, etc.
	// Source: Product Family "Data Payload", usageType containing "DataProcessing-Bytes"
	LogsIngestionTiers []TierRate

	// LogsStorageRate is the flat rate per GB-month for stored logs.
	// Source: Product Family "Storage Snapshot", usageType containing "TimedStorage-ByteHrs"
	LogsStorageRate float64

	// MetricsTiers contains tiered pricing for custom metrics.
	// AWS uses volume-based tiers: first 10k @ $0.30, next 240k @ $0.10, etc.
	// Source: Product Family "Metric", usageType containing "MetricMonitorUsage"
	MetricsTiers []TierRate

	// Currency code (e.g., "USD")
	Currency string
}

// EFSPrice represents the regional pricing for Amazon EFS file systems.
// Derived from AWS Pricing API for service AmazonEFS. A zero rate means the
// price was not found in the embedded data.
type EFSPrice struct {
	// StandardGBMonth is the Standard (General Purpose) storage rate per GB-month.
	StandardGBMonth float64
	// IAGBMonth is the Infrequent Access storage rate per GB-month.
	IAGBMonth float64
	// IAElasticGBMonth is the Infrequent Access rate with Elastic Throughput
	// (storageClass "Infrequent Access-ET").
	IAElasticGBMonth float64
	// ArchiveGBMonth is the Archive storage rate per GB-month.
	ArchiveGBMonth float64
	// OneZoneGBMonth is the One Zone Standard storage rate per GB-month.
	OneZoneGBMonth float64
	// OneZoneIAGBMonth is the One Zone Infrequent Access rate per GB-month.
	OneZoneIAGBMonth float64
	// ProvisionedMiBpsMonth is the Provisioned Throughput rate per MiB/s-month.
	ProvisionedMiBpsMonth float64
	// ElasticReadGB and ElasticWriteGB are the Elastic Throughput data access rates per GB.
	ElasticReadGB  float64
	ElasticWriteGB float64
	// IAReadGB and IAWriteGB are the Infrequent Access data access rates per GB.
	IAReadGB  float64
	IAWriteGB float64
	// ArchiveReadGB and ArchiveWriteGB are the Archive data access rates per GB.
	ArchiveReadGB  float64
	ArchiveWriteGB float64
	// Currency code (e.g., "USD")
	Currency string
}
