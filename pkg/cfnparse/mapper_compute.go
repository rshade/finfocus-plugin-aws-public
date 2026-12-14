package cfnparse

import (
	"go.yaml.in/yaml/v3"
)

const (
	rootDeviceXVDA           = "/dev/xvda"
	rootDeviceSDA1           = "/dev/sda1"
	launchTemplatePulumiType = "aws:ec2/launchTemplate:LaunchTemplate"
	launchConfigPulumiType   = "aws:ec2/launchConfiguration:LaunchConfiguration"
	eksClusterSKU            = "cluster"
)

func translateComputeResource(
	raw rawResource,
	b *attrBuilder,
	globals map[string]*yaml.Node,
	crossRef *crossRefIndex,
) string {
	props := raw.Properties
	switch raw.Type {
	case cfnTypeEC2Instance:
		return translateEC2Instance(props, b)
	case cfnTypeAutoScalingGroup:
		translateASG(props, b, crossRef)
		return ""
	case cfnTypeLambdaFunction:
		return translateLambda(props, b, nil)
	case cfnTypeServerlessFunction:
		return translateLambda(props, b, globals["Function"])
	case cfnTypeEKSCluster:
		translateEKSCluster(props, b)
		return eksClusterSKU
	case cfnTypeEKSNodegroup:
		translateEKSNodegroup(props, b, crossRef)
		return ""
	case cfnTypeECSService:
		translateECSService(props, b, crossRef)
		return ""
	default:
		return ""
	}
}

func translateEC2Instance(props *yaml.Node, b *attrBuilder) string {
	if props == nil {
		return ""
	}
	sku := ""
	if s, ok := b.setScalarFromNode(props, "InstanceType", "instanceType"); ok {
		sku = s
	}
	if _, ok := b.setFromNode(props, "Tenancy", "tenancy"); !ok {
		if placement := findMappingValue(props, "Placement"); placement != nil && placement.Kind == yaml.MappingNode {
			b.setNestedFromNode(placement, b.attrs, "Tenancy", "tenancy", "tenancy")
		}
	}
	b.setFromNode(props, "Platform", "platform")
	extractEC2RootBlockDevice(props, b)
	return sku
}

// extractEC2RootBlockDevice reads the root EBS volume from
// BlockDeviceMappings, following Fn::If on the list, its entries, and their
// Ebs blocks. When the root volume cannot be told apart statically,
// rootBlockDevice is reported unknown rather than guessed from another disk.
func extractEC2RootBlockDevice(props *yaml.Node, b *attrBuilder) {
	seq, kind := b.ctx.selectLiteral(findMappingValue(props, "BlockDeviceMappings"))
	if kind == evalNoValue {
		return
	}
	if kind == evalUnknown || seq.Kind != yaml.SequenceNode {
		b.addUnknown("rootBlockDevice")
		return
	}

	ebsNode, unknown := selectRootEBSNode(seq, b.ctx)
	if unknown {
		b.addUnknown("rootBlockDevice")
		return
	}
	if ebsNode == nil {
		return
	}
	rbd := make(map[string]any)
	b.setNestedFromNode(ebsNode, rbd, "VolumeType", "volumeType", "rootBlockDevice.volumeType")
	b.setNestedFromNode(ebsNode, rbd, "VolumeSize", "volumeSize", "rootBlockDevice.volumeSize")
	if len(rbd) > 0 {
		b.attrs["rootBlockDevice"] = rbd
	}
}

// selectRootEBSNode returns the Ebs block of the root device (/dev/xvda or
// /dev/sda1), or of the first entry with one when no root device is named.
// When several entries name a root device, the first with an Ebs block wins.
// A named root without an Ebs block returns nil: the volume comes from the AMI
// or instance store, not from another disk. It reports unknown when any
// entry or device name cannot be resolved, since that entry might be the
// root, or when the block that would be chosen cannot be resolved.
func selectRootEBSNode(seq *yaml.Node, ctx *evalContext) (*yaml.Node, bool) {
	var rootEBS, firstEBS *yaml.Node
	rootSeen, uncertain, firstUncertain := false, false, false
	for _, elem := range seq.Content {
		entry, kind := ctx.selectBlock(elem)
		if kind == evalUnknown {
			uncertain = true
		}
		if kind != evalResolved {
			continue
		}
		dev, devKind := ctx.evalScalarProp(findMappingValue(entry, "DeviceName"))
		if devKind == evalUnknown {
			uncertain = true
		}
		isRoot := devKind == evalResolved && (dev == rootDeviceXVDA || dev == rootDeviceSDA1)
		ebs, ebsKind := ctx.selectBlock(findMappingValue(entry, "Ebs"))
		switch {
		case isRoot:
			rootSeen = true
			uncertain = uncertain || ebsKind == evalUnknown
			if rootEBS == nil && ebsKind == evalResolved {
				rootEBS = ebs
			}
		case firstEBS == nil && !firstUncertain && ebsKind == evalResolved:
			firstEBS = ebs
		case firstEBS == nil && ebsKind == evalUnknown:
			firstUncertain = true
		}
	}
	switch {
	case uncertain:
		return nil, true
	case rootSeen:
		return rootEBS, false
	case firstUncertain:
		return nil, true
	default:
		return firstEBS, false
	}
}

