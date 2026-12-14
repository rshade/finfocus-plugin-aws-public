package cfnparse

import (
	"context"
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
	tagIf            = "!If"
	// ctxCheckInterval is how many evaluation steps run between checks of
	// the request context.
	ctxCheckInterval = 4096
	// splitPartBytes approximates the per-element cost of an Fn::Split
	// result (a string header boxed in an interface).
	splitPartBytes = 16
	// sharedEntryBytes approximates the cost of one list or mapping entry when
	// a cached value is expanded into attributes.
	sharedEntryBytes = 16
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
	paramTypes     map[string]string
	mappings       map[string]map[string]map[string]*yaml.Node
	conditions     map[string]*yaml.Node
	condCache      map[string]condResult
	condStack      map[string]bool
	rawResources   map[string]rawResource
	depth          int
	depthCuts      int
	budget         *evalBudget
	refCache       map[string]evalResult
	refActive      map[string]bool
	mapCache       map[*yaml.Node]evalResult
	mapActive      map[*yaml.Node]bool
	dynamicScalars map[*yaml.Node]bool
}

// evalBudget meters intrinsic evaluation across every template in one
// request, so splitting a template into many files does not multiply it.
// It also carries the request context, so a cancelled or expired request
// stops evaluation.
type evalBudget struct {
	ctx   context.Context //nolint:containedctx // Checked between evaluation steps.
	steps int
	bytes int
	err   error
}

func newEvalBudget(ctx context.Context) *evalBudget {
	return &evalBudget{ctx: ctx, steps: 0, bytes: 0, err: nil}
}

func newEvalContext(
	doc *templateDocument,
	multiFile bool,
	overrides map[string]string,
	budget *evalBudget,
) *evalContext {
	return &evalContext{
		filePath:       doc.Path,
		multiFile:      multiFile,
		paramOverrides: overrides,
		parameters:     doc.Parameters,
		paramTypes:     doc.ParameterTypes,
		mappings:       doc.Mappings,
		conditions:     doc.Conditions,
		condCache:      make(map[string]condResult),
		condStack:      make(map[string]bool),
		rawResources:   doc.Resources,
		depth:          0,
		depthCuts:      0,
		budget:         budget,
		refCache:       make(map[string]evalResult),
		refActive:      make(map[string]bool),
		mapCache:       make(map[*yaml.Node]evalResult),
		mapActive:      make(map[*yaml.Node]bool),
		dynamicScalars: make(map[*yaml.Node]bool),
	}
}

