package plugin

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// TestCFNFixtures parses one CloudFormation/SAM YAML fixture for every mapped
// resource type via Parse() and feeds the resulting ResourceDescriptor directly
// into GetProjectedCost(), verifying end-to-end estimator routing and property translation.
func TestCFNFixtures(t *testing.T) {
	plugin := newTerraformFixturePlugin(t)
	dir := cfnFixtureDir(t)

	opts, err := structpb.NewStruct(map[string]any{
		"parameters": map[string]any{
			"AWS::Region": "us-east-1",
		},
	})
	require.NoError(t, err)

	for cfnType, pulumiType := range cfnparse.CloudFormationMappings() {
		t.Run(cfnType, func(t *testing.T) {
			fname := strings.ReplaceAll(cfnType, "::", "_") + ".yaml"
			raw, readErr := os.ReadFile(filepath.Join(dir, fname))
			require.NoError(t, readErr)

			parseResp, parseErr := plugin.Parse(t.Context(), &pbc.ParseRequest{
				Format: cfnparse.FormatCFN,
				Input: &pbc.ParseRequest_Files{
					Files: &pbc.ParseFileSet{
						Files: []*pbc.ParseFile{{Path: fname, Content: raw}},
					},
				},
				Options: opts,
			})
			require.NoError(t, parseErr)
			require.NotEmpty(t, parseResp.GetResources())

			var primary *pbc.ParsedResource
			for _, candidate := range parseResp.GetResources() {
				if candidate.GetSourceId() == "Primary" {
					primary = candidate
					break
				}
			}
			require.NotNil(t, primary, "fixture %s must declare logical ID Primary", fname)

			res := primary.GetResource()
			assert.Equal(t, pulumiType, res.GetResourceType())

			projResp, projErr := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{
				Resource: res,
			})
			require.NoError(t, projErr)
			require.NotNil(t, projResp)
			assert.Equal(t, currencyUSD, projResp.GetCurrency())

			evidence := projResp.GetBillingDetail() + " " + projResp.GetMetadata()["defaults_applied"]
			for _, want := range cfnEvidence[cfnType] {
				assert.Contains(t, evidence, want)
			}
		})
	}
}

// TestCFNMappingsHaveFixtures fails when a CloudFormationMappings entry has no
// fixture file, or a fixture file has no mapping.
func TestCFNMappingsHaveFixtures(t *testing.T) {
	dir := cfnFixtureDir(t)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)

	mappings := cfnparse.CloudFormationMappings()
	seen := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		cfnType := strings.ReplaceAll(strings.TrimSuffix(entry.Name(), ".yaml"), "_", "::")
		seen[cfnType] = true
		if _, ok := mappings[cfnType]; !ok {
			t.Errorf("fixture %s has no CloudFormationMappings entry", entry.Name())
		}
	}
	for cfnType := range mappings {
		if !seen[cfnType] {
			t.Errorf("CloudFormationMappings %s has no fixture", cfnType)
		}
	}
}

var cfnEvidence = map[string][]string{
	"AWS::EC2::Instance":                        {"20GB gp3 root volume"},
	"AWS::AutoScaling::AutoScalingGroup":        {"3× t3.micro", "launch template"},
	"AWS::Lambda::Function":                     {"256MB", "arm64"},
	"AWS::Serverless::Function":                 {"256MB", "arm64"},
	"AWS::EKS::Cluster":                         {"extended support"},
	"AWS::EKS::Nodegroup":                       {"2× t3.micro"},
	"AWS::ECS::Service":                         {"2 tasks", "0.5 vCPU", "1 GiB"},
	"AWS::EC2::Volume":                          {"100 GB"},
	"AWS::S3::Bucket":                           {"storage_class=STANDARD"},
	"AWS::EFS::FileSystem":                      {"provisioned throughput 20 MiB/s"},
	"AWS::RDS::DBInstance":                      {"100GB gp3"},
	"AWS::DynamoDB::Table":                      {"5 RCUs", "5 WCUs"},
	"AWS::Serverless::SimpleTable":              {"5 RCUs", "5 WCUs"},
	"AWS::ElastiCache::CacheCluster":            {"cache.t3.micro", "2 nodes"},
	"AWS::ElastiCache::ReplicationGroup":        {"cache.t3.micro", "2 nodes"},
	"AWS::ElasticLoadBalancingV2::LoadBalancer": {"NLB"},
	"AWS::EC2::NatGateway":                      {"NAT Gateway"},
	"AWS::EC2::EIP":                             {"Elastic IP (public IPv4, in-use)"},
	"AWS::Logs::LogGroup":                       {"sku=logs"},
	"AWS::CloudWatch::Alarm":                    {"alarm pricing is not supported"},
	"AWS::EC2::VPC":                             {"VPC has no direct"},
	"AWS::EC2::Subnet":                          {"Subnets have no direct"},
	"AWS::EC2::SecurityGroup":                   {"Security Groups have no direct"},
	"AWS::EC2::InternetGateway":                 {"Internet Gateways have no direct"},
	"AWS::EC2::RouteTable":                      {"Route Tables have no direct"},
	"AWS::EC2::SubnetRouteTableAssociation":     {"Route Table associations have no direct"},
	"AWS::EC2::Route":                           {"Routes have no direct"},
	"AWS::EC2::EIPAssociation":                  {"Elastic IP associations have no direct"},
	"AWS::EC2::LaunchTemplate":                  {"Launch Templates are configuration-only"},
	"AWS::AutoScaling::LaunchConfiguration":     {"Launch Configurations are configuration-only"},
	"AWS::ECS::Cluster":                         {"ECS clusters have no direct charge"},
	"AWS::ECS::TaskDefinition":                  {"task definitions are configuration-only"},
	"AWS::EFS::MountTarget":                     {"EFS mount targets have no direct"},
	"AWS::EFS::AccessPoint":                     {"EFS access points have no direct"},
	"AWS::EKS::Addon":                           {"EKS add-ons have no EKS charge"},
	"AWS::EKS::AccessEntry":                     {"EKS access entries have no direct charge"},
	"AWS::EKS::PodIdentityAssociation":          {"EKS Pod Identity associations have no direct charge"},
	"AWS::EKS::IdentityProviderConfig":          {"EKS identity provider configs have no direct charge"},
	"AWS::EKS::FargateProfile":                  {"Fargate profiles have no charge"},
	"AWS::IAM::Role":                            {"IAM resources"},
	"AWS::IAM::Policy":                          {"IAM resources"},
	"AWS::IAM::ManagedPolicy":                   {"IAM resources"},
	"AWS::IAM::InstanceProfile":                 {"IAM resources"},
	"AWS::IAM::User":                            {"IAM resources"},
	"AWS::IAM::Group":                           {"IAM resources"},
}

func cfnFixtureDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Join(filepath.Dir(file), "testdata", "cfn")
}
