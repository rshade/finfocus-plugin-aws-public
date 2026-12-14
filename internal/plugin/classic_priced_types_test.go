package plugin

import (
	"testing"

	"github.com/rs/zerolog"
	pb "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pricedClassicTypes lists every classic aws: type an estimator prices, with the service that prices it.
var pricedClassicTypes = map[string]string{
	"aws:ec2/instance:Instance":                         serviceEC2,
	"aws:ec2/volume:Volume":                             serviceEBS,
	"aws:ebs/volume:Volume":                             serviceEBS,
	"aws:rds/instance:Instance":                         serviceRDS,
	"aws:rds/cluster:Cluster":                           serviceRDS,
	"aws:rds/clusterInstance:ClusterInstance":           serviceRDS,
	"aws:lambda/function:Function":                      serviceLambda,
	"aws:lambda/callbackFunction:CallbackFunction":      serviceLambda,
	"aws:dynamodb/table:Table":                          serviceDynamoDB,
	"aws:ec2/natGateway:NatGateway":                     serviceNATGW,
	"aws:cloudwatch/logGroup:LogGroup":                  serviceCloudWatch,
	"aws:cloudwatch/logStream:LogStream":                serviceCloudWatch,
	"aws:cloudwatch/metricAlarm:MetricAlarm":            serviceCloudWatch,
	"aws:elasticache/cluster:Cluster":                   serviceElastiCache,
	"aws:elasticache/replicationGroup:ReplicationGroup": serviceElastiCache,
	"aws:lb/loadBalancer:LoadBalancer":                  serviceELB,
	"aws:alb/loadBalancer:LoadBalancer":                 serviceELB,
	"aws:elb/loadBalancer:LoadBalancer":                 serviceELB,
	"aws:nlb/loadBalancer:LoadBalancer":                 serviceELB,
	"aws:autoscaling/group:Group":                       serviceASG,
}

// legacyClassicTypes are the short "aws:<module>:<Type>" spellings the plugin has always accepted.
var legacyClassicTypes = map[string]string{
	"aws:ec2:Instance":          serviceEC2,
	"aws:ebs:Volume":            serviceEBS,
	"aws:rds:instance":          serviceRDS,
	"aws:dynamodb:table":        serviceDynamoDB,
	"aws:natgateway:NatGateway": serviceNATGW,
	"aws:natgw:NatGateway":      serviceNATGW,
	"aws:efs:filesystem":        serviceEFS,
	"aws:lambda:Function":       serviceLambda,
	"aws:cloudwatch:LogGroup":   serviceCloudWatch,
	"aws:elasticache:Cluster":   serviceElastiCache,
	"aws:lb:LoadBalancer":       serviceELB,
	"aws:alb:LoadBalancer":      serviceELB,
	"aws:nlb:LoadBalancer":      serviceELB,
}

// unpricedClassicTypes are classic tokens that share a module with a priced type but have no estimator.
// The first six are the false-support examples from X-102; the rest are the sibling types that the
// old module-level and prefix matches also claimed.
var unpricedClassicTypes = []string{
	"aws:lambda/permission:Permission",
	"aws:dynamodb/tableItem:TableItem",
	"aws:ec2/volumeAttachment:VolumeAttachment",
	"aws:ec2/vpcEndpoint:VpcEndpoint",
	"aws:rds/subnetGroup:SubnetGroup",
	"aws:elasticache/subnetGroup:SubnetGroup",
	"aws:ec2/transitGateway:TransitGateway",
	"aws:ec2/instanceMetadataDefaults:InstanceMetadataDefaults",
	"aws:ec2/securityGroupRule:SecurityGroupRule",
	"aws:ec2/vpcPeeringConnection:VpcPeeringConnection",
	"aws:ec2/natGatewayEipAssociation:NatGatewayEipAssociation",
	"aws:ebs/volumeCopy:VolumeCopy",
	"aws:ebs/snapshot:Snapshot",
	"aws:rds/instanceDesiredState:InstanceDesiredState",
	"aws:rds/instanceAutomatedBackupsReplication:InstanceAutomatedBackupsReplication",
	"aws:rds/reservedInstance:ReservedInstance",
	"aws:lambda/functionUrl:FunctionUrl",
	"aws:lambda/functionScalingConfig:FunctionScalingConfig",
	"aws:dynamodb/tableReplica:TableReplica",
	"aws:dynamodb/tableExport:TableExport",
	"aws:dynamodb/globalTable:GlobalTable",
	"aws:elasticache/serverlessCache:ServerlessCache",
	"aws:cloudwatch/compositeAlarm:CompositeAlarm",
	"aws:cloudwatch/dashboard:Dashboard",
	"aws:cloudwatch/logMetricFilter:LogMetricFilter",
	"aws:lb/listener:Listener",
	"aws:alb/targetGroup:TargetGroup",
	"aws:elb/loadBalancerPolicy:LoadBalancerPolicy",
	"aws:foo:NatGateway",
}

func newClassicTypesPlugin() *AWSPublicPlugin {
	return NewAWSPublicPlugin("us-east-1", "test-version", newMockPricingClient("us-east-1", "USD"), zerolog.New(nil))
}

func supportsClassicType(t *testing.T, plugin *AWSPublicPlugin, resourceType string) *pb.SupportsResponse {
	t.Helper()
	resp, err := plugin.Supports(t.Context(), &pb.SupportsRequest{Resource: &pb.ResourceDescriptor{
		Provider:     "aws",
		ResourceType: resourceType,
		Region:       "us-east-1",
	}})
	require.NoError(t, err)
	return resp
}

func TestClassicPricedTypesStaySupported(t *testing.T) {
	plugin := newClassicTypesPlugin()
	for token, wantService := range pricedClassicTypes {
		t.Run(token, func(t *testing.T) {
			resp := supportsClassicType(t, plugin, token)
			assert.True(t, resp.GetSupported(), "reason: %s", resp.GetReason())
			assert.Equal(t, wantService, newServiceResolver(token).ServiceType())
		})
	}
}

func TestLegacyClassicFormsStaySupported(t *testing.T) {
	plugin := newClassicTypesPlugin()
	for token, wantService := range legacyClassicTypes {
		t.Run(token, func(t *testing.T) {
			assert.True(t, supportsClassicType(t, plugin, token).GetSupported())
			assert.Equal(t, wantService, newServiceResolver(token).ServiceType())
		})
	}
}

func TestClassicUnpricedTypesAreUnsupported(t *testing.T) {
	plugin := newClassicTypesPlugin()
	for _, token := range unpricedClassicTypes {
		t.Run(token, func(t *testing.T) {
			resp := supportsClassicType(t, plugin, token)
			assert.False(t, resp.GetSupported())
			assert.Equal(t, `Resource type "`+token+`" not supported`, resp.GetReason())
			assert.Equal(t, token, newServiceResolver(token).ServiceType(), "service must not fall back to the module")
		})
	}
}

func TestClassicFalseSupportCostsNothing(t *testing.T) {
	plugin := newClassicTypesPlugin()
	falseSupport := []string{
		"aws:lambda/permission:Permission",
		"aws:dynamodb/tableItem:TableItem",
		"aws:ec2/volumeAttachment:VolumeAttachment",
		"aws:ec2/vpcEndpoint:VpcEndpoint",
		"aws:rds/subnetGroup:SubnetGroup",
		"aws:elasticache/subnetGroup:SubnetGroup",
	}
	for _, token := range falseSupport {
		t.Run(token, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(
				t.Context(),
				&pb.GetProjectedCostRequest{Resource: &pb.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: token,
					Sku:          "unpriced",
					Region:       "us-east-1",
				}},
			)
			require.NoError(t, err)
			assert.Zero(t, resp.GetCostPerMonth())
			assert.Contains(t, resp.GetBillingDetail(), "not supported")
		})
	}
}

func TestClassicPricedPathsNameAModule(t *testing.T) {
	for service, paths := range classicPricedPaths {
		for _, path := range paths {
			assert.Contains(t, path, "/", "%s path %q must be <module>/<resource>", service, path)
		}
	}
}

func TestContainsTypePath(t *testing.T) {
	tests := []struct {
		name, s, path string
		want          bool
	}{
		{"exact type", "aws:ec2/instance:instance", "ec2/instance", true},
		{"no type suffix", "aws:ec2/instance", "ec2/instance", true},
		{"custom prefix", "custom:ebs/volume:something", "ebs/volume", true},
		{"type suffix is a sibling", "aws:ec2/volumeattachment:volumeattachment", "ec2/volume", false},
		{"module tail is not a module", "aws:elb/loadbalancer:loadbalancer", "lb/loadbalancer", false},
		{"alb module is listed on its own", "aws:alb/loadbalancer:loadbalancer", "alb/loadbalancer", true},
		{"empty path never matches", "aws:ec2/instance:instance", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, containsTypePath(tt.s, tt.path))
		})
	}
}
