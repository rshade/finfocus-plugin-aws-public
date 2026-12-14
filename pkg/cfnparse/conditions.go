package cfnparse

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

type condResult int

const (
	condTrue condResult = iota
	condFalse
	condUnknown
)

const equalsArgCount = 2

func (c *evalContext) evalCondition(name string) condResult {
	if cached, ok := c.condCache[name]; ok {
		return cached
	}
	if c.condStack[name] {
		return condUnknown
	}
	expr, ok := c.conditions[name]
	if !ok || expr == nil {
		return condUnknown
	}
	c.condStack[name] = true
	cuts := c.depthCuts
	res := c.evalConditionNode(expr)
	delete(c.condStack, name)
	if c.depthCuts == cuts {
		c.condCache[name] = res
	}
	return res
}

func (c *evalContext) evalConditionNode(node *yaml.Node) condResult {
	n := derefAlias(node)
	if n == nil || !c.enterNode() {
		return condUnknown
	}
	c.depth++
	defer func() { c.depth-- }()

	if strings.HasPrefix(n.Tag, "!") && !strings.HasPrefix(n.Tag, "!!") {
		return c.evalConditionShortTag(n)
	}

	if n.Kind == yaml.MappingNode && len(n.Content) == cfnNodePairStep {
		kNode := derefAlias(n.Content[0])
		vNode := derefAlias(n.Content[1])
		if kNode != nil && kNode.Kind == yaml.ScalarNode {
			return c.evalConditionOp(kNode.Value, vNode)
		}
	}

	if n.Kind == yaml.ScalarNode && n.Tag == "!!bool" {
		var b bool
		if err := n.Decode(&b); err == nil {
			if b {
				return condTrue
			}
			return condFalse
		}
	}

	return condUnknown
}

func (c *evalContext) evalConditionShortTag(n *yaml.Node) condResult {
	switch n.Tag {
	case "!Equals":
		return c.evalConditionEquals(n)
	case "!And":
		return c.evalConditionAnd(n)
	case "!Or":
		return c.evalConditionOr(n)
	case "!Not":
		return c.evalConditionNot(n)
	case "!Condition":
		if n.Kind == yaml.ScalarNode {
			return c.evalCondition(n.Value)
		}
		return condUnknown
	case tagIf:
		return c.evalConditionIf(n)
	default:
		return condUnknown
	}
}

func (c *evalContext) evalConditionOp(op string, val *yaml.Node) condResult {
	switch op {
	case "Fn::Equals":
		return c.evalConditionEquals(val)
	case "Fn::And":
		return c.evalConditionAnd(val)
	case "Fn::Or":
		return c.evalConditionOr(val)
	case "Fn::Not":
		return c.evalConditionNot(val)
	case "Condition":
		if val != nil && val.Kind == yaml.ScalarNode {
			return c.evalCondition(val.Value)
		}
		return condUnknown
	case intrinsicFnIf:
		return c.evalConditionIf(val)
	default:
		return condUnknown
	}
}

func (c *evalContext) evalConditionEquals(arg *yaml.Node) condResult {
	n := derefAlias(arg)
	if n == nil || n.Kind != yaml.SequenceNode || len(n.Content) != equalsArgCount {
		return condUnknown
	}
	left := c.evalNode(n.Content[0])
	right := c.evalNode(n.Content[1])
	if left.kind != evalResolved || right.kind != evalResolved {
		return condUnknown
	}
	ls, lok := valueToScalarString(left.value)
	rs, rok := valueToScalarString(right.value)
	if !lok || !rok {
		if left.value == nil && right.value == nil {
			return condTrue
		}
		return condUnknown
	}
	if ls == rs {
		return condTrue
	}
	return condFalse
}

func (c *evalContext) evalConditionAnd(arg *yaml.Node) condResult {
	n := derefAlias(arg)
	if n == nil || n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
		return condUnknown
	}
	hasUnknown := false
	for _, elem := range n.Content {
		switch c.evalConditionNode(elem) {
		case condFalse:
			return condFalse
		case condUnknown:
			hasUnknown = true
		case condTrue:
		}
	}
	if hasUnknown {
		return condUnknown
	}
	return condTrue
}

func (c *evalContext) evalConditionOr(arg *yaml.Node) condResult {
	n := derefAlias(arg)
	if n == nil || n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
		return condUnknown
	}
	hasUnknown := false
	for _, elem := range n.Content {
		switch c.evalConditionNode(elem) {
		case condTrue:
			return condTrue
		case condUnknown:
			hasUnknown = true
		case condFalse:
		}
	}
	if hasUnknown {
		return condUnknown
	}
	return condFalse
}

func (c *evalContext) evalConditionNot(arg *yaml.Node) condResult {
	n := derefAlias(arg)
	if n == nil || n.Kind != yaml.SequenceNode || len(n.Content) != 1 {
		return condUnknown
	}
	switch c.evalConditionNode(n.Content[0]) {
	case condTrue:
		return condFalse
	case condFalse:
		return condTrue
	case condUnknown:
		return condUnknown
	default:
		return condUnknown
	}
}

func (c *evalContext) evalConditionIf(arg *yaml.Node) condResult {
	n := derefAlias(arg)
	if n == nil || n.Kind != yaml.SequenceNode || len(n.Content) != ifArgCount {
		return condUnknown
	}
	condNode := derefAlias(n.Content[0])
	if condNode == nil || condNode.Kind != yaml.ScalarNode {
		return condUnknown
	}
	switch c.evalCondition(condNode.Value) {
	case condTrue:
		return c.evalConditionNode(n.Content[1])
	case condFalse:
		return c.evalConditionNode(n.Content[2])
	case condUnknown:
		return condUnknown
	default:
		return condUnknown
	}
}
