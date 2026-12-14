package cfnparse

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	providerAWS            = "aws"
	defaultELBType         = "application"
	defaultELBSKU          = "alb"
	billingModePayPerReq   = "PAY_PER_REQUEST"
	billingModeProvisioned = "PROVISIONED"
	skuOnDemand            = "on-demand"
	skuProvisioned         = "provisioned"
	decimalBase            = 10
	bitSize64              = 64
)

type attrBuilder struct {
	ctx      *evalContext
	attrs    map[string]any
	unknowns map[string]struct{}
}

func newAttrBuilder(ctx *evalContext) *attrBuilder {
	return &attrBuilder{
		ctx:      ctx,
		attrs:    make(map[string]any),
		unknowns: make(map[string]struct{}),
	}
}

func (b *attrBuilder) addUnknown(path string) {
	if path == "" || strings.ContainsAny(path, "[]\\") {
		return
	}
	b.unknowns[path] = struct{}{}
}

func (b *attrBuilder) setFromNode(props *yaml.Node, cfnKey, attrKey string) (any, bool) {
	node := findMappingValue(props, cfnKey)
	if node == nil {
		return nil, false
	}
	res := b.ctx.evalNode(node)
	switch res.kind {
	case evalNoValue:
		return nil, false
	case evalUnknown:
		b.addUnknown(attrKey)
		return nil, false
	case evalResolved:
		if res.value == nil {
			return nil, false
		}
		b.attrs[attrKey] = res.value
		return res.value, true
	default:
		return nil, false
	}
}

func (b *attrBuilder) setStringListFromNode(props *yaml.Node, cfnKey, attrKey string) {
	node := findMappingValue(props, cfnKey)
	if node == nil {
		return
	}
	res := b.ctx.evalNode(node)
	switch res.kind {
	case evalNoValue:
		return
	case evalUnknown:
		b.addUnknown(attrKey)
		return
	case evalResolved:
		switch val := res.value.(type) {
		case []any:
			out := make([]any, 0, len(val))
			for _, elem := range val {
				if s, ok := valueToScalarString(elem); ok {
					out = append(out, s)
				}
			}
			b.attrs[attrKey] = out
		case string:
			b.attrs[attrKey] = []any{val}
		}
	}
}

func (b *attrBuilder) setNestedFromNode(
	parentNode *yaml.Node,
	targetMap map[string]any,
	cfnKey, attrKey, fullPath string,
) {
	if parentNode == nil {
		return
	}
	node := findMappingValue(parentNode, cfnKey)
	if node == nil {
		return
	}
	res := b.ctx.evalNode(node)
	switch res.kind {
	case evalNoValue:
		return
	case evalUnknown:
		b.addUnknown(fullPath)
		return
	case evalResolved:
		if res.value == nil {
			return
		}
		targetMap[attrKey] = res.value
	default:
		return
	}
}

