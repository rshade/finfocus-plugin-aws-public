package cfnparse

import (
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

type launchTemplateSpec struct {
	InstanceType string
}

type launchConfigSpec struct {
	InstanceType string
}

type taskDefinitionSpec struct {
	CPU                 string
	Memory              string
	CPUArchitecture     string
	OperatingSystem     string
	EphemeralStorageGiB int64
}

type crossRefIndex struct {
	LaunchTemplate      map[string]launchTemplateSpec
	LaunchConfiguration map[string]launchConfigSpec
	TaskDefinition      map[string]taskDefinitionSpec
}

func buildCrossRefIndex(doc *templateDocument, ctx *evalContext) *crossRefIndex {
	idx := &crossRefIndex{
		LaunchTemplate:      make(map[string]launchTemplateSpec),
		LaunchConfiguration: make(map[string]launchConfigSpec),
		TaskDefinition:      make(map[string]taskDefinitionSpec),
	}

	ids := make([]string, 0, len(doc.Resources))
	for id := range doc.Resources {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		res := doc.Resources[id]
		if res.Condition != "" && ctx.evalCondition(res.Condition) == condFalse {
			continue
		}
		if res.Properties == nil {
			continue
		}
		switch res.Type {
		case "AWS::EC2::LaunchTemplate":
			idx.LaunchTemplate[id] = extractLaunchTemplateSpec(res.Properties, ctx)
		case "AWS::AutoScaling::LaunchConfiguration":
			idx.LaunchConfiguration[id] = extractLaunchConfigSpec(res.Properties, ctx)
		case "AWS::ECS::TaskDefinition":
			idx.TaskDefinition[id] = extractTaskDefSpec(res.Properties, ctx)
		}
	}

	return idx
}

func extractLaunchTemplateSpec(props *yaml.Node, ctx *evalContext) launchTemplateSpec {
	dataNode := findMappingValue(props, "LaunchTemplateData")
	if dataNode == nil {
		return launchTemplateSpec{InstanceType: ""}
	}
	instNode := findMappingValue(dataNode, "InstanceType")
	if instNode == nil {
		return launchTemplateSpec{InstanceType: ""}
	}
	inst, ok := ctx.evalScalarString(instNode)
	if !ok {
		return launchTemplateSpec{InstanceType: ""}
	}
	return launchTemplateSpec{InstanceType: inst}
}

func extractLaunchConfigSpec(props *yaml.Node, ctx *evalContext) launchConfigSpec {
	instNode := findMappingValue(props, "InstanceType")
	if instNode == nil {
		return launchConfigSpec{InstanceType: ""}
	}
	inst, ok := ctx.evalScalarString(instNode)
	if !ok {
		return launchConfigSpec{InstanceType: ""}
	}
	return launchConfigSpec{InstanceType: inst}
}

func extractTaskDefSpec(props *yaml.Node, ctx *evalContext) taskDefinitionSpec {
	spec := taskDefinitionSpec{
		CPU:                 "",
		Memory:              "",
		CPUArchitecture:     "",
		OperatingSystem:     "",
		EphemeralStorageGiB: 0,
	}
	spec.CPU = evalStringProp(props, "Cpu", ctx)
	spec.Memory = evalStringProp(props, "Memory", ctx)
	extractTaskDefRuntimePlatform(props, ctx, &spec)
	spec.EphemeralStorageGiB = extractTaskDefEphemeralGiB(props, ctx)
	return spec
}

func evalStringProp(props *yaml.Node, key string, ctx *evalContext) string {
	node := findMappingValue(props, key)
	if node == nil {
		return ""
	}
	v, ok := ctx.evalScalarString(node)
	if !ok {
		return ""
	}
	return v
}

func extractTaskDefRuntimePlatform(props *yaml.Node, ctx *evalContext, spec *taskDefinitionSpec) {
	rtNode := findMappingValue(props, "RuntimePlatform")
	if rtNode == nil || rtNode.Kind != yaml.MappingNode {
		return
	}
	spec.CPUArchitecture = evalStringProp(rtNode, "CpuArchitecture", ctx)
	spec.OperatingSystem = evalStringProp(rtNode, "OperatingSystemFamily", ctx)
}

func extractTaskDefEphemeralGiB(props *yaml.Node, ctx *evalContext) int64 {
	esNode := findMappingValue(props, "EphemeralStorage")
	if esNode == nil || esNode.Kind != yaml.MappingNode {
		return 0
	}
	sizeNode := findMappingValue(esNode, "SizeInGiB")
	if sizeNode == nil {
		return 0
	}
	res := ctx.evalNode(sizeNode)
	if res.kind != evalResolved {
		return 0
	}
	n, ok := valueToInt64(res.value)
	if !ok || n <= 0 {
		return 0
	}
	return n
}

// extractRefTarget extracts a Logical ID referenced via !Ref, {"Ref": id},
// !GetAtt id.Attr, or {"Fn::GetAtt": [id, attr]}.
func extractRefTarget(node *yaml.Node) string {
	n := derefAlias(node)
	if n == nil {
		return ""
	}
	if n.Tag == "!Ref" && n.Kind == yaml.ScalarNode {
		return n.Value
	}
	if n.Tag == "!GetAtt" {
		return extractShortGetAttTarget(n)
	}
	if n.Kind == yaml.MappingNode && len(n.Content) == cfnNodePairStep {
		return extractLongRefTarget(n)
	}
	return ""
}

func extractShortGetAttTarget(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		target, _, _ := strings.Cut(n.Value, ".")
		return target
	}
	if n.Kind == yaml.SequenceNode && len(n.Content) > 0 {
		first := derefAlias(n.Content[0])
		if first != nil && first.Kind == yaml.ScalarNode {
			return first.Value
		}
	}
	return ""
}

func extractLongRefTarget(n *yaml.Node) string {
	kNode := derefAlias(n.Content[0])
	vNode := derefAlias(n.Content[1])
	if kNode == nil || vNode == nil {
		return ""
	}
	if kNode.Value == intrinsicRef && vNode.Kind == yaml.ScalarNode {
		return vNode.Value
	}
	if kNode.Value == "Fn::GetAtt" && vNode.Kind == yaml.SequenceNode && len(vNode.Content) > 0 {
		first := derefAlias(vNode.Content[0])
		if first != nil && first.Kind == yaml.ScalarNode {
			return first.Value
		}
	}
	return ""
}
