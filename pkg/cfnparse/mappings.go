package cfnparse

import (
	"maps"
	"strings"
)

const (
	cfnTypeEC2Instance        = "AWS::EC2::Instance"
	cfnTypeAutoScalingGroup   = "AWS::AutoScaling::AutoScalingGroup"
	cfnTypeLambdaFunction     = "AWS::Lambda::Function"
	cfnTypeServerlessFunction = "AWS::Serverless::Function"
	cfnTypeEKSCluster         = "AWS::EKS::Cluster"
	cfnTypeEKSNodegroup       = "AWS::EKS::Nodegroup"
	cfnTypeECSService         = "AWS::ECS::Service"
	cfnTypeServerlessTable    = "AWS::Serverless::SimpleTable"
	cfnTypeELBv2LoadBalancer  = "AWS::ElasticLoadBalancingV2::LoadBalancer"
	intrinsicRef              = "Ref"
	intrinsicFnIf             = "Fn::If"
)

// CloudFormationMappings returns a fresh map of supported AWS CloudFormation and
// directly priceable AWS SAM resource types to canonical Pulumi type tokens.
func CloudFormationMappings() map[string]string {
	//nolint:gosec // Static AWS CloudFormation to Pulumi type token mapping table, not credentials.
	m := map[string]string{
		// Billable Compute & Containers
		cfnTypeEC2Instance:        "aws:ec2/instance:Instance",
		cfnTypeAutoScalingGroup:   "aws:autoscaling/group:Group",
		cfnTypeLambdaFunction:     "aws:lambda/function:Function",
		cfnTypeServerlessFunction: "aws:lambda/function:Function",
		cfnTypeEKSCluster:         "aws:eks/cluster:Cluster",
		cfnTypeEKSNodegroup:       "aws:eks/nodeGroup:NodeGroup",
		cfnTypeECSService:         "aws:ecs/service:Service",

		// Billable Storage & Databases
		"AWS::EC2::Volume":                   "aws:ebs/volume:Volume",
		"AWS::S3::Bucket":                    "aws:s3/bucket:Bucket",
		"AWS::EFS::FileSystem":               "aws:efs/fileSystem:FileSystem",
		"AWS::RDS::DBInstance":               "aws:rds/instance:Instance",
		"AWS::DynamoDB::Table":               "aws:dynamodb/table:Table",
		cfnTypeServerlessTable:               "aws:dynamodb/table:Table",
		"AWS::ElastiCache::CacheCluster":     "aws:elasticache/cluster:Cluster",
		"AWS::ElastiCache::ReplicationGroup": "aws:elasticache/cluster:Cluster",

		// Billable Networking & Observability
		cfnTypeELBv2LoadBalancer: "aws:lb/loadBalancer:LoadBalancer",
		"AWS::EC2::NatGateway":   "aws:ec2/natGateway:NatGateway",
		"AWS::EC2::EIP":          "aws:ec2/eip:Eip",
		"AWS::Logs::LogGroup":    "aws:cloudwatch/logGroup:LogGroup",
		"AWS::CloudWatch::Alarm": "aws:cloudwatch/metricAlarm:MetricAlarm",

		// Zero-Cost Networking & Compute Configuration
		"AWS::EC2::VPC":                         "aws:ec2/vpc:Vpc",
		"AWS::EC2::Subnet":                      "aws:ec2/subnet:Subnet",
		"AWS::EC2::SecurityGroup":               "aws:ec2/securityGroup:SecurityGroup",
		"AWS::EC2::InternetGateway":             "aws:ec2/internetGateway:InternetGateway",
		"AWS::EC2::RouteTable":                  "aws:ec2/routeTable:RouteTable",
		"AWS::EC2::SubnetRouteTableAssociation": "aws:ec2/routeTableAssociation:RouteTableAssociation",
		"AWS::EC2::Route":                       "aws:ec2/route:Route",
		"AWS::EC2::EIPAssociation":              "aws:ec2/eipAssociation:EipAssociation",
		"AWS::EC2::LaunchTemplate":              "aws:ec2/launchTemplate:LaunchTemplate",
		"AWS::AutoScaling::LaunchConfiguration": "aws:ec2/launchConfiguration:LaunchConfiguration",

		// Zero-Cost ECS, EFS, and EKS Configuration
		"AWS::ECS::Cluster":                "aws:ecs/cluster:Cluster",
		"AWS::ECS::TaskDefinition":         "aws:ecs/taskDefinition:TaskDefinition",
		"AWS::EFS::MountTarget":            "aws:efs/mountTarget:MountTarget",
		"AWS::EFS::AccessPoint":            "aws:efs/accessPoint:AccessPoint",
		"AWS::EKS::Addon":                  "aws:eks/addon:Addon",
		"AWS::EKS::AccessEntry":            "aws:eks/accessEntry:AccessEntry",
		"AWS::EKS::PodIdentityAssociation": "aws:eks/podIdentityAssociation:PodIdentityAssociation",
		"AWS::EKS::IdentityProviderConfig": "aws:eks/identityProviderConfig:IdentityProviderConfig",
		"AWS::EKS::FargateProfile":         "aws:eks/fargateProfile:FargateProfile",

		// Zero-Cost IAM Resources
		"AWS::IAM::Role":            "aws:iam/role:Role",
		"AWS::IAM::Policy":          "aws:iam/policy:Policy",
		"AWS::IAM::ManagedPolicy":   "aws:iam/managedPolicy:ManagedPolicy",
		"AWS::IAM::InstanceProfile": "aws:iam/instanceProfile:InstanceProfile",
		"AWS::IAM::User":            "aws:iam/user:User",
		"AWS::IAM::Group":           "aws:iam/group:Group",
	}
	return maps.Clone(m)
}

// isRegionalPulumiType reports whether a canonical Pulumi resource type belongs
// to a billable regional AWS service that requires AWS::Region.
func isRegionalPulumiType(pulumiType string) bool {
	if pulumiType == "aws:s3/bucket:Bucket" || strings.HasPrefix(pulumiType, "aws:iam/") {
		return false
	}
	switch pulumiType {
	case "aws:ec2/vpc:Vpc",
		"aws:ec2/subnet:Subnet",
		"aws:ec2/securityGroup:SecurityGroup",
		"aws:ec2/internetGateway:InternetGateway",
		"aws:ec2/routeTable:RouteTable",
		"aws:ec2/routeTableAssociation:RouteTableAssociation",
		"aws:ec2/route:Route",
		"aws:ec2/eipAssociation:EipAssociation",
		"aws:ec2/launchTemplate:LaunchTemplate",
		"aws:ec2/launchConfiguration:LaunchConfiguration",
		"aws:ecs/cluster:Cluster",
		"aws:ecs/taskDefinition:TaskDefinition",
		"aws:efs/mountTarget:MountTarget",
		"aws:efs/accessPoint:AccessPoint",
		"aws:eks/addon:Addon",
		"aws:eks/accessEntry:AccessEntry",
		"aws:eks/podIdentityAssociation:PodIdentityAssociation",
		"aws:eks/identityProviderConfig:IdentityProviderConfig",
		"aws:eks/fargateProfile:FargateProfile":
		return false
	default:
		return true
	}
}