func (b *attrBuilder) sortedUnknowns() []string {
	if len(b.unknowns) == 0 {
		return nil
	}
	out := make([]string, 0, len(b.unknowns))
	for path := range b.unknowns {
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}

func (b *attrBuilder) buildStruct() (*structpb.Struct, error) {
	if len(b.attrs) == 0 {
		return nil, nil //nolint:nilnil // Empty attributes struct is intentionally omitted on ResourceDescriptor.
	}
	return structpb.NewStruct(b.attrs)
}

func translateResource(
	logicalID string,
	raw rawResource,
	pulumiType string,
	ctx *evalContext,
	globals map[string]*yaml.Node,
	crossRef *crossRefIndex,
	sourceID string,
	region string,
) (*pbc.ParsedResource, error) {
	_ = logicalID
	b := newAttrBuilder(ctx)
	var sku string

	switch raw.Type {
	case cfnTypeEC2Instance,
		cfnTypeAutoScalingGroup,
		cfnTypeLambdaFunction,
		cfnTypeServerlessFunction,
		cfnTypeEKSCluster,
		cfnTypeEKSNodegroup,
		cfnTypeECSService:
		sku = translateComputeResource(raw, b, globals, crossRef)
	default:
		sku = translateOtherResource(raw, b)
	}

	attrsStruct, err := b.buildStruct()
	if err != nil {
		return nil, fmt.Errorf("building attributes for %s: %w", sourceID, err)
	}

	desc := &pbc.ResourceDescriptor{
		Provider:     providerAWS,
		ResourceType: pulumiType,
		Sku:          sku,
		Region:       region,
		Attributes:   attrsStruct,
	}

	return &pbc.ParsedResource{
		Resource:          desc,
		SourceId:          sourceID,
		UnknownProperties: b.sortedUnknowns(),
		Action:            pbc.ParseAction_PARSE_ACTION_UNSPECIFIED,
	}, nil
}

func translateOtherResource(raw rawResource, b *attrBuilder) string {
	props := raw.Properties
	if props == nil {
		if raw.Type == cfnTypeELBv2LoadBalancer {
			b.attrs["loadBalancerType"] = defaultELBType
			return defaultELBSKU
		}
		if raw.Type == cfnTypeServerlessTable {
			b.attrs["billingMode"] = billingModePayPerReq
			return skuOnDemand
		}
		return ""
	}

	switch raw.Type {
	case "AWS::EC2::Volume":
		return translateEBSVolume(props, b)
	case "AWS::S3::Bucket":
		b.setFromNode(props, "StorageClass", "storageClass")
		return ""
	case "AWS::EFS::FileSystem":
		b.setFromNode(props, "ThroughputMode", "throughputMode")
		b.setFromNode(props, "ProvisionedThroughputInMibps", "provisionedThroughputInMibps")
		b.setFromNode(props, "AvailabilityZoneName", "availabilityZoneName")
		return ""
	case "AWS::RDS::DBInstance":
		return translateRDS(props, b)
	case "AWS::DynamoDB::Table":
		return translateDynamoDB(props, b)
	case "AWS::Serverless::SimpleTable":
		return translateSimpleTable(props, b)
	case "AWS::ElastiCache::CacheCluster":
		return translateElastiCacheCluster(props, b)
	case "AWS::ElastiCache::ReplicationGroup":
		return translateElastiCacheReplicationGroup(props, b)
	case "AWS::ElasticLoadBalancingV2::LoadBalancer":
		return translateELB(props, b)
	case "AWS::EC2::EIP":
		b.setFromNode(props, "InstanceId", "instance")
		return ""
	default:
		// Zero-cost networking, IAM, Logs, CloudWatch Alarm, NAT Gateway.
		return ""
	}
}

func translateEBSVolume(props *yaml.Node, b *attrBuilder) string {
	b.setFromNode(props, "Size", "size")
	if v, ok := b.setFromNode(props, "VolumeType", "volumeType"); ok {
		if s, sok := valueToScalarString(v); sok {
			return s
		}
	}
	return ""
}

func translateRDS(props *yaml.Node, b *attrBuilder) string {
	sku := ""
	if v, ok := b.setFromNode(props, "DBInstanceClass", "instanceClass"); ok {
		if s, sok := valueToScalarString(v); sok {
			sku = s
		}
	}
	b.setFromNode(props, "Engine", "engine")
	b.setFromNode(props, "EngineVersion", "engineVersion")
	b.setFromNode(props, "LicenseModel", "licenseModel")
	b.setFromNode(props, "StorageType", "storageType")
	b.setFromNode(props, "AllocatedStorage", "allocatedStorage")
	b.setFromNode(props, "MultiAZ", "multiAz")
	return sku
}

func translateDynamoDB(props *yaml.Node, b *attrBuilder) string {
	sku := ""
	if v, ok := b.setFromNode(props, "BillingMode", "billingMode"); ok {
		if s, sok := valueToScalarString(v); sok {
			sku = normalizeBillingModeSKU(s)
		}
	}
	ptNode := findMappingValue(props, "ProvisionedThroughput")
	if ptNode != nil {
		if ptNode.Kind == yaml.MappingNode {
			b.setNestedFromNode(ptNode, b.attrs, "ReadCapacityUnits", "readCapacity", "readCapacity")
			b.setNestedFromNode(ptNode, b.attrs, "WriteCapacityUnits", "writeCapacity", "writeCapacity")
		} else if b.ctx.evalNode(ptNode).kind == evalUnknown {
			b.addUnknown("readCapacity")
			b.addUnknown("writeCapacity")
		}
	}
	return sku
}

func translateSimpleTable(props *yaml.Node, b *attrBuilder) string {
	ptNode := findMappingValue(props, "ProvisionedThroughput")
	if ptNode == nil {
		b.attrs["billingMode"] = billingModePayPerReq
		return skuOnDemand
	}
	b.attrs["billingMode"] = billingModeProvisioned
	if ptNode.Kind == yaml.MappingNode {
		b.setNestedFromNode(ptNode, b.attrs, "ReadCapacityUnits", "readCapacity", "readCapacity")
		b.setNestedFromNode(ptNode, b.attrs, "WriteCapacityUnits", "writeCapacity", "writeCapacity")
	} else if b.ctx.evalNode(ptNode).kind == evalUnknown {
		b.addUnknown("readCapacity")
		b.addUnknown("writeCapacity")
	}
	return skuProvisioned
}

func translateElastiCacheCluster(props *yaml.Node, b *attrBuilder) string {
	sku := ""
	if v, ok := b.setFromNode(props, "CacheNodeType", "nodeType"); ok {
		if s, sok := valueToScalarString(v); sok {
			sku = s
		}
	}
	b.setFromNode(props, "NumCacheNodes", "numCacheNodes")
	b.setFromNode(props, "Engine", "engine")
	b.setFromNode(props, "EngineVersion", "engineVersion")
	return sku
}

func translateElastiCacheReplicationGroup(props *yaml.Node, b *attrBuilder) string {
	sku := ""
	if v, ok := b.setFromNode(props, "CacheNodeType", "nodeType"); ok {
		if s, sok := valueToScalarString(v); sok {
			sku = s
		}
	}
	b.setFromNode(props, "Engine", "engine")
	b.setFromNode(props, "EngineVersion", "engineVersion")

	resolveReplicationGroupNodes(props, b)
	return sku
}

func resolveReplicationGroupNodes(props *yaml.Node, b *attrBuilder) {
	ngNode := findMappingValue(props, "NumNodeGroups")
	if ngNode == nil {
		b.setFromNode(props, "NumCacheClusters", "numCacheNodes")
		return
	}
	ngRes := b.ctx.evalNode(ngNode)
	if ngRes.kind == evalUnknown {
		b.addUnknown("numCacheNodes")
		return
	}
	if ngRes.kind != evalResolved {
		b.setFromNode(props, "NumCacheClusters", "numCacheNodes")
		return
	}
	ng, ok := valueToInt64(ngRes.value)
	if !ok {
		return
	}
	applyReplicationGroupReplicas(props, ng, b)
}

func applyReplicationGroupReplicas(props *yaml.Node, nodeGroups int64, b *attrBuilder) {
	repNode := findMappingValue(props, "ReplicasPerNodeGroup")
	if repNode == nil {
		b.attrs["numCacheNodes"] = nodeGroups
		return
	}
	repRes := b.ctx.evalNode(repNode)
	if repRes.kind == evalUnknown {
		b.addUnknown("numCacheNodes")
		return
	}
	if repRes.kind != evalResolved {
		return
	}
	if rep, repOK := valueToInt64(repRes.value); repOK {
		b.attrs["numCacheNodes"] = nodeGroups * (1 + rep)
	}
}

func translateELB(props *yaml.Node, b *attrBuilder) string {
	v, ok := b.setFromNode(props, "Type", "loadBalancerType")
	if !ok {
		if _, isUnknown := b.unknowns["loadBalancerType"]; !isUnknown {
			b.attrs["loadBalancerType"] = defaultELBType
			return defaultELBSKU
		}
		return ""
	}
	s, sok := valueToScalarString(v)
	if !sok {
		return ""
	}
	return normalizeELBSKU(s)
}

func normalizeBillingModeSKU(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case billingModePayPerReq, "ON-DEMAND", "ONDEMAND", "ON_DEMAND":
		return skuOnDemand
	case billingModeProvisioned:
		return skuProvisioned
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func normalizeELBSKU(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "application", "alb":
		return "alb"
	case "network", "nlb":
		return "nlb"
	case "gateway", "gwlb":
		return "gwlb"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func valueToInt64(v any) (int64, bool) {
	switch val := v.(type) {
	case int:
		return int64(val), true
	case int64:
		return val, true
	case float64:
		if float64(int64(val)) == val {
			return int64(val), true
		}
		return 0, false
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(val), decimalBase, bitSize64)
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}
