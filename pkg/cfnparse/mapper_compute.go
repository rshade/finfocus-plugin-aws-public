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
	if v, ok := b.setFromNode(props, "InstanceType", "instanceType"); ok {
		if s, sok := valueToScalarString(v); sok {
			sku = s
		}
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

func extractEC2RootBlockDevice(props *yaml.Node, b *attrBuilder) {
	bdmNode := findMappingValue(props, "BlockDeviceMappings")
	if bdmNode == nil {
		return
	}
	n := derefAlias(bdmNode)
	if n == nil {
		return
	}
	if n.Kind != yaml.SequenceNode {
		if b.ctx.evalNode(n).kind == evalUnknown {
			b.addUnknown("rootBlockDevice")
		}
		return
	}

	ebsNode := selectRootEBSNode(n, b.ctx)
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

func selectRootEBSNode(seq *yaml.Node, ctx *evalContext) *yaml.Node {
	var firstEBS *yaml.Node
	for _, elem := range seq.Content {
		entry := derefAlias(elem)
		if entry == nil || entry.Kind != yaml.MappingNode {
			continue
		}
		ebsNode := findMappingValue(entry, "Ebs")
		if ebsNode == nil || ebsNode.Kind != yaml.MappingNode {
			continue
		}
		if firstEBS == nil {
			firstEBS = ebsNode
		}
		if devNode := findMappingValue(entry, "DeviceName"); devNode != nil {
			if devName, ok := ctx.evalScalarString(devNode); ok {
				if devName == rootDeviceXVDA || devName == rootDeviceSDA1 {
					return ebsNode
				}
			}
		}
	}
	return firstEBS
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
	if v, ok := b.setFromNode(props, "MemorySize", "memorySize"); ok {
		if s, sok := valueToScalarString(v); sok {
			return s
		}
		return ""
	}
	if _, unknown := b.unknowns["memorySize"]; unknown || globalFunc == nil {
		return ""
	}
	if gv, gok := b.setFromNode(globalFunc, "MemorySize", "memorySize"); gok {
		if gs, gsok := valueToScalarString(gv); gsok {
			return gs
		}
	}
	return ""
}

func translateEKSCluster(props *yaml.Node, b *attrBuilder) {
	if props == nil {
		return
	}
	b.setFromNode(props, "Version", "version")
	if upNode := findMappingValue(props, "UpgradePolicy"); upNode != nil {
		if upNode.Kind == yaml.MappingNode {
			b.setNestedFromNode(upNode, b.attrs, "SupportType", "supportType", "supportType")
		} else if b.ctx.evalNode(upNode).kind == evalUnknown {
			b.addUnknown("supportType")
		}
	}
}

func translateEKSNodegroup(props *yaml.Node, b *attrBuilder, crossRef *crossRefIndex) {
	if props == nil {
		return
	}
	hasInstanceTypes := findMappingValue(props, "InstanceTypes") != nil
	if hasInstanceTypes {
		b.setStringListFromNode(props, "InstanceTypes", "instanceTypes")
	}
	if scNode := findMappingValue(props, "ScalingConfig"); scNode != nil {
		if scNode.Kind == yaml.MappingNode {
			sc := make(map[string]any)
			b.setNestedFromNode(scNode, sc, "DesiredSize", "desiredSize", "scalingConfig.desiredSize")
			if len(sc) > 0 {
				b.attrs["scalingConfig"] = sc
			}
		} else if b.ctx.evalNode(scNode).kind == evalUnknown {
			b.addUnknown("scalingConfig")
		}
	}
	b.setFromNode(props, "AmiType", "amiType")
	b.setFromNode(props, "CapacityType", "capacityType")

	if !hasInstanceTypes && crossRef != nil {
		if ltNode := findMappingValue(props, "LaunchTemplate"); ltNode != nil && ltNode.Kind == yaml.MappingNode {
			target := firstRefTarget(ltNode, "Id", "Name")
			if spec, ok := crossRef.LaunchTemplate[target]; ok && spec.InstanceType != "" {
				b.attrs["instanceType"] = spec.InstanceType
			}
		}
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
		}
	}
	if lcNode := findMappingValue(props, "LaunchConfigurationName"); lcNode != nil {
		lcTarget := extractRefTarget(lcNode)
		if spec, ok := crossRef.LaunchConfiguration[lcTarget]; ok && spec.InstanceType != "" {
			b.attrs["ref.launchConfiguration.type"] = launchConfigPulumiType
			b.attrs["ref.launchConfiguration.sku"] = spec.InstanceType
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
