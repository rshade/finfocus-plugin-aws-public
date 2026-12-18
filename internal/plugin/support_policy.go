package plugin

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

// SupportPolicyRuleID is the rule_id of the extended-support policy rule.
const SupportPolicyRuleID = "aws-extended-support"

// Compile-time check that the wrapper serves PolicySourceService.
var _ pluginsdk.PolicySourceProvider = (*SupportPolicySource)(nil)

// SupportPolicySource is the region plugin with the aws-extended-support rule
// turned on. main serves it only when FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY
// is advisory or mandatory. The SDK registers PolicySourceService for any
// served value that has EvaluatePolicies, so the method lives here and not on
// AWSPublicPlugin: with the setting off, nothing is registered or advertised.
type SupportPolicySource struct {
	*AWSPublicPlugin

	severity pbc.PolicySeverity
}

// NewSupportPolicySource wraps p so that it serves the aws-extended-support
// rule, failing resources with severity. The horizon is the plugin's
// FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS value, shared with recommendations.
func NewSupportPolicySource(p *AWSPublicPlugin, severity pbc.PolicySeverity) *SupportPolicySource {
	return &SupportPolicySource{AWSPublicPlugin: p, severity: severity}
}

// EvaluatePolicies implements pluginsdk.PolicySourceProvider with
// EvaluateSupportPolicies at the current time.
func (s *SupportPolicySource) EvaluatePolicies(
	ctx context.Context, req *pbc.EvaluatePoliciesRequest,
) (*pbc.EvaluatePoliciesResponse, error) {
	s.traceLogger(s.getTraceID(ctx), "EvaluatePolicies").Debug().
		Int("resource_count", len(req.GetResources())).
		Msg("evaluating support policy")
	return EvaluateSupportPolicies(req, time.Now(), s.supportUpgradeHorizonDays, s.severity)
}

// GetPluginInfo returns the plugin's info with PLUGIN_CAPABILITY_POLICY_SOURCE
// added to its explicit capability list.
func (s *SupportPolicySource) GetPluginInfo(
	ctx context.Context, req *pbc.GetPluginInfoRequest,
) (*pbc.GetPluginInfoResponse, error) {
	info, err := s.AWSPublicPlugin.GetPluginInfo(ctx, req)
	if err != nil {
		return nil, err
	}
	info.Capabilities = append(info.Capabilities, pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)
	return info, nil
}

const (
	elastiCacheEngineMemcached = "memcached"
	elastiCacheEngineValkey    = "valkey"
)

// EvaluateSupportPolicies answers PolicySourceService/EvaluatePolicies with the
// aws-extended-support rule for each resource, in request order. It takes no
// prices and no region, so the region binaries and the router call it in
// process with the same result.
//
// For an RDS MySQL or PostgreSQL instance, an Aurora MySQL or PostgreSQL
// cluster or cluster instance, an ElastiCache Redis OSS cluster, or an EKS
// cluster, the rule fails with severity when the version is in extended
// support, past end of life, or leaves standard support on or before at plus
// horizonDays, and passes otherwise. Every other resource type, provider, or
// engine without AWS extended support is NOT_APPLICABLE. A covered resource
// whose engine or version is missing, unknown, unparseable, or not in the
// embedded support calendar gets an unset result, never PASS.
//
// The request is checked with pluginsdk.ValidateEvaluatePoliciesRequest, so an
// empty or oversize batch, or a resource without a provider or type, is an
// InvalidArgument error.
func EvaluateSupportPolicies(
	req *pbc.EvaluatePoliciesRequest, at time.Time, horizonDays int, severity pbc.PolicySeverity,
) (*pbc.EvaluatePoliciesResponse, error) {
	if err := pluginsdk.ValidateEvaluatePoliciesRequest(req); err != nil {
		return nil, err
	}
	resources := req.GetResources()
	results := make([]*pbc.PolicyResult, len(resources))
	for i, resource := range resources {
		results[i] = evaluateSupportPolicy(resource, at, horizonDays, severity)
	}
	return &pbc.EvaluatePoliciesResponse{Results: results}, nil
}

