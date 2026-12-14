package cfnparse

import (
	"bytes"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const cfnNodePairStep = 2

type rawResource struct {
	Type       string
	Condition  string
	Properties *yaml.Node
	Line       int
}

type templateDocument struct {
	Path           string
	RawBytes       int64
	Root           *yaml.Node
	HasCFNMarker   bool
	HasTransform   bool
	TransformNames []string
	Parameters     map[string]*yaml.Node
	ParameterTypes map[string]string
	Mappings       map[string]map[string]map[string]*yaml.Node
	Conditions     map[string]*yaml.Node
	Globals        map[string]*yaml.Node
	Resources      map[string]rawResource
}

func loadTemplateDocument(path string, raw []byte) (*templateDocument, error) {
	doc := &templateDocument{
		Path:           path,
		RawBytes:       int64(len(raw)),
		Root:           nil,
		HasCFNMarker:   false,
		HasTransform:   false,
		TransformNames: nil,
		Parameters:     make(map[string]*yaml.Node),
		ParameterTypes: make(map[string]string),
		Mappings:       make(map[string]map[string]map[string]*yaml.Node),
		Conditions:     make(map[string]*yaml.Node),
		Globals:        make(map[string]*yaml.Node),
		Resources:      make(map[string]rawResource),
	}

	if len(bytes.TrimSpace(raw)) == 0 {
		return doc, nil
	}

	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, formatYAMLSyntaxError(path, err)
	}

	if root.Kind == 0 || len(root.Content) == 0 {
		return doc, nil
	}

	guards := &astGuards{
		nodes:   0,
		aliases: 0,
		active:  make(map[*yaml.Node]bool),
	}
	if err := checkASTSafety(path, &root, 0, guards); err != nil {
		return nil, err
	}

	top := unwrapDocument(&root)
	doc.Root = top
	if top == nil || top.Kind != yaml.MappingNode {
		return doc, nil
	}

	extractTemplateSections(doc, top)
	return doc, nil
}

type astGuards struct {
	nodes   int
	aliases int
	active  map[*yaml.Node]bool
}

func checkASTSafety(path string, node *yaml.Node, depth int, guards *astGuards) error {
	if node == nil {
		return nil
	}
	if depth > MaxNestingDepth {
		return status.Errorf(
			codes.InvalidArgument,
			"%s:%d: YAML nesting depth exceeds maximum %d",
			path,
			node.Line,
			MaxNestingDepth,
		)
	}
	guards.nodes++
	if guards.nodes > MaxExpandedNodes {
		return status.Errorf(
			codes.InvalidArgument,
			"%s:%d: YAML expanded node count exceeds maximum %d",
			path,
			node.Line,
			MaxExpandedNodes,
		)
	}
	if node.Kind == yaml.AliasNode {
		guards.aliases++
		if guards.aliases > MaxAliasExpansions {
			return status.Errorf(
				codes.InvalidArgument,
				"%s:%d: YAML alias expansion count exceeds maximum %d",
				path,
				node.Line,
				MaxAliasExpansions,
			)
		}
		if node.Alias == nil || guards.active[node.Alias] {
			return status.Errorf(codes.InvalidArgument, "%s:%d: invalid or cyclic YAML alias", path, node.Line)
		}
		guards.active[node.Alias] = true
		err := checkASTSafety(path, node.Alias, depth+1, guards)
		delete(guards.active, node.Alias)
		return err
	}
	for _, child := range node.Content {
		if err := checkASTSafety(path, child, depth+1, guards); err != nil {
			return err
		}
	}
	return nil
}

func formatYAMLSyntaxError(path string, err error) error {
	msg := err.Error()
	re := regexp.MustCompile(`line (\d+)`)
	if match := re.FindStringSubmatch(msg); len(match) > 1 {
		return status.Errorf(codes.InvalidArgument, "%s:%s: %s", path, match[1], msg)
	}
	return status.Errorf(codes.InvalidArgument, "%s: %s", path, msg)
}

func unwrapDocument(node *yaml.Node) *yaml.Node {
	cur := node
	for cur != nil {
		switch cur.Kind {
		case yaml.DocumentNode:
			if len(cur.Content) == 0 {
				return nil
			}
			cur = cur.Content[0]
		case yaml.AliasNode:
			cur = cur.Alias
		case yaml.SequenceNode, yaml.MappingNode, yaml.ScalarNode:
			return cur
		default:
			return cur
		}
	}
	return nil
}

func derefAlias(node *yaml.Node) *yaml.Node {
	cur := node
	for cur != nil && cur.Kind == yaml.AliasNode {
		cur = cur.Alias
	}
	return cur
}

func extractTemplateSections(doc *templateDocument, top *yaml.Node) {
	for i := 0; i+1 < len(top.Content); i += cfnNodePairStep {
		keyNode := derefAlias(top.Content[i])
		valNode := derefAlias(top.Content[i+1])
		if keyNode == nil || valNode == nil {
			continue
		}
		switch keyNode.Value {
		case "AWSTemplateFormatVersion":
			doc.HasCFNMarker = true
		case "Transform":
			doc.HasTransform = true
			doc.TransformNames = extractTransformNames(valNode)
		case "Parameters":
			extractParameters(doc, valNode)
		case "Mappings":
			extractMappings(doc, valNode)
		case "Conditions":
			extractConditions(doc, valNode)
		case "Globals":
			extractGlobals(doc, valNode)
		case "Resources":
			extractResources(doc, valNode)
		}
	}
}