func translateLambda(props *yaml.Node, b *attrBuilder, globalFunc *yaml.Node) string {
	sku := resolveLambdaMemorySKU(props, b, globalFunc)

	if props != nil && findMappingValue(props, "Architectures") != nil {
		b.setStringListFromNode(props, "Architectures", "architectures")
	} else if globalFunc != nil && findMappingValue(globalFunc, "Architectures") != nil {
		b.setStringListFromNode(globalFunc, "Architectures", "architectures")
	}
	return sku
}

func resolveLambdaMemorySKU(props *yaml.Node, b *attrBuilder, globalFunc *yaml.Node) string {
	if s, ok := b.setScalarFromNode(props, "MemorySize", "memorySize"); ok {
		return s
	}
	if _, unknown := b.unknowns["memorySize"]; unknown || globalFunc == nil {
		return ""
	}
	s, _ := b.setScalarFromNode(globalFunc, "MemorySize", "memorySize")
	return s
}

func translateEKSCluster(props *yaml.Node, b *attrBuilder) {
	if props == nil {
		return
	}
	b.setFromNode(props, "Version", "version")
	b.setBlockFromNode(props, "UpgradePolicy", []string{"supportType"}, func(up *yaml.Node) {
		b.setNestedFromNode(up, b.attrs, "SupportType", "supportType", "supportType")
	})
}

func translateEKSNodegroup(props *yaml.Node, b *attrBuilder, crossRef *crossRefIndex) {
	if props == nil {
		return
	}
	b.setStringListFromNode(props, "InstanceTypes", "instanceTypes")
	_, typesSet := b.attrs["instanceTypes"]
	_, typesUnknown := b.unknowns["instanceTypes"]
	hasInstanceTypes := typesSet || typesUnknown
	b.setBlockFromNode(props, "ScalingConfig", []string{"scalingConfig"}, func(scNode *yaml.Node) {
		sc := make(map[string]any)
		b.setNestedFromNode(scNode, sc, "DesiredSize", "desiredSize", "scalingConfig.desiredSize")
		if len(sc) > 0 {
			b.attrs["scalingConfig"] = sc
		}
	})
	b.setFromNode(props, "AmiType", "amiType")
	b.setFromNode(props, "CapacityType", "capacityType")

	if !hasInstanceTypes && crossRef != nil {
		setNodegroupLaunchTemplateType(props, b, crossRef)
	}
}

// setNodegroupLaunchTemplateType reads a node group's instance type from the
// same-template launch template it names, or reports it unknown when that
// template's instance type cannot be resolved. A launch template defined
// outside the template is passed on as launchTemplate, so the estimator knows
// the instance type lives there instead of assuming its default.
func setNodegroupLaunchTemplateType(props *yaml.Node, b *attrBuilder, crossRef *crossRefIndex) {
	ltNode, kind := b.ctx.selectBlock(findMappingValue(props, "LaunchTemplate"))
	if kind == evalUnknown {
		b.addUnknown("instanceType")
	}
	if kind != evalResolved {
		return
	}
	target, unknown := firstRefTarget(ltNode, b.ctx, "Id", "Name")
	if unknown {
		b.addUnknown("instanceType")
		return
	}
	spec, ok := crossRef.LaunchTemplate[target]
	switch {
	case !ok:
		setExternalLaunchTemplate(ltNode, b)
	case spec.InstanceType != "":
		b.attrs["instanceType"] = spec.InstanceType
	case spec.Unknown:
		b.addUnknown("instanceType")
	}
}

// setExternalLaunchTemplate passes on a node group's launch template that is
// not defined in the same file, so the estimator knows the instance type is on
// it. It is set only when the ID or name resolves: a block whose ID and name
// are both AWS::NoValue names no template, and an ID or name that cannot be
// resolved leaves instanceType unknown.
func setExternalLaunchTemplate(ltNode *yaml.Node, b *attrBuilder) {
	external := make(map[string]any)
	b.setNestedFromNode(ltNode, external, "Id", "id", "launchTemplate.id")
	b.setNestedFromNode(ltNode, external, "Name", "name", "launchTemplate.name")
	_, idUnknown := b.unknowns["launchTemplate.id"]
	_, nameUnknown := b.unknowns["launchTemplate.name"]
	if idUnknown || nameUnknown {
		b.addUnknown("instanceType")
		return
	}
	if len(external) == 0 {
		return
	}
	b.setNestedFromNode(ltNode, external, "Version", "version", "launchTemplate.version")
	b.attrs["launchTemplate"] = external
}

