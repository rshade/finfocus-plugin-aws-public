package plugin

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

const (
	defaultFargateVCPU      = 0.25
	defaultFargateMemoryGiB = 0.5
	fargateFreeEphemeralGiB = 20.0
	fargateMaxEphemeralGiB  = 200.0
	fargateMaxVCPU          = 16.0
	mibPerGiB               = 1024.0

	fargateLaunchType = "FARGATE"
	ecsSpotProvider   = "FARGATE_SPOT"

	ecsTaskDefinitionType = "aws:ecs/taskDefinition:TaskDefinition"
	keyCPUArchitecture    = "cpu_architecture"
)

// linkedTaskDefinition returns the inputs of the task definition that an ECS
// service references. finfocus core resolves the reference and sends them as
// attributes.ref.taskDefinition. The lookup is empty when the host sent none,
// or when the reference names another resource type.
func linkedTaskDefinition(tags map[string]string, in resourceInputs) (resourceInputs, bool) {
	refType := tags["ref.taskDefinition.type"]
	st, ok := in.Struct("ref.taskDefinition")
	if !ok || (refType != "" && refType != ecsTaskDefinitionType) {
		return newAttributeInputs(nil), false
	}
	return newAttributeInputs(st), true
}

// knownTag is firstTag with the Pulumi unknown placeholder skipped, so an
// unknown value on the service does not hide a known one on its task definition.
func knownTag(tags map[string]string, keys []string) string {
	for _, key := range keys {
		if v := tags[key]; v != "" && v != pulumiUnknownValue {
			return v
		}
	}
	return ""
}

// fargateScalar reads a flat input from the service, then from its linked task
// definition.
func fargateScalar(tags map[string]string, task resourceInputs, keys ...string) string {
	if v := knownTag(tags, keys); v != "" {
		return v
	}
	v, _ := knownString(task, keys)
	return v
}

// fargateSetting reads an input that is either flat or inside a nested block.
// Both forms on the service win over either form on its linked task definition.
func fargateSetting(tags map[string]string, in, task resourceInputs, flat, parents, fields []string) string {
	if v := knownTag(tags, flat); v != "" {
		return v
	}
	if v := fargateNested(tags, in, parents, fields); v != "" {
		return v
	}
	if v, _ := knownString(task, flat); v != "" {
		return v
	}
	return fargateNested(nil, task, parents, fields)
}

// FargateAttributes holds the task configuration used to price an ECS
// service that runs on Fargate.
type FargateAttributes struct {
	VCPU          float64
	MemoryGiB     float64
	DesiredCount  int
	Windows       bool
	ARM           bool
	EphemeralGiB  float64
	SpotRequested bool
}

// fargateInvalid reports a bad input as InvalidArgument.
func (p *AWSPublicPlugin) fargateInvalid(traceID, msg string) error {
	return p.newErrorWithID(traceID, codes.InvalidArgument, msg, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE)
}

// fargateNested reads one field of a nested block. It checks a struct on attributes,
// then dotted tags, then a Go map-string tag, which is how
// finfocus core flattens a multi-field Terraform block. The Pulumi unknown
// placeholder counts as absent in all three.
func fargateNested(tags map[string]string, in resourceInputs, parents, fields []string) string {
	for _, parent := range parents {
		if st, ok := in.Struct(parent); ok {
			if v := structString(st, fields...); v != "" {
				return v
			}
		}
	}
	for _, parent := range parents {
		for _, field := range fields {
			if v := strings.TrimSpace(tags[parent+"."+field]); v != "" && v != pulumiUnknownValue {
				return v
			}
		}
	}
	for _, parent := range parents {
		if v := goMapField(tags[parent], fields); v != "" {
			return v
		}
	}
	return ""
}

func goMapField(raw string, fields []string) string {
	if !strings.HasPrefix(strings.TrimSpace(raw), "map[") {
		return ""
	}
	return knownTag(parseGoMapString(raw), fields)
}