func evaluateSupportPolicy(
	resource *pbc.ResourceDescriptor, at time.Time, horizonDays int, severity pbc.PolicySeverity,
) *pbc.PolicyResult {
	if provider := resource.GetProvider(); !strings.Contains(provider, "aws") {
		return policyNotApplicable(fmt.Sprintf("provider %q is not AWS", provider))
	}
	quote, reason, covered := supportPolicyQuote(resource, at)
	if !covered {
		return policyNotApplicable(reason)
	}
	lifecycle := quote.lifecycle
	if lifecycle == nil {
		return &pbc.PolicyResult{}
	}

	product, version := lifecycle.GetProduct(), lifecycle.GetVersion()
	switch lifecycle.GetCurrentPhase() {
	case supportEnd:
		return policyFail(severity, fmt.Sprintf("%s %s reached end of extended support on %s UTC.",
			product, version, supportPolicyDate(quote.schedule.endOfLife)))
	case supportExtended:
		return policyFail(severity, fmt.Sprintf("%s %s is in extended support since %s UTC; standard support ended.",
			product, version, supportPolicyDate(quote.schedule.standardEnd)))
	case supportStandard:
		deadline := quote.schedule.standardEnd
		if withinSupportHorizon(deadline, at, horizonDays) {
			return policyFail(severity, fmt.Sprintf(
				"%s %s leaves standard support on %s UTC, within the %d-day horizon.",
				product, version, supportPolicyDate(deadline), horizonDays))
		}
		return policyOutcome(pbc.PolicyOutcome_POLICY_OUTCOME_PASS, pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED,
			fmt.Sprintf("%s %s is in standard support until %s UTC.", product, version, supportPolicyDate(deadline)))
	case pbc.SupportPhase_SUPPORT_PHASE_UNSPECIFIED:
		// The calendar did not place the date in a phase: unknown, never PASS.
	}
	return &pbc.PolicyResult{}
}

// policyNativeTypes maps aws-native tokens that the cost RPCs refuse or
// decline to the classic type the rule judges. The rule reads only the engine
// and version, which these schemas carry under the classic Pulumi names, so
// the reasons those tokens are not priced do not apply here.
var policyNativeTypes = map[string]string{
	"aws-native:rds:DbCluster":                "aws:rds/cluster:Cluster",
	"aws-native:elasticache:CacheCluster":     "aws:elasticache/cluster:Cluster",
	"aws-native:elasticache:ReplicationGroup": "aws:elasticache/replicationGroup:ReplicationGroup",
}

const policyAuroraClusterInstance = "aws:rds/clusterInstance:ClusterInstance"

// policyNativeAuroraMember reports whether an aws-native DbInstance is an
// Aurora cluster member: aws-native has no ClusterInstance token, so a member
// is a DbInstance with an Aurora engine and a dbClusterIdentifier. Only the
// identifier's presence matters, so a Pulumi-unknown value still counts. The
// cost RPCs keep pricing the token as an ordinary RDS instance.
func policyNativeAuroraMember(resource *pbc.ResourceDescriptor, in resourceInputs, engine rdsEngine) bool {
	if resource.GetResourceType() != "aws-native:rds:DbInstance" ||
		!auroraSupportProduct(rdsSupportProduct(engine)) {
		return false
	}
	cluster, ok := in.String("dbClusterIdentifier")
	return ok && strings.TrimSpace(cluster) != ""
}

