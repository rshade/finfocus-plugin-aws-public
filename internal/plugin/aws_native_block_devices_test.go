package plugin

import (
	"testing"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/internal/carbon"
)

// The genuine aws-native instance in the heuristic fixture maps five devices:
// /dev/xvda 100 GB gp3, /dev/sdf 50 GB gp2, /dev/sdg an EBS block with neither
// size nor type (8 GB gp2 by default), /dev/sdb instance store and /dev/sdc
// noDevice. Only the three EBS entries are billed.
const (
	awsNativeInstanceToken = "aws-native:ec2:Instance"
	classicInstanceToken   = "aws:ec2/instance:Instance"
)

func blockDeviceInstanceCost() float64 {
	const t3Micro, gp3, gp2 = 0.0104, 0.08, 0.10
	return t3Micro*carbon.HoursPerMonth + 100*gp3 + 50*gp2 + defaultRootVolumeSizeGB*gp2
}

// TestAWSNativeInstance_PricesEveryEBSMapping checks that a genuine native
// instance is priced with every mapping that has an ebs block, and with none of
// its instance store or noDevice entries, and that defaulted inputs are recorded.
func TestAWSNativeInstance_PricesEveryEBSMapping(t *testing.T) {
	descriptors := loadDescriptorFixture(t, awsNativeHeuristicDescriptorsFile)
	plugin := newAWSNativeHeuristicPlugin()
	native := descriptors[awsNativeInstanceToken]
	require.NotNil(t, native)

	cost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: native})
	require.NoError(t, err)
	assert.InDelta(t, blockDeviceInstanceCost(), cost.GetCostPerMonth(), 1e-9)
	assert.Contains(t, cost.GetBillingDetail(), "100GB gp3 volume /dev/xvda")
	assert.Contains(t, cost.GetBillingDetail(), "50GB gp2 volume /dev/sdf")
	assert.Contains(t, cost.GetBillingDetail(), "8GB gp2 volume /dev/sdg")
	assert.NotContains(t, cost.GetBillingDetail(), "/dev/sdb", "instance store is part of the instance price")
	assert.NotContains(t, cost.GetBillingDetail(), "/dev/sdc", "a noDevice mapping creates no volume")
	assert.NotContains(t, cost.GetBillingDetail(), "root volume", "no native disk is guessed to be the root")
	assert.Equal(t, "block_device_volume_type=gp2,block_device_volume_size=8",
		cost.GetMetadata()[metadataKeyDefaultsApplied])
}

// TestAWSNativeInstance_SingleMappingMatchesClassicRoot checks that a native
// instance whose only disk is a mapping costs what its classic twin with the
// same rootBlockDevice costs. The classic twin also has an ebsBlockDevices
// entry, which classic does not price, so it is the root alone that matches.
func TestAWSNativeInstance_SingleMappingMatchesClassicRoot(t *testing.T) {
	descriptors := loadDescriptorFixture(t, awsNativeHeuristicDescriptorsFile)
	plugin := newAWSNativeHeuristicPlugin()

	native := proto.Clone(descriptors[awsNativeInstanceToken]).(*pbc.ResourceDescriptor)
	mappings := native.GetAttributes().GetFields()[blockDeviceMappingsKey].GetListValue()
	mappings.Values = mappings.GetValues()[:1]

	classic, err := plugin.GetProjectedCost(t.Context(),
		&pbc.GetProjectedCostRequest{Resource: descriptors[classicInstanceToken]})
	require.NoError(t, err)
	require.Contains(t, classic.GetBillingDetail(), "100GB gp3 root volume", "guard: classic prices its root volume")
	nativeCost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: native})
	require.NoError(t, err)

	assert.InDelta(t, classic.GetCostPerMonth(), nativeCost.GetCostPerMonth(), 1e-9)
	assert.InDelta(t, classic.GetUnitPrice(), nativeCost.GetUnitPrice(), 1e-9)
}

// TestAWSNativeInstance_BlockDevicesFromTags checks the flattened
// blockDeviceMappings.<n>.* tags core sends, for a descriptor with no attributes.
func TestAWSNativeInstance_BlockDevicesFromTags(t *testing.T) {
	descriptors := loadDescriptorFixture(t, awsNativeHeuristicDescriptorsFile)
	plugin := newAWSNativeHeuristicPlugin()
	native := proto.Clone(descriptors[awsNativeInstanceToken]).(*pbc.ResourceDescriptor)
	native.Attributes = nil

	cost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: native})
	require.NoError(t, err)
	assert.InDelta(t, blockDeviceInstanceCost(), cost.GetCostPerMonth(), 1e-9)
}