func translateASG(props *yaml.Node, b *attrBuilder, crossRef *crossRefIndex) {
	if props == nil {
		return
	}
	b.setFromNode(props, "DesiredCapacity", "desiredCapacity")
	b.setFromNode(props, "MinSize", "minSize")
	if findMappingValue(props, "MixedInstancesPolicy") != nil {
		b.attrs["mixedInstancesPolicy"] = true
	}
	if crossRef == nil {
		return
	}
	ltTarget, ltUnknown := findASGLaunchTemplateTarget(props, b.ctx)
	if ltUnknown {
		b.addUnknown("ref.launchTemplate.sku")
		return
	}
	if ltTarget != "" {
		if spec, ok := crossRef.LaunchTemplate[ltTarget]; ok && spec.InstanceType != "" {
			b.attrs["ref.launchTemplate.type"] = launchTemplatePulumiType
			b.attrs["ref.launchTemplate.sku"] = spec.InstanceType
			return
		} else if ok && spec.Unknown {
			b.addUnknown("ref.launchTemplate.sku")
			return
		}
	}
	if lcNode := findMappingValue(props, "LaunchConfigurationName"); lcNode != nil {
		lcTarget := extractRefTarget(lcNode)
		if spec, ok := crossRef.LaunchConfiguration[lcTarget]; ok && spec.InstanceType != "" {
			b.attrs["ref.launchConfiguration.type"] = launchConfigPulumiType
			b.attrs["ref.launchConfiguration.sku"] = spec.InstanceType
		} else if ok && spec.Unknown {
			b.addUnknown("ref.launchConfiguration.sku")
		}
	}
}

// findASGLaunchTemplateTarget returns the logical ID of the launch template an
// Auto Scaling group references, directly or through its mixed instances
// policy, following Fn::If at each level. It reports unknown when a condition
// on that path cannot be resolved.
func findASGLaunchTemplateTarget(props *yaml.Node, ctx *evalContext) (string, bool) {
	ltNode, kind := ctx.selectBlock(findMappingValue(props, "LaunchTemplate"))
	if kind == evalUnknown {
		return "", true
	}
	if kind == evalResolved {
		if t, unknown := firstRefTarget(ltNode, ctx, "LaunchTemplateId", "LaunchTemplateName"); t != "" || unknown {
			return t, unknown
		}
	}
	node := findMappingValue(props, "MixedInstancesPolicy")
	for _, key := range []string{"LaunchTemplate", "LaunchTemplateSpecification"} {
		block, blockKind := ctx.selectBlock(node)
		if blockKind != evalResolved {
			return "", blockKind == evalUnknown
		}
		node = findMappingValue(block, key)
	}
	specNode, kind := ctx.selectBlock(node)
	if kind != evalResolved {
		return "", kind == evalUnknown
	}
	return firstRefTarget(specNode, ctx, "LaunchTemplateId", "LaunchTemplateName")
}

// firstRefTarget returns the logical ID referenced by the first of keys
// present in mapping, following Fn::If to the chosen Ref. It reports unknown
// when a condition on that path cannot be resolved.
func firstRefTarget(mapping *yaml.Node, ctx *evalContext, keys ...string) (string, bool) {
	for _, key := range keys {
		valNode, kind := ctx.selectBranch(findMappingValue(mapping, key))
		if kind == evalUnknown {
			return "", true
		}
		if kind == evalResolved {
			if target := extractRefTarget(valNode); target != "" {
				return target, false
			}
		}
	}
	return "", false
}

func translateECSService(props *yaml.Node, b *attrBuilder, crossRef *crossRefIndex) {
	if props == nil {
		return
	}
	b.setFromNode(props, "DesiredCount", "desiredCount")
	b.setFromNode(props, "LaunchType", "launchType")
	b.setFromNode(props, "CapacityProviderStrategy", "capacityProviderStrategy")

	if crossRef == nil {
		return
	}
	tdNode, kind := b.ctx.selectBranch(findMappingValue(props, "TaskDefinition"))
	if kind == evalUnknown {
		b.addUnknown("cpu")
		b.addUnknown("memory")
		return
	}
	if kind != evalResolved {
		return
	}
	tdTarget := extractRefTarget(tdNode)
	spec, ok := crossRef.TaskDefinition[tdTarget]
	if !ok {
		return
	}
	for _, path := range spec.Unknowns {
		b.addUnknown(path)
	}
	if spec.CPU != "" {
		b.attrs["cpu"] = spec.CPU
	}
	if spec.Memory != "" {
		b.attrs["memory"] = spec.Memory
	}
	if spec.CPUArchitecture != "" || spec.OperatingSystem != "" {
		rp := make(map[string]any)
		if spec.CPUArchitecture != "" {
			rp["cpuArchitecture"] = spec.CPUArchitecture
		}
		if spec.OperatingSystem != "" {
			rp["operatingSystemFamily"] = spec.OperatingSystem
		}
		b.attrs["runtimePlatform"] = rp
	}
	if spec.EphemeralStorageGiB > 0 {
		b.attrs["ephemeralStorage"] = map[string]any{
			"sizeInGib": spec.EphemeralStorageGiB,
		}
	}
}