// fargateProviders returns the upper-cased capacity provider strategy text
// from tags or attributes, for substring checks.
func fargateProviders(tags map[string]string, in resourceInputs) string {
	keys := []string{"capacity_provider_strategy", "capacityProviderStrategy", "capacityProviderStrategies"}
	if v := firstTag(tags, keys...); v != "" {
		return strings.ToUpper(v)
	}
	for _, key := range keys {
		if v, ok := pluginsdk.AttributeValue(in.attrs, key); ok && v != nil {
			return strings.ToUpper(protojson.Format(v))
		}
	}
	return ""
}

// parseFargateCPU converts a task CPU setting to vCPU. "256" and "1024" are
// CPU units, "0.25 vCPU" is vCPU, and a bare value of 16 or less is vCPU.
func parseFargateCPU(raw string) (float64, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if rest, ok := strings.CutSuffix(s, "vcpu"); ok {
		return parseFargateQuantity(rest)
	}
	v, ok := parseFargateQuantity(s)
	if !ok {
		return 0, false
	}
	if v > fargateMaxVCPU {
		return v / mibPerGiB, true
	}
	return v, true
}

// parseFargateMemory converts a task memory setting to GiB. A bare value is
// MiB, and a "GB" or "GiB" suffix is GiB.
func parseFargateMemory(raw string) (float64, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	for _, suffix := range []string{"gib", "gb"} {
		if rest, ok := strings.CutSuffix(s, suffix); ok {
			return parseFargateQuantity(rest)
		}
	}
	v, ok := parseFargateQuantity(s)
	if !ok {
		return 0, false
	}
	return v / mibPerGiB, true
}

// ExtractFargateAttributes reads the task configuration of an ECS service
// from attributes, then tags, then the linked task definition the host sends
// under attributes.ref.taskDefinition. Real state keeps cpu, memory, the
// runtime platform, and ephemeral storage there. Missing cpu, memory, and
// desired count use documented defaults that are recorded in the returned
// DefaultsTracker. The architecture is recorded too when nothing describes the
// task: with a known task, AWS itself defaults to x86_64.
//
// cpu accepts CPU units ("256") or vCPU ("0.25 vCPU"); a bare value above 16
// is CPU units. memory accepts MiB ("512") or GiB ("2GB").
//
// Returns InvalidArgument for a non-numeric or non-positive value, ephemeral
// storage above 200 GiB, or Windows on arm64.
func (p *AWSPublicPlugin) ExtractFargateAttributes(
	traceID string,
	resource *pbc.ResourceDescriptor,
) (FargateAttributes, *DefaultsTracker, error) {
	var dt DefaultsTracker
	tags := pricingTags(resource)
	in := newResourceInputs(resource)
	attrs := FargateAttributes{
		VCPU:          defaultFargateVCPU,
		MemoryGiB:     defaultFargateMemoryGiB,
		DesiredCount:  1,
		Windows:       false,
		ARM:           false,
		EphemeralGiB:  fargateFreeEphemeralGiB,
		SpotRequested: false,
	}

	task, linked := linkedTaskDefinition(tags, in)

	if err := p.fargateSizing(traceID, tags, task, &attrs, &dt); err != nil {
		return attrs, &dt, err
	}
	sizeUnknown := dt.Has("cpu") && dt.Has("memory")
	platformKnown, err := p.fargateRuntime(traceID, tags, in, task, &attrs)
	if err != nil {
		return attrs, &dt, err
	}
	if sizeUnknown && !linked && !platformKnown {
		dt.Add(keyCPUArchitecture, pricing.FargateArchX86, KindConfig)
	}
	attrs.SpotRequested = strings.Contains(fargateProviders(tags, in), ecsSpotProvider)
	return attrs, &dt, nil
}

