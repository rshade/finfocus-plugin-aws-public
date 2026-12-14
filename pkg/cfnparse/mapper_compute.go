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
	hasInstanceTypes := findMappingValue(props, "InstanceTypes") != nil
	if hasInstanceTypes {
		b.setStringListFromNode(props, "InstanceTypes", "instanceTypes")
	}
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
// template's instance type cannot be resolved.
func setNodegroupLaunchTemplateType(props *yaml.Node, b *attrBuilder, crossRef *crossRefIndex) {
	ltNode := findMappingValue(props, "LaunchTemplate")
	if ltNode == nil || ltNode.Kind != yaml.MappingNode {
		return
	}
	spec, ok := crossRef.LaunchTemplate[firstRefTarget(ltNode, "Id", "Name")]
	switch {
	case !ok:
	case spec.InstanceType != "":
		b.attrs["instanceType"] = spec.InstanceType
	case spec.Unknown:
		b.addUnknown("instanceType")
	}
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
	ltTarget := findASGLaunchTemplateTarget(props)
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

func findASGLaunchTemplateTarget(props *yaml.Node) string {
	if ltNode := findMappingValue(props, "LaunchTemplate"); ltNode != nil && ltNode.Kind == yaml.MappingNode {
		if t := firstRefTarget(ltNode, "LaunchTemplateId", "LaunchTemplateName"); t != "" {
			return t
		}
	}
	if mipNode := findMappingValue(props, "MixedInstancesPolicy"); mipNode != nil && mipNode.Kind == yaml.MappingNode {
		if ltNode := findMappingValue(mipNode, "LaunchTemplate"); ltNode != nil && ltNode.Kind == yaml.MappingNode {
			if specNode := findMappingValue(ltNode, "LaunchTemplateSpecification"); specNode != nil &&
				specNode.Kind == yaml.MappingNode {
				return firstRefTarget(specNode, "LaunchTemplateId", "LaunchTemplateName")
			}
		}
	}
	return ""
}

func firstRefTarget(mapping *yaml.Node, keys ...string) string {
	for _, key := range keys {
		if valNode := findMappingValue(mapping, key); valNode != nil {
			if target := extractRefTarget(valNode); target != "" {
				return target
			}
		}
	}
	return ""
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
	tdNode := findMappingValue(props, "TaskDefinition")
	if tdNode == nil {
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
