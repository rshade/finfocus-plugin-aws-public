package cfnparse

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type evalKind int

const (
	evalResolved evalKind = iota
	evalUnknown
	evalNoValue
)

const (
	pseudoRegion     = "AWS::Region"
	pseudoNoValue    = "AWS::NoValue"
	dynamicRefPrefix = "{{resolve:"
	subArgCount      = 2
	findInMapArgs    = 3
	ifArgCount       = 3
)

type evalResult struct {
	kind  evalKind
	value any
}

func resolved(v any) evalResult {
	return evalResult{kind: evalResolved, value: v}
}

func unknownResult() evalResult {
	return evalResult{kind: evalUnknown, value: nil}
}

func noValueResult() evalResult {
	return evalResult{kind: evalNoValue, value: nil}
}

type evalContext struct {
	filePath       string
	multiFile      bool
	paramOverrides map[string]string
	parameters     map[string]*yaml.Node
	mappings       map[string]map[string]map[string]*yaml.Node
	conditions     map[string]*yaml.Node
	condCache      map[string]condResult
	condStack      map[string]bool
	rawResources   map[string]rawResource
	depth          int
	steps          int
	limitErr       error
}

func newEvalContext(doc *templateDocument, multiFile bool, overrides map[string]string) *evalContext {
	return &evalContext{
		filePath:       doc.Path,
		multiFile:      multiFile,
		paramOverrides: overrides,
		parameters:     doc.Parameters,
		mappings:       doc.Mappings,
		conditions:     doc.Conditions,
		condCache:      make(map[string]condResult),
		condStack:      make(map[string]bool),
		rawResources:   doc.Resources,
		depth:          0,
		steps:          0,
		limitErr:       nil,
	}
}

func (c *evalContext) evalNode(node *yaml.Node) evalResult {
	n := derefAlias(node)
	if n == nil {
		return resolved(nil)
	}
	if c.limitErr != nil || c.depth >= MaxNestingDepth {
		return unknownResult()
	}
	c.steps++
	if c.steps > MaxEvalSteps {
		return c.exceedLimit("intrinsic evaluation exceeds maximum %d steps", MaxEvalSteps)
	}
	c.depth++
	defer func() { c.depth-- }()

	if strings.HasPrefix(n.Tag, "!") && !strings.HasPrefix(n.Tag, "!!") {
		return c.evalShortTag(n)
	}

	if n.Kind == yaml.MappingNode && len(n.Content) == cfnNodePairStep {
		kNode := derefAlias(n.Content[0])
		vNode := derefAlias(n.Content[1])
		if kNode != nil && kNode.Kind == yaml.ScalarNode && isIntrinsicKey(kNode.Value) {
			return c.evalLongIntrinsic(kNode.Value, vNode)
		}
	}

	switch n.Kind {
	case yaml.ScalarNode:
		return evalScalarNode(n)
	case yaml.SequenceNode:
		return c.evalSequenceNode(n)
	case yaml.MappingNode:
		return c.evalMappingNode(n)
	case yaml.DocumentNode, yaml.AliasNode:
		return resolved(nil)
	default:
		return resolved(nil)
	}
}

func isIntrinsicKey(key string) bool {
	switch key {
	case intrinsicRef,
		"Fn::FindInMap",
		"Fn::Sub",
		"Fn::Join",
		"Fn::Select",
		"Fn::Split",
		intrinsicFnIf,
		"Fn::Base64",
		"Fn::GetAtt",
		"Fn::ImportValue",
		"Fn::Cidr",
		"Fn::GetAZs",
		"Fn::Transform":
		return true
	default:
		return false
	}
}

func evalScalarNode(n *yaml.Node) evalResult {
	switch n.Tag {
	case "!!null":
		return resolved(nil)
	case "!!bool":
		var b bool
		if err := n.Decode(&b); err == nil {
			return resolved(b)
		}
	case "!!int":
		var iv int64
		if err := n.Decode(&iv); err == nil {
			return resolved(iv)
		}
	case "!!float":
		var fv float64
		if err := n.Decode(&fv); err == nil {
			return resolved(fv)
		}
	}
	if strings.Contains(n.Value, dynamicRefPrefix) {
		return unknownResult()
	}
	return resolved(n.Value)
}

