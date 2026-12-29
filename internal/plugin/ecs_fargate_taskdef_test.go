package plugin

import (
	"context"
	"maps"
	"testing"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

// ecsServiceWithTask returns an ECS service of two tasks as finfocus core sends
// it: its own attributes, plus the linked task definition's properties under
// ref.taskDefinition.
func ecsServiceWithTask(t *testing.T, own, task map[string]any) *pbc.ResourceDescriptor {
	t.Helper()
	attrs := map[string]any{"desiredCount": 2, "launchType": "FARGATE"}
	maps.Copy(attrs, own)
	if task != nil {
		attrs["ref"] = map[string]any{"taskDefinition": task}
	}
	st, err := structpb.NewStruct(attrs)
	require.NoError(t, err)
	res := ecsService(map[string]string{
		"desiredCount":            "2",
		"ref.taskDefinition.type": ecsTaskDefinitionType,
	})
	res.Attributes = st
	return res
}

// TestGetProjectedCost_ECSFargate_LinkedTaskDefinition verifies that the size,
// architecture, operating system, and ephemeral storage of the linked task
// definition set the price, and that the service's own values win.
func TestGetProjectedCost_ECSFargate_LinkedTaskDefinition(t *testing.T) {
	x, a, w := testFargateX86, testFargateARM, testFargateWindows
	size := func(extra map[string]any) map[string]any {
		task := map[string]any{"cpu": "512", "memory": "1024"}
		maps.Copy(task, extra)
		return task
	}
	tests := []struct {
		name   string
		own    map[string]any
		task   map[string]any
		hourly float64
		detail string
	}{
		{
			name: "size", task: size(nil),
			hourly: 0.5*x.VCPUPerHour + x.GiBPerHour, detail: "(0.5 vCPU + 1 GiB), Linux x86_64",
		},
		{
			name:   "arm64",
			task:   size(map[string]any{"runtimePlatform": map[string]any{"cpuArchitecture": "ARM64"}}),
			hourly: 0.5*a.VCPUPerHour + a.GiBPerHour, detail: "Linux arm64",
		},
		{
			name: "windows",
			task: size(map[string]any{
				"runtimePlatform": map[string]any{"operatingSystemFamily": "WINDOWS_SERVER_2022_CORE"},
			}),
			hourly: 0.5*(w.VCPUPerHour+w.OSPerVCPUHour) + w.GiBPerHour, detail: "Windows x86_64",
		},
		{
			name:   "ephemeral storage",
			task:   size(map[string]any{"ephemeralStorage": map[string]any{"sizeInGib": 50}}),
			hourly: 0.5*x.VCPUPerHour + x.GiBPerHour + 30*testFargateEphemeral, detail: "50 GiB ephemeral",
		},
		{
			name: "service values win",
			own: map[string]any{
				"cpu": "1024", "runtimePlatform": map[string]any{"cpuArchitecture": "X86_64"},
			},
			task:   size(map[string]any{"runtimePlatform": map[string]any{"cpuArchitecture": "ARM64"}}),
			hourly: x.VCPUPerHour + x.GiBPerHour, detail: "(1 vCPU + 1 GiB), Linux x86_64",
		},
		{
			name:   "service block wins over a flat task value",
			own:    map[string]any{"runtimePlatform": map[string]any{"cpuArchitecture": "X86_64"}},
			task:   size(map[string]any{"cpuArchitecture": "ARM64"}),
			hourly: 0.5*x.VCPUPerHour + x.GiBPerHour, detail: "Linux x86_64",
		},
		{
			name:   "unknown ephemeral storage is not an error",
			task:   size(map[string]any{"ephemeralStorage": map[string]any{"sizeInGib": pulumiUnknownValue}}),
			hourly: 0.5*x.VCPUPerHour + x.GiBPerHour, detail: "(0.5 vCPU + 1 GiB)",
		},
		{
			name:   "flat architecture and ephemeral storage",
			task:   size(map[string]any{"cpuArchitecture": "ARM64", "ephemeralStorageGib": 50}),
			hourly: 0.5*a.VCPUPerHour + a.GiBPerHour + 30*testFargateEphemeral, detail: "Linux arm64",
		},
		{
			name:   "flat operating system",
			task:   size(map[string]any{"operatingSystemFamily": "WINDOWS_SERVER_2022_CORE"}),
			hourly: 0.5*(w.VCPUPerHour+w.OSPerVCPUHour) + w.GiBPerHour, detail: "Windows x86_64",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := ecsServiceWithTask(t, tt.own, tt.task)
			resp := projectedECS(t, res)
			assertMonthly(t, resp.GetCostPerMonth(), tt.hourly*2*HoursPerMonthProd)
			assert.Contains(t, resp.GetBillingDetail(), tt.detail)
			assert.NotContains(t, resp.GetBillingDetail(), "defaulted")

			spec, err := newFargatePlugin().GetPricingSpec(context.Background(),
				&pbc.GetPricingSpecRequest{Resource: res})
			require.NoError(t, err)
			assert.InDelta(t, tt.hourly, spec.GetSpec().GetRatePerUnit(), 1e-12)
		})
	}
}

