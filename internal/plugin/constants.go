// Package plugin provides the CostSourceService gRPC implementation for AWS public pricing.
package plugin

// providerAWS is the constant identifier for the AWS provider.
const providerAWS = "aws"

// Service type constants used across the plugin for routing, detection, and classification.
const (
	serviceEC2          = "ec2"
	serviceEBS          = "ebs"
	serviceS3           = "s3"
	serviceRDS          = "rds"
	serviceEKS          = "eks"
	serviceEKSNodeGroup = "eksnodegroup"

	serviceEKSAddon                   = "eksaddon"
	serviceEKSAccessEntry             = "eksaccessentry"
	serviceEKSAccessPolicyAssociation = "eksaccesspolicyassociation"
	serviceEKSPodIdentityAssociation  = "ekspodidentityassociation"
	serviceEKSIdentityProviderConfig  = "eksidentityproviderconfig"
	serviceEKSFargateProfile          = "eksfargateprofile"
	serviceLambda                     = "lambda"
	serviceLambdaWebFunction          = "lambdawebfunction"
	serviceDynamoDB                   = "dynamodb"
	serviceELB                        = "elb"
	serviceALB                        = "alb"
	serviceNLB                        = "nlb"
	serviceCloudWatch                 = "cloudwatch"
	serviceElastiCache                = "elasticache"
	serviceNATGW                      = "natgw"
	serviceIAM                        = "iam"
	serviceLaunchTmpl                 = "launchtemplate"
	serviceLaunchConfig               = "launchconfiguration"
	serviceASG                        = "asg"
	serviceFargate                    = "fargate"
	serviceECSTaskDef                 = "ecstaskdefinition"
	serviceECSCluster                 = "ecscluster"
	arnECSCluster                     = "cluster"

	serviceEFS            = "efs"
	serviceEFSMountTarget = "efsmounttarget"
	serviceEFSAccessPoint = "efsaccesspoint"
)

// Default values for EC2 attributes.
const (
	defaultOS      = "Linux"
	defaultTenancy = "Shared"
)

// Architecture constants.
const (
	archX86 = "x86_64"
	archARM = "arm"
)

// archARM64 is the full ARM64 architecture string used in Lambda tags.
const archARM64 = "arm64"

// currencyUSD is the currency code for all AWS public pricing data.
const currencyUSD = "USD"

// carbonUnitGCO2e is the unit for carbon footprint impact metrics (grams CO2 equivalent).
const carbonUnitGCO2e = "gCO2e"

// EBS/RDS storage volume types referenced in estimation and recommendation logic.
const (
	volumeTypeGP2 = "gp2"
	volumeTypeGP3 = "gp3"
)

// RDS engine identifiers in canonical lowercase form, as used in tags and pricing lookups.
const (
	rdsEngineMySQL            = "mysql"
	rdsEnginePostgres         = "postgres"
	rdsEnginePostgreSQL       = "postgresql"
	rdsEngineMariaDB          = "mariadb"
	rdsEngineOracle           = "oracle"
	rdsEngineSQLServer        = "sqlserver"
	rdsEngineAuroraMySQL      = "aurora-mysql"
	rdsEngineAuroraPostgreSQL = "aurora-postgresql"
)

// skuLogs is the CloudWatch logs SKU identifier.
const skuLogs = "logs"

// skuMetrics is the CloudWatch custom metrics SKU identifier.
const skuMetrics = "metrics"

// skuCombined is the CloudWatch combined (logs + metrics) SKU identifier.
const skuCombined = "combined"

// serviceSecurityGroup is the canonical name for security group zero-cost resources.
const serviceSecurityGroup = "securitygroup"

// serviceSubnet is the canonical name for subnet zero-cost resources.
const serviceSubnet = "subnet"

// serviceVPC is the canonical name for VPC zero-cost resources.
const serviceVPC = "vpc"

// serviceEIP is the canonical name for Elastic IP addresses (public IPv4), which AWS bills hourly.
const serviceEIP = "eip"

// serviceAddressAssoc is the canonical name for Elastic IP association zero-cost resources.
// It is not named after "EIP" because gosec G101 matches "pass" inside "EIPAssoc".
const serviceAddressAssoc = "eipassociation"

// serviceInternetGateway is the canonical name for internet gateway zero-cost resources.
const serviceInternetGateway = "internetgateway"

// serviceRouteTable is the canonical name for route table zero-cost resources.
const serviceRouteTable = "routetable"

// serviceRouteTableAssoc is the canonical name for route table association zero-cost resources.
const serviceRouteTableAssoc = "routetableassociation"

// serviceRoute is the canonical name for route zero-cost resources.
const serviceRoute = "route"

// PricingNotFoundTemplate is the standard message template for missing pricing data.
// Use with fmt.Sprintf to format specific resource details.
//
// Example: fmt.Sprintf(PricingNotFoundTemplate, "EC2 instance type", "t3.micro")
// Result: "EC2 instance type \"t3.micro\" not found in pricing data".
const PricingNotFoundTemplate = "%s %q not found in pricing data"

// PricingUnavailableTemplate is the standard message template for region-level pricing unavailability.
// Use with fmt.Sprintf to format service and region.
//
// Example: fmt.Sprintf(PricingUnavailableTemplate, "CloudWatch", "ap-northeast-3")
// Result: "CloudWatch pricing data not available for region ap-northeast-3".
const PricingUnavailableTemplate = "%s pricing data not available for region %s"

// Hours per month for production and development modes.
const (
	HoursPerMonthProd = 730 // Production: 24 hours/day * 30 days
	HoursPerMonthDev  = 160 // Development: 8 hours/day * 5 days/week * 4 weeks
)