func (c *evalContext) evalSequenceNode(n *yaml.Node) evalResult {
	out := make([]any, 0, len(n.Content))
	for _, elem := range n.Content {
		res := c.evalNode(elem)
		switch res.kind {
		case evalNoValue:
			continue
		case evalUnknown:
			return unknownResult()
		case evalResolved:
			out = append(out, res.value)
		}
	}
	return resolved(out)
}

func (c *evalContext) evalMappingNode(n *yaml.Node) evalResult {
	out := make(map[string]any, len(n.Content)/cfnNodePairStep)
	for i := 0; i+1 < len(n.Content); i += cfnNodePairStep {
		kNode := derefAlias(n.Content[i])
		if kNode == nil {
			continue
		}
		res := c.evalNode(n.Content[i+1])
		switch res.kind {
		case evalNoValue:
			continue
		case evalUnknown:
			return unknownResult()
		case evalResolved:
			out[kNode.Value] = res.value
		}
	}
	return resolved(out)
}

func (c *evalContext) evalShortTag(n *yaml.Node) evalResult {
	switch n.Tag {
	case "!Ref":
		if n.Kind == yaml.ScalarNode {
			return c.evalRef(n.Value)
		}
		return unknownResult()
	case "!Sub":
		return c.evalSub(n)
	case "!FindInMap":
		return c.evalFindInMap(n)
	case "!Join":
		return c.evalJoin(n)
	case "!Select":
		return c.evalSelect(n)
	case "!Split":
		return c.evalSplit(n)
	case "!If":
		return c.evalIf(n)
	case "!Base64":
		return c.evalBase64(n)
	default:
		return unknownResult()
	}
}

func (c *evalContext) evalLongIntrinsic(key string, val *yaml.Node) evalResult {
	switch key {
	case "Ref":
		if val != nil && val.Kind == yaml.ScalarNode {
			return c.evalRef(val.Value)
		}
		return unknownResult()
	case "Fn::Sub":
		return c.evalSub(val)
	case "Fn::FindInMap":
		return c.evalFindInMap(val)
	case "Fn::Join":
		return c.evalJoin(val)
	case "Fn::Select":
		return c.evalSelect(val)
	case "Fn::Split":
		return c.evalSplit(val)
	case "Fn::If":
		return c.evalIf(val)
	case "Fn::Base64":
		return c.evalBase64(val)
	default:
		return unknownResult()
	}
}

// exceedLimit records the first evaluation limit the template breaks and
// returns an unknown result, so evaluation stops early and the parser can
// reject the template with InvalidArgument.
func (c *evalContext) exceedLimit(format string, args ...any) evalResult {
	if c.limitErr == nil {
		c.limitErr = status.Errorf(codes.InvalidArgument, "%s: %s", c.filePath, fmt.Sprintf(format, args...))
	}
	return unknownResult()
}

// stringTooLong reports whether an evaluated string of n bytes would exceed the
// raw input cap. A longer string can only come from repeating a value.
func (c *evalContext) stringTooLong(n int) bool {
	if int64(n) <= DefaultMaxInputBytes {
		return false
	}
	c.exceedLimit("evaluated string exceeds maximum %d bytes", DefaultMaxInputBytes)
	return true
}

func (c *evalContext) evalRef(name string) evalResult {
	if name == pseudoNoValue {
		return noValueResult()
	}
	if val, ok := c.paramOverrides[name]; ok {
		return resolved(val)
	}
	if name == pseudoRegion {
		return unknownResult()
	}
	if _, isRes := c.rawResources[name]; isRes {
		return unknownResult()
	}
	if defaultNode, isParam := c.parameters[name]; isParam {
		if defaultNode == nil {
			return unknownResult()
		}
		res := c.evalNode(defaultNode)
		if res.kind == evalResolved && res.value == nil {
			return unknownResult()
		}
		return res
	}
	return unknownResult()
}

func (c *evalContext) evalFindInMap(arg *yaml.Node) evalResult {
	if arg == nil || arg.Kind != yaml.SequenceNode || len(arg.Content) != findInMapArgs {
		return unknownResult()
	}
	mapName, ok1 := c.evalScalarString(arg.Content[0])
	topKey, ok2 := c.evalScalarString(arg.Content[1])
	secondKey, ok3 := c.evalScalarString(arg.Content[2])
	if !ok1 || !ok2 || !ok3 {
		return unknownResult()
	}
	topMap, ok := c.mappings[mapName]
	if !ok {
		return unknownResult()
	}
	secondMap, ok := topMap[topKey]
	if !ok {
		return unknownResult()
	}
	target, ok := secondMap[secondKey]
	if !ok {
		return unknownResult()
	}
	return c.evalNode(target)
}