// TestGetProjectedCost_ECSFargate_UnusableTaskDefinition verifies that a
// reference to another type is ignored and that a task definition without a
// known size still reports defaulted inputs.
func TestGetProjectedCost_ECSFargate_UnusableTaskDefinition(t *testing.T) {
	other := ecsServiceWithTask(t, nil, map[string]any{"cpu": "512", "memory": "1024"})
	other.Tags["ref.taskDefinition.type"] = "aws:ec2/instance:Instance"
	assert.Contains(t, projectedECS(t, other).GetBillingDetail(), "(defaulted: CPU, memory, architecture)")

	unknown := ecsServiceWithTask(t, nil, map[string]any{"cpu": pulumiUnknownValue, "family": "api"})
	assert.Contains(t, projectedECS(t, unknown).GetBillingDetail(), "(defaulted: CPU, memory)")

	noType := ecsServiceWithTask(t, nil, map[string]any{"cpu": "512", "memory": "1024"})
	delete(noType.GetTags(), "ref.taskDefinition.type")
	assert.Contains(t, projectedECS(t, noType).GetBillingDetail(), "(0.5 vCPU + 1 GiB)")
}

// TestGetProjectedCost_ECSFargate_UnknownServiceTags verifies that an unknown
// value in the service's tags does not hide the linked task definition's value.
func TestGetProjectedCost_ECSFargate_UnknownServiceTags(t *testing.T) {
	res := ecsServiceWithTask(t, nil, map[string]any{
		"cpu": "512", "memory": "1024", "cpuArchitecture": "ARM64",
	})
	for _, key := range []string{"cpu", "memory", "cpuArchitecture"} {
		res.Tags[key] = pulumiUnknownValue
	}
	assert.Contains(t, projectedECS(t, res).GetBillingDetail(), "(0.5 vCPU + 1 GiB), Linux arm64")
}

// TestGetProjectedCost_ECSFargate_UnknownNestedServiceTags verifies that an
// unknown value nested in the service's tags, dotted or as a Go map string, does
// not hide the linked task definition's value.
func TestGetProjectedCost_ECSFargate_UnknownNestedServiceTags(t *testing.T) {
	for name, tags := range map[string]map[string]string{
		"dotted": {
			"runtimePlatform.cpuArchitecture": pulumiUnknownValue,
			"ephemeralStorage.sizeInGib":      pulumiUnknownValue,
		},
		"map string": {
			"runtimePlatform":  "map[cpuArchitecture:" + pulumiUnknownValue + "]",
			"ephemeralStorage": "map[sizeInGib:" + pulumiUnknownValue + "]",
		},
	} {
		t.Run(name, func(t *testing.T) {
			res := ecsServiceWithTask(t, nil, map[string]any{
				"cpu": "512", "memory": "1024",
				"runtimePlatform":  map[string]any{"cpuArchitecture": "ARM64"},
				"ephemeralStorage": map[string]any{"sizeInGib": 50},
			})
			maps.Copy(res.GetTags(), tags)
			detail := projectedECS(t, res).GetBillingDetail()
			assert.Contains(t, detail, "Linux arm64")
			assert.Contains(t, detail, "50 GiB ephemeral")
		})
	}
}