// RelationshipAttachedTo represents a direct attachment relationship (EBS → EC2).
const RelationshipAttachedTo = "attached_to"

// RelationshipWithin represents a containment relationship (RDS → VPC).
const RelationshipWithin = "within"

// RelationshipManagedBy represents a management relationship (ELB → EC2).
const RelationshipManagedBy = "managed_by"

// ZeroCostServices is the canonical set of AWS resource types that have no direct charges.
// These resources (VPC, Security Groups, Subnets, Internet Gateways, Route Tables, Routes) are
// "free tier" networking infrastructure.
// Use IsZeroCostService() for membership checks.
//
// When adding new zero-cost resources:
// 1. Add the canonical service name here
// 2. Add the Pulumi pattern to ZeroCostPulumiPatterns below, OR implement dedicated prefix matching in normalizeResourceType().
var ZeroCostServices = map[string]bool{
	serviceVPC:           true,
	serviceSecurityGroup: true,
	serviceSubnet:        true,
	serviceIAM:           true,
	serviceLaunchTmpl:    true,
	serviceLaunchConfig:  true,
	serviceECSTaskDef:    true,
	serviceECSCluster:    true,

	serviceEFSMountTarget: true,
	serviceEFSAccessPoint: true,

	serviceEKSAddon:                   true,
	serviceEKSAccessEntry:             true,
	serviceEKSAccessPolicyAssociation: true,
	serviceEKSPodIdentityAssociation:  true,
	serviceEKSIdentityProviderConfig:  true,
	serviceEKSFargateProfile:          true,

	serviceInternetGateway: true,
	serviceRouteTable:      true,
	serviceRouteTableAssoc: true,
	serviceRoute:           true,
	serviceAddressAssoc:    true,
}

// ZeroCostPulumiPatterns maps Pulumi resource type path segments to canonical service names.
// Used by normalizeResourceType() to detect zero-cost resources from Pulumi format.
// Example: "ec2/vpc" in "aws:ec2/vpc:Vpc" maps to "vpc".
var ZeroCostPulumiPatterns = map[string]string{
	"ec2/vpc":                 serviceVPC,
	"ec2/securitygroup":       serviceSecurityGroup,
	"ec2/subnet":              serviceSubnet,
	"ec2/launchtemplate":      serviceLaunchTmpl,
	"ec2/launchconfiguration": serviceLaunchConfig,
	"ecs/taskdefinition":      serviceECSTaskDef,
	"ecs/cluster":             serviceECSCluster,

	"efs/mounttarget": serviceEFSMountTarget,
	"efs/accesspoint": serviceEFSAccessPoint,

	"eks/addon":                   serviceEKSAddon,
	"eks/accessentry":             serviceEKSAccessEntry,
	"eks/accesspolicyassociation": serviceEKSAccessPolicyAssociation,
	"eks/podidentityassociation":  serviceEKSPodIdentityAssociation,
	"eks/identityproviderconfig":  serviceEKSIdentityProviderConfig,
	"eks/fargateprofile":          serviceEKSFargateProfile,

	"ec2/internetgateway":       serviceInternetGateway,
	"ec2/routetable":            serviceRouteTable,
	"ec2/routetableassociation": serviceRouteTableAssoc,
	"ec2/route":                 serviceRoute,
	"ec2/eipassociation":        serviceAddressAssoc,
}

const natGatewayModule = "natgateway"

// classicPricedPaths maps a canonical service to the classic aws: type paths its estimator prices.
// A path is lowercase "<module>/<resource>" with no ":Type" suffix; it always contains a slash, so it
// can never match a bare type name such as the "NatGateway" in "aws:ec2:NatGateway". Every other type in a module
// (lb/listener, ec2/volumeAttachment, dynamodb/tableItem, ...) is unsupported.
var classicPricedPaths = map[string][]string{
	serviceEC2:         {"ec2/instance"},
	serviceEBS:         {"ec2/volume", "ebs/volume"},
	serviceRDS:         {"rds/instance", "rds/cluster", "rds/clusterinstance"},
	serviceLambda:      {"lambda/function", "lambda/callbackfunction"},
	serviceDynamoDB:    {"dynamodb/table"},
	serviceNATGW:       {"ec2/natgateway"},
	serviceCloudWatch:  {"cloudwatch/loggroup", "cloudwatch/logstream", "cloudwatch/metricalarm"},
	serviceElastiCache: {"elasticache/cluster", "elasticache/replicationgroup"},
	serviceELB:         {"lb/loadbalancer", "alb/loadbalancer", "nlb/loadbalancer", "elb/loadbalancer"},
	serviceASG:         {"autoscaling/group"},
}

// legacyServiceForms maps the short "aws:<module>:<Type>" spelling to its canonical service.
// The short form names no sub-type path, so it keeps the module-level meaning it has always had.
var legacyServiceForms = map[string]string{
	serviceEC2:         serviceEC2,
	serviceEBS:         serviceEBS,
	serviceRDS:         serviceRDS,
	serviceLambda:      serviceLambda,
	serviceDynamoDB:    serviceDynamoDB,
	natGatewayModule:   serviceNATGW,
	serviceNATGW:       serviceNATGW,
	serviceCloudWatch:  serviceCloudWatch,
	serviceElastiCache: serviceElastiCache,
	serviceEFS:         serviceEFS,
	"lb":               serviceELB,
	serviceALB:         serviceELB,
	serviceNLB:         serviceELB,
}

// IsZeroCostService returns true if the canonical service name has no direct AWS charges.
func IsZeroCostService(service string) bool {
	return ZeroCostServices[service]
}