func extractTransformNames(node *yaml.Node) []string {
	n := derefAlias(node)
	if n == nil {
		return nil
	}
	if n.Kind == yaml.ScalarNode && strings.TrimSpace(n.Value) != "" {
		return []string{strings.TrimSpace(n.Value)}
	}
	if n.Kind != yaml.SequenceNode {
		return nil
	}
	names := make([]string, 0, len(n.Content))
	for _, elem := range n.Content {
		e := derefAlias(elem)
		if e != nil && e.Kind == yaml.ScalarNode && strings.TrimSpace(e.Value) != "" {
			names = append(names, strings.TrimSpace(e.Value))
		}
	}
	return names
}

func extractParameters(doc *templateDocument, node *yaml.Node) {
	if node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += cfnNodePairStep {
		paramName := derefAlias(node.Content[i])
		paramDef := derefAlias(node.Content[i+1])
		if paramName == nil || paramName.Value == "" {
			continue
		}
		var defaultNode *yaml.Node
		if paramDef != nil && paramDef.Kind == yaml.MappingNode {
			defaultNode = findMappingValue(paramDef, "Default")
			if typeNode := derefAlias(findMappingValue(paramDef, "Type")); typeNode != nil &&
				typeNode.Kind == yaml.ScalarNode {
				doc.ParameterTypes[paramName.Value] = strings.TrimSpace(typeNode.Value)
			}
		}
		doc.Parameters[paramName.Value] = defaultNode
	}
}

func extractMappings(doc *templateDocument, node *yaml.Node) {
	if node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += cfnNodePairStep {
		mapName := derefAlias(node.Content[i])
		mapBody := derefAlias(node.Content[i+1])
		if mapName == nil || mapBody == nil || mapBody.Kind != yaml.MappingNode {
			continue
		}
		topMap := make(map[string]map[string]*yaml.Node)
		for j := 0; j+1 < len(mapBody.Content); j += cfnNodePairStep {
			topKey := derefAlias(mapBody.Content[j])
			secondMapNode := derefAlias(mapBody.Content[j+1])
			if topKey == nil || secondMapNode == nil || secondMapNode.Kind != yaml.MappingNode {
				continue
			}
			secondMap := make(map[string]*yaml.Node)
			for k := 0; k+1 < len(secondMapNode.Content); k += cfnNodePairStep {
				sk := derefAlias(secondMapNode.Content[k])
				sv := derefAlias(secondMapNode.Content[k+1])
				if sk != nil && sv != nil {
					secondMap[sk.Value] = sv
				}
			}
			topMap[topKey.Value] = secondMap
		}
		doc.Mappings[mapName.Value] = topMap
	}
}

func extractConditions(doc *templateDocument, node *yaml.Node) {
	if node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += cfnNodePairStep {
		nameNode := derefAlias(node.Content[i])
		exprNode := derefAlias(node.Content[i+1])
		if nameNode != nil && nameNode.Value != "" && exprNode != nil {
			doc.Conditions[nameNode.Value] = exprNode
		}
	}
}

func extractGlobals(doc *templateDocument, node *yaml.Node) {
	if node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += cfnNodePairStep {
		secKey := derefAlias(node.Content[i])
		secVal := derefAlias(node.Content[i+1])
		if secKey != nil && secVal != nil && secVal.Kind == yaml.MappingNode {
			doc.Globals[secKey.Value] = secVal
		}
	}
}

func extractResources(doc *templateDocument, node *yaml.Node) {
	if node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += cfnNodePairStep {
		idNode := derefAlias(node.Content[i])
		resNode := derefAlias(node.Content[i+1])
		if idNode == nil || idNode.Value == "" || resNode == nil || resNode.Kind != yaml.MappingNode {
			continue
		}
		typeNode := findMappingValue(resNode, "Type")
		if typeNode == nil || typeNode.Kind != yaml.ScalarNode || typeNode.Value == "" {
			continue
		}
		doc.HasCFNMarker = true

		condName := ""
		if condNode := findMappingValue(resNode, "Condition"); condNode != nil && condNode.Kind == yaml.ScalarNode {
			condName = condNode.Value
		}

		propsNode := findMappingValue(resNode, "Properties")
		if propsNode != nil && propsNode.Kind != yaml.MappingNode {
			propsNode = nil
		}

		doc.Resources[idNode.Value] = rawResource{
			Type:       typeNode.Value,
			Condition:  condName,
			Properties: propsNode,
			Line:       resNode.Line,
		}
	}
}

func findMappingValue(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += cfnNodePairStep {
		k := derefAlias(mapping.Content[i])
		if k != nil && k.Value == key {
			return derefAlias(mapping.Content[i+1])
		}
	}
	return nil
}
