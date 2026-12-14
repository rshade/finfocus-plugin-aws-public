// Package typeregistry holds the Terraform-to-Pulumi resource type table that
// FinFocus AWS plugins serve through the finfocus-spec ResolveResourceTypes RPC.
//
// Core sends Terraform resource types (e.g., "aws_instance"), including the
// names it reads back out of bridged Pulumi HCL tokens, and asks a plugin with
// the resolve_resource_types capability to translate them into Pulumi type
// tokens (e.g., "aws:ec2/instance:Instance"). Core caches each answer by
// Terraform type alone, whichever plugin gave it, so every AWS plugin imports
// this one table rather than keeping its own. The mappings are static and
// region-independent: the region binaries, the multi-region router and other
// AWS plugins such as aws-ce serve the same registry.
//
// The registry also resolves CloudFormation and AWS SAM types (e.g.,
// "AWS::EC2::Instance") under SOURCE_FORMAT_CLOUDFORMATION, from the table in
// pkg/cfnparse that the CloudFormation parser maps resources with.
package typeregistry

import (
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// defaultTTL is the caching hint applied to every Resolve() response.
// Type mappings are near-static (they change only with plugin releases), so a
// long TTL is appropriate; callers may apply their own maximum TTL policy.
const defaultTTL = 24 * time.Hour

// TerraformMappings returns the Terraform-to-Pulumi table: Terraform resource
// types and the Pulumi type tokens aws-public normalizes (see internal/plugin
// normalizeResourceType and detectService). It lists the types aws-public
// prices, including zero-cost networking and IAM resources. A type missing here
// is left out of the response, so core falls back to heuristic conversion.
// Each call returns a new map, so a caller cannot change what New resolves.
func TerraformMappings() map[string]string {
	return map[string]string{
		// Compute
		"aws_instance":             "aws:ec2/instance:Instance",
		"aws_launch_template":      "aws:ec2/launchTemplate:LaunchTemplate",
		"aws_launch_configuration": "aws:ec2/launchConfiguration:LaunchConfiguration",
		"aws_autoscaling_group":    "aws:autoscaling/group:Group",

		// Storage
		"aws_ebs_volume": "aws:ebs/volume:Volume",
		"aws_s3_bucket":  "aws:s3/bucket:Bucket",

		// Database and caching
		"aws_db_instance":         "aws:rds/instance:Instance",
		"aws_dynamodb_table":      "aws:dynamodb/table:Table",
		"aws_elasticache_cluster": "aws:elasticache/cluster:Cluster",

		// Networking
		"aws_lb":             "aws:lb/loadBalancer:LoadBalancer",
		"aws_alb":            "aws:lb/loadBalancer:LoadBalancer",
		"aws_nat_gateway":    "aws:ec2/natGateway:NatGateway",
		"aws_vpc":            "aws:ec2/vpc:Vpc",
		"aws_subnet":         "aws:ec2/subnet:Subnet",
		"aws_security_group": "aws:ec2/securityGroup:SecurityGroup",

		"aws_internet_gateway":        "aws:ec2/internetGateway:InternetGateway",
		"aws_route_table":             "aws:ec2/routeTable:RouteTable",
		"aws_route_table_association": "aws:ec2/routeTableAssociation:RouteTableAssociation",
		"aws_route":                   "aws:ec2/route:Route",
		"aws_eip":                     "aws:ec2/eip:Eip",
		"aws_eip_association":         "aws:ec2/eipAssociation:EipAssociation",

		// Serverless and containers
		"aws_lambda_function": "aws:lambda/function:Function",
		"aws_eks_cluster":     "aws:eks/cluster:Cluster",

		"aws_ecs_service":         "aws:ecs/service:Service",
		"aws_ecs_task_definition": "aws:ecs/taskDefinition:TaskDefinition",
		"aws_ecs_cluster":         "aws:ecs/cluster:Cluster",
		// File storage
		"aws_efs_file_system":  "aws:efs/fileSystem:FileSystem",
		"aws_efs_mount_target": "aws:efs/mountTarget:MountTarget",
		"aws_efs_access_point": "aws:efs/accessPoint:AccessPoint",

		// Observability
		"aws_cloudwatch_log_group":    "aws:cloudwatch/logGroup:LogGroup",
		"aws_cloudwatch_metric_alarm": "aws:cloudwatch/metricAlarm:MetricAlarm",

		// IAM (zero-cost)
		"aws_iam_role":             "aws:iam/role:Role",
		"aws_iam_policy":           "aws:iam/policy:Policy",
		"aws_iam_instance_profile": "aws:iam/instanceProfile:InstanceProfile",
		"aws_iam_user":             "aws:iam/user:User",
	}
}

// New creates a TypeRegistry pre-populated with the Terraform and CloudFormation
// mappings and a 24-hour default expires_at caching hint. The returned registry
// is safe for concurrent reads after construction.
func New() *pluginsdk.TypeRegistry {
	registry := pluginsdk.NewTypeRegistry(pluginsdk.WithDefaultTTL(defaultTTL))
	registry.RegisterMappings(pbc.SourceFormat_SOURCE_FORMAT_TERRAFORM, TerraformMappings())
	registry.RegisterMappings(pbc.SourceFormat_SOURCE_FORMAT_CLOUDFORMATION, cfnparse.CloudFormationMappings())
	return registry
}