func (c *evalContext) evalNode(node *yaml.Node) evalResult {
	n := derefAlias(node)
	if n == nil {
		return resolved(nil)
	}
	if !c.enterNode() {
		return unknownResult()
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
		return c.evalScalarNode(n)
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

// evalScalarNode evaluates a literal scalar. Whether it holds a dynamic
// reference is computed once per node: a large scalar evaluated a million
// times would otherwise be rescanned on every step.
func (c *evalContext) evalScalarNode(n *yaml.Node) evalResult {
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
	dynamic, scanned := c.dynamicScalars[n]
	if !scanned {
		dynamic = strings.Contains(n.Value, dynamicRefPrefix)
		c.dynamicScalars[n] = dynamic
	}
	if dynamic {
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
	case tagIf:
		return c.evalIf(n)
	case "!Base64":
		arg := *n
		arg.Tag = ""
		return c.evalBase64(&arg)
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

// exceedLimitf records the first evaluation limit the request breaks and
// returns an unknown result, so evaluation stops early and the parser can
// reject the request with InvalidArgument.
// enterNode charges one step of the request's evaluation budget before an
// intrinsic or condition node is evaluated, and reports whether evaluation
// may descend into it. It returns false once the budget is spent, the request
// is cancelled, or the node lies past MaxNestingDepth; a depth cut is counted
// in depthCuts so that results it shortened are not cached.
func (c *evalContext) enterNode() bool {
	if c.budget.err != nil {
		return false
	}
	if c.depth >= MaxNestingDepth {
		c.depthCuts++
		return false
	}
	c.budget.steps++
	if c.budget.steps > MaxEvalSteps {
		c.exceedLimitf("intrinsic evaluation exceeds maximum %d steps", MaxEvalSteps)
		return false
	}
	if c.budget.steps%ctxCheckInterval == 0 {
		if err := c.budget.ctx.Err(); err != nil {
			c.budget.err = status.FromContextError(err).Err()
			return false
		}
	}
	return true
}

func (c *evalContext) exceedLimitf(format string, args ...any) {
	if c.budget.err == nil {
		c.budget.err = status.Errorf(codes.InvalidArgument, "%s: %s", c.filePath, fmt.Sprintf(format, args...))
	}
}

// chargeBytes counts n bytes of evaluated output against MaxEvalBytes before
// they are allocated, and reports false once the request has produced more.
func (c *evalContext) chargeBytes(n int) bool {
	c.budget.bytes += n
	if c.budget.bytes <= MaxEvalBytes {
		return true
	}
	c.exceedLimitf("intrinsic evaluation output exceeds maximum %d bytes", MaxEvalBytes)
	return false
}

// chargeShared charges the expanded size of a reused list or mapping: every
// leaf's bytes plus sharedEntryBytes per entry. The walk stops once the
// request's byte budget is exhausted, so it never costs more than the budget.
func (c *evalContext) chargeShared(v any) bool {
	switch v.(type) {
	case []any, map[string]any:
	default:
		return true
	}
	limit := MaxEvalBytes - c.budget.bytes
	n := 0
	var walk func(any) bool
	walk = func(v any) bool {
		switch val := v.(type) {
		case []any:
			for _, elem := range val {
				n += sharedEntryBytes
				if n > limit || !walk(elem) {
					return false
				}
			}
		case map[string]any:
			for key, elem := range val {
				n += sharedEntryBytes + len(key)
				if n > limit || !walk(elem) {
					return false
				}
			}
		case string:
			n += len(val)
		}
		return n <= limit
	}
	walk(v)
	return c.chargeBytes(n)
}

// memoEval evaluates a parameter default or mapping value once per template,
// so repeated references share one result instead of re-evaluating it, and a
// value that refers back to itself resolves as unknown. A result cut short by
// MaxNestingDepth is not cached, because a shallower reference may resolve it.
// Reusing a cached list or mapping charges its expanded size, because lists
// that share it can nest it 2^levels times at constant evaluation cost.
func memoEval[K comparable](
	c *evalContext,
	cache map[K]evalResult,
	active map[K]bool,
	key K,
	eval func() evalResult,
) evalResult {
	if res, ok := cache[key]; ok {
		if !c.chargeShared(res.value) {
			return unknownResult()
		}
		return res
	}
	if active[key] {
		return unknownResult()
	}
	active[key] = true
	cuts := c.depthCuts
	res := eval()
	delete(active, key)
	if c.depthCuts == cuts {
		cache[key] = res
	}
	return res
}

func (c *evalContext) evalRef(name string) evalResult {
	if name == pseudoNoValue {
		return noValueResult()
	}
	if val, ok := c.paramOverrides[name]; ok {
		return c.typedParameter(name, resolved(val))
	}
	if name == pseudoRegion {
		return unknownResult()
	}
	if _, isRes := c.rawResources[name]; isRes {
		return unknownResult()
	}
	if defaultNode, isParam := c.parameters[name]; isParam {
		if defaultNode == nil || isSSMValueType(c.paramTypes[name]) {
			return unknownResult()
		}
		return memoEval(c, c.refCache, c.refActive, name, func() evalResult {
			res := c.evalNode(defaultNode)
			if res.kind == evalResolved && res.value == nil {
				return unknownResult()
			}
			return c.typedParameter(name, res)
		})
	}
	return unknownResult()
}

// isSSMValueType reports whether a parameter type resolves through Systems
// Manager at deploy time. Its default is a parameter name, not the value.
func isSSMValueType(paramType string) bool {
	return strings.HasPrefix(paramType, "AWS::SSM::Parameter::Value<")
}

// isListType reports whether a parameter type resolves to a list, which
// CloudFormation accepts as a comma-delimited string.
func isListType(paramType string) bool {
	inner := strings.TrimSuffix(strings.TrimPrefix(paramType, "AWS::SSM::Parameter::Value<"), ">")
	return inner == "CommaDelimitedList" || strings.HasPrefix(inner, "List<")
}

// typedParameter converts a resolved parameter value to its declared type: a
// list-typed parameter given as a string becomes a list of trimmed elements.
func (c *evalContext) typedParameter(name string, res evalResult) evalResult {
	s, isString := res.value.(string)
	if res.kind != evalResolved || !isString || !isListType(c.paramTypes[name]) {
		return res
	}
	if !c.chargeBytes(len(s) + splitPartBytes*(strings.Count(s, ",")+1)) {
		return unknownResult()
	}
	parts := strings.Split(s, ",")
	out := make([]any, len(parts))
	for i, part := range parts {
		out[i] = strings.TrimSpace(part)
	}
	return resolved(out)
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
	return memoEval(c, c.mapCache, c.mapActive, target, func() evalResult {
		return c.evalNode(target)
	})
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
		parts = append(parts, s)
	}
	return c.joinParts(sep, parts)
}

func (c *evalContext) joinAnySlice(sep string, sliceVal []any) evalResult {
	parts := make([]string, 0, len(sliceVal))
	for _, item := range sliceVal {
		s, sOK := valueToScalarString(item)
		if !sOK {
			return unknownResult()
		}
		parts = append(parts, s)
	}
	return c.joinParts(sep, parts)
}

// joinParts charges the joined length against the byte budget before
// allocating it.
func (c *evalContext) joinParts(sep string, parts []string) evalResult {
	n := len(sep) * max(len(parts)-1, 0)
	for _, s := range parts {
		n += len(s)
	}
	if !c.chargeBytes(n) {
		return unknownResult()
	}
	return builtString(strings.Join(parts, sep))
}

// builtString returns a string an intrinsic built, or unknown when it forms
// a dynamic reference, which CloudFormation resolves only at deploy time.
func builtString(s string) evalResult {
	if strings.Contains(s, dynamicRefPrefix) {
		return unknownResult()
	}
	return resolved(s)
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
	if !c.chargeBytes(len(str) + splitPartBytes*(strings.Count(str, sep)+1)) {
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
	if !c.chargeBytes(base64.StdEncoding.EncodedLen(len(str))) {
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
			if !c.chargeBytes(len(rest)) {
				return unknownResult()
			}
			b.WriteString(rest)
			return builtString(b.String())
		}
		if !c.chargeBytes(openIdx) {
			return unknownResult()
		}
		b.WriteString(rest[:openIdx])
		expr, remaining, found := strings.Cut(rest[openIdx+subArgCount:], "}")
		if !found {
			return unknownResult()
		}
		rest = remaining

		val, ok := c.subExprValue(expr, localVars)
		if !ok || !c.chargeBytes(len(val)) {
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
	default:
		return "", false
	}
}

// selectBlock returns the mapping a property block resolves to, following
// Fn::If branches, so its fields can be read one by one. It reports
// evalNoValue when the block is absent or AWS::NoValue, and evalUnknown when
// it cannot be resolved statically to a mapping.
func (c *evalContext) selectBlock(node *yaml.Node) (*yaml.Node, evalKind) {
	n, kind := c.selectLiteral(node)
	if kind == evalResolved && n.Kind != yaml.MappingNode {
		return nil, evalUnknown
	}
	return n, kind
}

// selectLiteral returns the literal node a property resolves to, following
// Fn::If branches: a mapping, list, or scalar whose own entries are read
// separately. It reports evalNoValue when the property is absent or
// AWS::NoValue, and evalUnknown when another intrinsic produces it.
func (c *evalContext) selectLiteral(node *yaml.Node) (*yaml.Node, evalKind) {
	n, kind := c.selectBranch(node)
	if kind != evalResolved || !isIntrinsicNode(n) {
		return n, kind
	}
	if c.evalNode(n).kind == evalNoValue {
		return nil, evalNoValue
	}
	return nil, evalUnknown
}

// selectBranch follows Fn::If to the node a property resolves to without
// evaluating it, so a Ref chosen by a condition can still be followed to its
// resource. It reports evalNoValue when the property is absent or
// AWS::NoValue, and evalUnknown when a condition cannot be resolved.
func (c *evalContext) selectBranch(node *yaml.Node) (*yaml.Node, evalKind) {
	n := derefAlias(node)
	for range MaxNestingDepth {
		if n == nil {
			return nil, evalNoValue
		}
		args := ifArgs(n)
		if args == nil {
			if extractRefTarget(n) == pseudoNoValue {
				return nil, evalNoValue
			}
			return n, evalResolved
		}
		condNode := derefAlias(args[0])
		if condNode == nil || condNode.Kind != yaml.ScalarNode {
			return nil, evalUnknown
		}
		switch c.evalCondition(condNode.Value) {
		case condTrue:
			n = derefAlias(args[1])
		case condFalse:
			n = derefAlias(args[2])
		case condUnknown:
			return nil, evalUnknown
		default:
			return nil, evalUnknown
		}
	}
	return nil, evalUnknown
}

// ifArgs returns the three arguments of a short- or long-form Fn::If node,
// or nil when the node is not one.
func ifArgs(n *yaml.Node) []*yaml.Node {
	args := n
	switch {
	case n.Tag == tagIf:
	case n.Kind == yaml.MappingNode && len(n.Content) == cfnNodePairStep:
		key := derefAlias(n.Content[0])
		if key == nil || key.Value != "Fn::If" {
			return nil
		}
		args = derefAlias(n.Content[1])
	default:
		return nil
	}
	if args == nil || args.Kind != yaml.SequenceNode || len(args.Content) != ifArgCount {
		return nil
	}
	return args.Content
}

// isIntrinsicNode reports whether a node is a short-form tag or a long-form
// single-key intrinsic function rather than a literal value.
func isIntrinsicNode(n *yaml.Node) bool {
	if strings.HasPrefix(n.Tag, "!") && !strings.HasPrefix(n.Tag, "!!") {
		return true
	}
	if n.Kind != yaml.MappingNode || len(n.Content) != cfnNodePairStep {
		return false
	}
	key := derefAlias(n.Content[0])
	return key != nil && key.Kind == yaml.ScalarNode && isIntrinsicKey(key.Value)
}

// evalScalarProp evaluates an optional scalar property. It reports
// evalNoValue when the property is absent, and evalUnknown when it cannot be
// resolved statically to a scalar.
func (c *evalContext) evalScalarProp(node *yaml.Node) (string, evalKind) {
	if node == nil {
		return "", evalNoValue
	}
	res := c.evalNode(node)
	if res.kind != evalResolved {
		return "", res.kind
	}
	if res.value == nil {
		return "", evalNoValue
	}
	s, ok := valueToScalarString(res.value)
	if !ok {
		return "", evalUnknown
	}
	return s, evalResolved
}