// fargateSizing reads cpu, memory, and desired_count, recording defaults.
func (p *AWSPublicPlugin) fargateSizing(
	traceID string,
	tags map[string]string,
	task resourceInputs,
	attrs *FargateAttributes,
	dt *DefaultsTracker,
) error {
	if raw := fargateScalar(tags, task, "cpu"); raw != "" {
		v, ok := parseFargateCPU(raw)
		if !ok {
			return p.fargateInvalid(traceID,
				fmt.Sprintf("ECS Fargate requires a positive \"cpu\" (CPU units or vCPU), got %q", raw))
		}
		attrs.VCPU = v
	} else {
		dt.Add("cpu", "0.25 vCPU", KindConfig)
	}

	if raw := fargateScalar(tags, task, "memory"); raw != "" {
		v, ok := parseFargateMemory(raw)
		if !ok {
			return p.fargateInvalid(traceID,
				fmt.Sprintf("ECS Fargate requires a positive \"memory\" (MiB or GiB), got %q", raw))
		}
		attrs.MemoryGiB = v
	} else {
		dt.Add("memory", "0.5 GiB", KindConfig)
	}

	if raw := firstTag(tags, "desired_count", "desiredCount"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return p.fargateInvalid(traceID,
				fmt.Sprintf("ECS Fargate requires a non-negative \"desired_count\", got %q", raw))
		}
		attrs.DesiredCount = n
	} else {
		dt.Add("desired_count", "1", KindConfig)
	}
	return nil
}

// fargateRuntime reads the architecture, operating system, and ephemeral
// storage settings. It reports whether an architecture or operating system was
// given.
func (p *AWSPublicPlugin) fargateRuntime(
	traceID string,
	tags map[string]string,
	in, task resourceInputs,
	attrs *FargateAttributes,
) (bool, error) {
	platform := []string{"runtime_platform", "runtimePlatform"}
	archKeys := []string{keyCPUArchitecture, "cpuArchitecture"}
	arch := fargateSetting(tags, in, task, archKeys, platform, archKeys)
	attrs.ARM = strings.EqualFold(arch, "ARM64")
	osKeys := []string{"operating_system_family", "operatingSystemFamily"}
	osFamily := fargateSetting(tags, in, task, osKeys, platform, osKeys)
	attrs.Windows = strings.HasPrefix(strings.ToUpper(osFamily), "WINDOWS")
	if attrs.Windows && attrs.ARM {
		return false, p.fargateInvalid(traceID, "Fargate does not offer Windows tasks on ARM64")
	}

	raw := fargateSetting(tags, in, task,
		[]string{"ephemeral_storage_gib", "ephemeralStorageGib"},
		[]string{"ephemeral_storage", "ephemeralStorage"}, []string{"size_in_gib", "sizeInGib"})
	if raw != "" {
		v, ok := parseFargateQuantity(raw)
		if !ok || v > fargateMaxEphemeralGiB {
			return false, p.fargateInvalid(traceID,
				fmt.Sprintf("ECS Fargate ephemeral storage must be between 20 and 200 GiB, got %q", raw))
		}
		attrs.EphemeralGiB = math.Max(v, fargateFreeEphemeralGiB)
	}
	return arch != "" || osFamily != "", nil
}

// ecsLaunchRouting classifies how an ECS service is billed from its launch
// type. It returns a non-empty reason when the
// service runs on EC2 or EXTERNAL capacity, and an error for an unknown launch
// type.
func (p *AWSPublicPlugin) ecsLaunchRouting(
	traceID string,
	resource *pbc.ResourceDescriptor,
) (string, error) {
	tags := pricingTags(resource)
	launch := strings.ToUpper(firstTag(tags, "launch_type", "launchType"))
	switch launch {
	case "", fargateLaunchType:
		return "", nil
	case "EC2", "EXTERNAL":
		return "ECS on " + launch + ": cost is attributed to the underlying EC2/ASG resources", nil
	default:
		return "", p.fargateInvalid(traceID,
			fmt.Sprintf("unsupported ECS launch_type %q (expected FARGATE, EC2, or EXTERNAL)", launch))
	}
}