func (c *evalContext) evalJoin(arg *yaml.Node) evalResult {
	if arg == nil || arg.Kind != yaml.SequenceNode || len(arg.Content) != subArgCount {
		return unknownResult()
	}
	sep, ok := c.evalScalarString(arg.Content[0])
	if !ok {
		return unknownResult()
	}
	listNode := derefAlias(arg.Content[1])
	if listNode == nil {
		return unknownResult()
	}

	if listNode.Kind == yaml.SequenceNode && isPlainSeqTag(listNode.Tag) {
		return c.joinSequenceNodes(sep, listNode.Content)
	}

	listRes := c.evalNode(listNode)
	if listRes.kind != evalResolved {
		return unknownResult()
	}
	sliceVal, sliceOK := listRes.value.([]any)
	if !sliceOK {
		return unknownResult()
	}
	return c.joinAnySlice(sep, sliceVal)
}

func (c *evalContext) joinSequenceNodes(sep string, nodes []*yaml.Node) evalResult {
	parts := make([]string, 0, len(nodes))
	total := 0
	for _, elem := range nodes {
		res := c.evalNode(elem)
		if res.kind == evalNoValue {
			continue
		}
		if res.kind != evalResolved {
			return unknownResult()
		}
		s, sOK := valueToScalarString(res.value)
		if !sOK {
			return unknownResult()
		}
		total += len(s) + len(sep)
		if c.stringTooLong(total) {
			return unknownResult()
		}
		parts = append(parts, s)
	}
	return resolved(strings.Join(parts, sep))
}

func (c *evalContext) joinAnySlice(sep string, sliceVal []any) evalResult {
	parts := make([]string, 0, len(sliceVal))
	total := 0
	for _, item := range sliceVal {
		s, sOK := valueToScalarString(item)
		if !sOK {
			return unknownResult()
		}
		total += len(s) + len(sep)
		if c.stringTooLong(total) {
			return unknownResult()
		}
		parts = append(parts, s)
	}
	return resolved(strings.Join(parts, sep))
}

func (c *evalContext) evalSelect(arg *yaml.Node) evalResult {
	if arg == nil || arg.Kind != yaml.SequenceNode || len(arg.Content) != subArgCount {
		return unknownResult()
	}
	idxStr, ok := c.evalScalarString(arg.Content[0])
	if !ok {
		return unknownResult()
	}
	idx, err := strconv.Atoi(strings.TrimSpace(idxStr))
	if err != nil || idx < 0 {
		return unknownResult()
	}

	listNode := derefAlias(arg.Content[1])
	if listNode == nil {
		return unknownResult()
	}
	if listNode.Kind == yaml.SequenceNode && isPlainSeqTag(listNode.Tag) {
		if idx >= len(listNode.Content) {
			return unknownResult()
		}
		return c.evalNode(listNode.Content[idx])
	}

	listRes := c.evalNode(listNode)
	if listRes.kind != evalResolved {
		return unknownResult()
	}
	sliceVal, sliceOK := listRes.value.([]any)
	if !sliceOK || idx >= len(sliceVal) {
		return unknownResult()
	}
	return resolved(sliceVal[idx])
}

func (c *evalContext) evalSplit(arg *yaml.Node) evalResult {
	if arg == nil || arg.Kind != yaml.SequenceNode || len(arg.Content) != subArgCount {
		return unknownResult()
	}
	sep, ok1 := c.evalScalarString(arg.Content[0])
	str, ok2 := c.evalScalarString(arg.Content[1])
	if !ok1 || !ok2 {
		return unknownResult()
	}
	parts := strings.Split(str, sep)
	out := make([]any, len(parts))
	for i, part := range parts {
		out[i] = part
	}
	return resolved(out)
}

func (c *evalContext) evalIf(arg *yaml.Node) evalResult {
	if arg == nil || arg.Kind != yaml.SequenceNode || len(arg.Content) != ifArgCount {
		return unknownResult()
	}
	condNode := derefAlias(arg.Content[0])
	if condNode == nil || condNode.Kind != yaml.ScalarNode {
		return unknownResult()
	}
	switch c.evalCondition(condNode.Value) {
	case condTrue:
		return c.evalNode(arg.Content[1])
	case condFalse:
		return c.evalNode(arg.Content[2])
	case condUnknown:
		return unknownResult()
	default:
		return unknownResult()
	}
}