// TestAWSNativeInstance_EstimateCostPricesEveryEBSMapping checks that
// EstimateCost prices the same EBS mappings as GetProjectedCost.
func TestAWSNativeInstance_EstimateCostPricesEveryEBSMapping(t *testing.T) {
	descriptors := loadDescriptorFixture(t, awsNativeHeuristicDescriptorsFile)
	plugin := newAWSNativeHeuristicPlugin()
	attrs := descriptors[awsNativeInstanceToken].GetAttributes()

	resp, err := plugin.EstimateCost(t.Context(),
		&pbc.EstimateCostRequest{ResourceType: awsNativeInstanceToken, Attributes: attrs})
	require.NoError(t, err)
	assert.InDelta(t, blockDeviceInstanceCost(), resp.GetCostMonthly(), 1e-9)
}

// TestAWSNativeInstance_VolumeCarbonCountsEveryMapping compares the full
// instance with the same instance keeping only its first mapping, so carbon
// that counts one volume and drops the rest fails.
func TestAWSNativeInstance_VolumeCarbonCountsEveryMapping(t *testing.T) {
	descriptors := loadDescriptorFixture(t, awsNativeHeuristicDescriptorsFile)
	plugin := newAWSNativeHeuristicPlugin()

	allDisks, err := plugin.GetProjectedCost(t.Context(),
		&pbc.GetProjectedCostRequest{Resource: descriptors[awsNativeInstanceToken]})
	require.NoError(t, err)

	firstOnly := proto.Clone(descriptors[awsNativeInstanceToken]).(*pbc.ResourceDescriptor)
	mappings := firstOnly.GetAttributes().GetFields()[blockDeviceMappingsKey].GetListValue()
	mappings.Values = mappings.GetValues()[:1]
	oneDisk, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: firstOnly})
	require.NoError(t, err)

	require.NotEmpty(t, allDisks.GetImpactMetrics())
	require.NotEmpty(t, oneDisk.GetImpactMetrics())
	assert.Greater(t, allDisks.GetImpactMetrics()[0].GetValue(), oneDisk.GetImpactMetrics()[0].GetValue())
}

// TestInstanceVolumes_UnknownTypeTakesDefault checks that a volume whose type
// is Pulumi's unknown placeholder at preview is priced at the gp2 default, as
// other unknown inputs are, instead of being looked up and dropped.
func TestInstanceVolumes_UnknownTypeTakesDefault(t *testing.T) {
	plugin := newAWSNativeHeuristicPlugin()
	const gp2 = 0.10
	instance := func(resourceType string, attrs map[string]any, tags map[string]string) float64 {
		t.Helper()
		structAttrs, err := structpb.NewStruct(attrs)
		require.NoError(t, err)
		resource := &pbc.ResourceDescriptor{
			Provider: "aws", ResourceType: resourceType, Sku: "t3.micro", Region: "us-east-1",
			Attributes: structAttrs, Tags: tags,
		}
		cost, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: resource})
		require.NoError(t, err)
		return cost.GetCostPerMonth()
	}
	bare := instance(awsNativeInstanceToken, map[string]any{"instanceType": "t3.micro"}, nil)

	mapped := instance(awsNativeInstanceToken, map[string]any{
		"instanceType": "t3.micro",
		blockDeviceMappingsKey: []any{map[string]any{
			"deviceName": "/dev/xvda",
			"ebs":        map[string]any{"volumeSize": 100, "volumeType": pulumiUnknownValue},
		}},
	}, nil)
	assert.InDelta(t, bare+100*gp2, mapped, 1e-9, "mapping from attributes")

	tagged := instance(awsNativeInstanceToken, map[string]any{"instanceType": "t3.micro"}, map[string]string{
		"blockDeviceMappings.0.deviceName":     "/dev/xvda",
		"blockDeviceMappings.0.ebs.volumeSize": "100",
		"blockDeviceMappings.0.ebs.volumeType": pulumiUnknownValue,
	})
	assert.InDelta(t, bare+100*gp2, tagged, 1e-9, "mapping from tags")

	root := instance(classicInstanceToken, map[string]any{
		"instanceType":    "t3.micro",
		"rootBlockDevice": map[string]any{"volumeSize": 100, "volumeType": pulumiUnknownValue},
	}, nil)
	assert.InDelta(t, bare+100*gp2, root, 1e-9, "classic root volume")
}