// supportPolicyQuote returns the support quote of a covered resource. covered
// is false, with a reason, when the rule does not apply to the resource. A
// covered resource that cannot be evaluated returns a quote with no lifecycle.
func supportPolicyQuote(resource *pbc.ResourceDescriptor, at time.Time) (supportQuote, string, bool) {
	var unknown supportQuote
	resourceType := resource.GetResourceType()
	if classic, ok := policyNativeTypes[resourceType]; ok {
		resourceType = classic
	}
	service := detectService(normalizeResourceType(resourceType))
	if !supportPolicyService(service) {
		return unknown, fmt.Sprintf(
			"%s is not an RDS, Aurora, ElastiCache, or EKS cluster resource with AWS extended support",
			resource.GetResourceType(),
		), false
	}

	in := newResourceInputs(resource)
	var product string
	var engine rdsEngine
	switch service {
	case serviceRDS:
		raw, known := policyInput(in, "engine", "Engine")
		if !known {
			return unknown, "", true
		}
		if engine, known = policyRDSEngine(raw); !known {
			return unknown, "", true
		}
		if rdsSupportProduct(engine) == "" {
			return unknown, fmt.Sprintf("RDS engine %q has no AWS extended support", engine.input), false
		}
		if policyNativeAuroraMember(resource, in, engine) {
			resourceType = policyAuroraClusterInstance
		}
	case serviceElastiCache:
		raw, known := policyInput(in, "engine")
		if !known {
			return unknown, "", true
		}
		switch strings.ToLower(raw) {
		case engineRedis:
			product = supportProductRedis
		case elastiCacheEngineMemcached, elastiCacheEngineValkey:
			return unknown, fmt.Sprintf("ElastiCache engine %q has no AWS extended support", raw), false
		default:
			return unknown, "", true
		}
	default:
		product = supportProductEKS
	}

	version, known := policyInput(in, policyVersionKeys(service)...)
	if !known {
		return unknown, "", true
	}
	if service == serviceRDS {
		quote, _ := rdsSupportQuote(resourceType, engine, version, at)
		return quote, "", true
	}
	return newSupportQuote(product, version, at), "", true
}

// supportPolicyService reports whether the rule covers a detected service.
// EKS node groups and Fargate types are separate services, so only clusters
// match serviceEKS.
func supportPolicyService(service string) bool {
	return service == serviceRDS || service == serviceElastiCache || service == serviceEKS
}

// policyInput reads one rule input, attributes before tags. Unlike
// pricingTags, it keeps the Pulumi unknown placeholder, so an unknown
// attribute is never replaced by a tag. known is false for a missing, empty,
// or unknown value, which the rule reports as no result.
func policyInput(in resourceInputs, keys ...string) (string, bool) {
	value, ok := in.String(keys...)
	value = strings.TrimSpace(value)
	if !ok || value == "" || value == pulumiUnknownValue {
		return "", false
	}
	return value, true
}

// policyVersionKeys lists the version input names of a covered service: its
// aliases of engine_version (engineVersion, or version for EKS), then
// engine_version itself.
func policyVersionKeys(service string) []string {
	var keys []string
	for _, alias := range serviceAliases[service] {
		if alias.to == tagEngineVersion {
			keys = append(keys, alias.from)
		}
	}
	return append(keys, tagEngineVersion)
}

// policyRDSEngine resolves an RDS engine value. known is false for a value
// the plugin does not recognize, so the cost estimate's MySQL default never
// decides a policy outcome.
func policyRDSEngine(raw string) (rdsEngine, bool) {
	var unknown rdsEngine
	engine := resolveRDSEngineValue(strings.ToLower(raw))
	if engine.defaulted {
		if _, aurora := rdsUnpricedEngineFamilies[engine.input]; !aurora {
			return unknown, false
		}
	}
	return engine, true
}

func supportPolicyDate(date time.Time) string {
	return date.UTC().Format(time.DateOnly)
}

func policyFail(severity pbc.PolicySeverity, message string) *pbc.PolicyResult {
	return policyOutcome(pbc.PolicyOutcome_POLICY_OUTCOME_FAIL, severity, message)
}

func policyNotApplicable(reason string) *pbc.PolicyResult {
	return policyOutcome(
		pbc.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE,
		pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED,
		reason,
	)
}

func policyOutcome(outcome pbc.PolicyOutcome, severity pbc.PolicySeverity, message string) *pbc.PolicyResult {
	return &pbc.PolicyResult{Result: &pbc.PolicyResult_Evaluation{Evaluation: &pbc.PolicyEvaluation{
		Outcomes: []*pbc.PolicyRuleOutcome{{
			RuleId:   SupportPolicyRuleID,
			Outcome:  outcome,
			Severity: severity,
			Message:  message,
		}},
	}}}
}