func (c *evalContext) evalBase64(arg *yaml.Node) evalResult {
	str, ok := c.evalScalarString(arg)
	if !ok {
		return unknownResult()
	}
	if c.stringTooLong(base64.StdEncoding.EncodedLen(len(str))) {
		return unknownResult()
	}
	return resolved(base64.StdEncoding.EncodeToString([]byte(str)))
}

func (c *evalContext) evalSub(arg *yaml.Node) evalResult {
	n := derefAlias(arg)
	if n == nil {
		return unknownResult()
	}

	var tmpl string
	localVars := make(map[string]string)

	switch n.Kind {
	case yaml.ScalarNode:
		tmpl = n.Value
	case yaml.SequenceNode:
		if len(n.Content) != subArgCount {
			return unknownResult()
		}
		strNode := derefAlias(n.Content[0])
		varMapNode := derefAlias(n.Content[1])
		if strNode == nil || strNode.Kind != yaml.ScalarNode ||
			varMapNode == nil || varMapNode.Kind != yaml.MappingNode {
			return unknownResult()
		}
		tmpl = strNode.Value
		c.collectSubLocalVars(varMapNode, localVars)
	case yaml.DocumentNode, yaml.MappingNode, yaml.AliasNode:
		return unknownResult()
	default:
		return unknownResult()
	}

	return c.interpolateSub(tmpl, localVars)
}

func (c *evalContext) collectSubLocalVars(varMapNode *yaml.Node, localVars map[string]string) {
	for i := 0; i+1 < len(varMapNode.Content); i += cfnNodePairStep {
		vk := derefAlias(varMapNode.Content[i])
		if vk == nil {
			continue
		}
		vv, ok := c.evalScalarString(varMapNode.Content[i+1])
		if !ok {
			localVars["\x00unknown:"+vk.Value] = "1"
			continue
		}
		localVars[vk.Value] = vv
	}
}

func (c *evalContext) interpolateSub(tmpl string, localVars map[string]string) evalResult {
	var b strings.Builder
	rest := tmpl
	for {
		openIdx := strings.Index(rest, "${")
		if openIdx < 0 {
			b.WriteString(rest)
			return resolved(b.String())
		}
		b.WriteString(rest[:openIdx])
		expr, remaining, found := strings.Cut(rest[openIdx+subArgCount:], "}")
		if !found {
			return unknownResult()
		}
		rest = remaining

		val, ok := c.subExprValue(expr, localVars)
		if !ok || c.stringTooLong(b.Len()+len(val)) {
			return unknownResult()
		}
		b.WriteString(val)
	}
}

// subExprValue resolves one ${...} expression of Fn::Sub: a ${!Literal}
// escape, a local variable, or a parameter or pseudo-parameter reference.
// Attribute references (${Resource.Attr}) and unresolved values report false.
func (c *evalContext) subExprValue(expr string, localVars map[string]string) (string, bool) {
	if literal, isEscape := strings.CutPrefix(expr, "!"); isEscape {
		return "${" + literal + "}", true
	}
	if localVars["\x00unknown:"+expr] == "1" {
		return "", false
	}
	if val, ok := localVars[expr]; ok {
		return val, true
	}
	if strings.Contains(expr, ".") {
		return "", false
	}
	res := c.evalRef(expr)
	if res.kind != evalResolved {
		return "", false
	}
	return valueToScalarString(res.value)
}

func isPlainSeqTag(tag string) bool {
	return tag == "" || tag == "!!seq"
}

func (c *evalContext) evalScalarString(node *yaml.Node) (string, bool) {
	res := c.evalNode(node)
	if res.kind != evalResolved {
		return "", false
	}
	return valueToScalarString(res.value)
}

func valueToScalarString(v any) (string, bool) {
	switch val := v.(type) {
	case string:
		return val, true
	case int:
		return strconv.Itoa(val), true
	case int64:
		return strconv.FormatInt(val, 10), true
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(val), true
	case nil:
		return "", false
	default:
		return fmt.Sprint(val), true
	}
}
