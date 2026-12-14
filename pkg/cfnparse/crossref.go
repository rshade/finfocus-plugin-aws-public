package cfnparse

import (
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// launchTemplateSpec and launchConfigSpec record the instance type a
// launch template or configuration resolves to. Unknown is set when the type
// is present but cannot be resolved statically.
type launchTemplateSpec struct {
	InstanceType string
	Unknown      bool
}

type launchConfigSpec struct {
	InstanceType string
	Unknown      bool
}

// taskDefinitionSpec records the pricing fields of a task definition.
// Unknowns lists the referencing service's attribute paths whose task
// definition value cannot be resolved statically.
type taskDefinitionSpec struct {
	CPU                 string
	Memory              string
	CPUArchitecture     string
	OperatingSystem     string
	EphemeralStorageGiB int64
	Unknowns            []string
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
	data, kind := ctx.selectBlock(findMappingValue(props, "LaunchTemplateData"))
	if kind != evalResolved {
		return launchTemplateSpec{InstanceType: "", Unknown: kind == evalUnknown}
	}
	inst, instKind := ctx.evalScalarProp(findMappingValue(data, "InstanceType"))
	return launchTemplateSpec{InstanceType: inst, Unknown: instKind == evalUnknown}
}

func extractLaunchConfigSpec(props *yaml.Node, ctx *evalContext) launchConfigSpec {
	inst, kind := ctx.evalScalarProp(findMappingValue(props, "InstanceType"))
	return launchConfigSpec{InstanceType: inst, Unknown: kind == evalUnknown}
}

func extractTaskDefSpec(props *yaml.Node, ctx *evalContext) taskDefinitionSpec {
	spec := taskDefinitionSpec{
		CPU:                 "",
		Memory:              "",
		CPUArchitecture:     "",
		OperatingSystem:     "",
		EphemeralStorageGiB: 0,
		Unknowns:            nil,
	}
	spec.CPU = spec.scalar(props, "Cpu", "cpu", ctx)
	spec.Memory = spec.scalar(props, "Memory", "memory", ctx)
	extractTaskDefRuntimePlatform(props, ctx, &spec)
	extractTaskDefEphemeralGiB(props, ctx, &spec)
	return spec
}

// scalar evaluates an optional scalar property and records attrPath as
// unknown when it cannot be resolved.
func (s *taskDefinitionSpec) scalar(props *yaml.Node, key, attrPath string, ctx *evalContext) string {
	v, kind := ctx.evalScalarProp(findMappingValue(props, key))
	if kind == evalUnknown {
		s.Unknowns = append(s.Unknowns, attrPath)
	}
	return v
}

func extractTaskDefRuntimePlatform(props *yaml.Node, ctx *evalContext, spec *taskDefinitionSpec) {
	rt, kind := ctx.selectBlock(findMappingValue(props, "RuntimePlatform"))
	switch kind {
	case evalResolved:
		spec.CPUArchitecture = spec.scalar(rt, "CpuArchitecture", "runtimePlatform.cpuArchitecture", ctx)
		spec.OperatingSystem = spec.scalar(rt, "OperatingSystemFamily", "runtimePlatform.operatingSystemFamily", ctx)
	case evalUnknown:
		spec.Unknowns = append(spec.Unknowns, "runtimePlatform")
	case evalNoValue:
	}
}

func extractTaskDefEphemeralGiB(props *yaml.Node, ctx *evalContext, spec *taskDefinitionSpec) {
	es, kind := ctx.selectBlock(findMappingValue(props, "EphemeralStorage"))
	switch kind {
	case evalResolved:
	case evalUnknown:
		spec.Unknowns = append(spec.Unknowns, "ephemeralStorage")
		return
	case evalNoValue:
		return
	}
	size, sizeKind := ctx.evalScalarProp(findMappingValue(es, "SizeInGiB"))
	if sizeKind == evalNoValue {
		return
	}
	n, err := strconv.ParseInt(size, 10, 64)
	if sizeKind == evalUnknown || err != nil || n <= 0 {
		spec.Unknowns = append(spec.Unknowns, "ephemeralStorage.sizeInGib")
		return
	}
	spec.EphemeralStorageGiB = n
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
