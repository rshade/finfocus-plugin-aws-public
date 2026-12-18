package plugin

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
)

const (
	policyTypeRDS          = "aws:rds/instance:Instance"
	policyTypeAurora       = "aws:rds/cluster:Cluster"
	policyTypeAuroraMember = "aws:rds/clusterInstance:ClusterInstance"
	policyTypeElastiCache  = "aws:elasticache/cluster:Cluster"
	policyTypeEKS          = "aws:eks/cluster:Cluster"
)

func policyDate(t *testing.T, date string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.DateOnly, date)
	require.NoError(t, err)
	return parsed
}

func policyResource(resourceType string, tags map[string]string) *pbc.ResourceDescriptor {
	return &pbc.ResourceDescriptor{Provider: providerAWS, ResourceType: resourceType, Tags: tags}
}

// evaluateOne runs EvaluateSupportPolicies for one resource and returns its
// result, failing the test on a request error or on a response the host's
// pluginsdk.ValidateEvaluatePoliciesResponse would reject.
func evaluateOne(
	t *testing.T, resource *pbc.ResourceDescriptor, at time.Time, horizonDays int, severity pbc.PolicySeverity,
) *pbc.PolicyResult {
	t.Helper()
	req := &pbc.EvaluatePoliciesRequest{Resources: []*pbc.ResourceDescriptor{resource}}
	resp, err := EvaluateSupportPolicies(req, at, horizonDays, severity)
	require.NoError(t, err)
	require.NoError(t, pluginsdk.ValidateEvaluatePoliciesResponse(req, resp))
	require.Len(t, resp.GetResults(), 1)
	return resp.GetResults()[0]
}

// ruleOutcome returns the single aws-extended-support outcome of a result.
func ruleOutcome(t *testing.T, result *pbc.PolicyResult) *pbc.PolicyRuleOutcome {
	t.Helper()
	require.NotNil(t, result.GetEvaluation(), "want an evaluation, got %v", result)
	outcomes := result.GetEvaluation().GetOutcomes()
	require.Len(t, outcomes, 1)
	assert.Equal(t, SupportPolicyRuleID, outcomes[0].GetRuleId())
	return outcomes[0]
}

// TestEvaluateSupportPolicies_Outcomes fixes the rule outcome at each support
// phase for every covered resource family, using dates from the embedded
// calendar (internal/plugin/data/support-calendar.csv) and a 90-day horizon.
//
// FAIL rows carry the configured severity and a message naming the product,
// version, phase, and date. PASS rows carry no severity.
func TestEvaluateSupportPolicies_Outcomes(t *testing.T) {
	const horizon = 90
	tests := []struct {
		name     string
		resource *pbc.ResourceDescriptor
		at       string
		want     pbc.PolicyOutcome
		message  []string
	}{
		{
			name: "rds postgres extended during grace period",
			resource: policyResource(policyTypeRDS, map[string]string{
				"engine": "postgres", "engineVersion": "11.22",
			}),
			at:      "2024-03-15",
			want:    pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
			message: []string{"rds-postgresql", "11.22", "extended support", "2024-03-01"},
		},
		{
			name: "rds postgres extended while billed",
			resource: policyResource(policyTypeRDS, map[string]string{
				"engine": "postgres", "engine_version": "11.22",
			}),
			at:      "2026-12-17",
			want:    pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
			message: []string{"rds-postgresql", "11.22", "extended support", "2024-03-01"},
		},
		{
			name: "rds postgres end of life",
			resource: policyResource(policyTypeRDS, map[string]string{
				"engine": "postgres", "engineVersion": "11.22",
			}),
			at:      "2027-04-01",
			want:    pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
			message: []string{"rds-postgresql", "11.22", "end of", "2027-04-01"},
		},
		{
			name: "rds mysql standard beyond horizon",
			resource: policyResource(policyTypeRDS, map[string]string{
				"engine": "mysql", "engineVersion": "8.4.3",
			}),
			at:      "2026-12-17",
			want:    pbc.PolicyOutcome_POLICY_OUTCOME_PASS,
			message: []string{"rds-mysql", "8.4.3", "standard support", "2029-08-01"},
		},
		{
			name: "aurora postgres cluster extended",
			resource: policyResource(policyTypeAurora, map[string]string{
				"engine": "aurora-postgresql", "engineVersion": "13.9",
			}),
			at:      "2026-12-17",
			want:    pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
			message: []string{"aurora-postgresql", "13.9", "extended support", "2026-03-01"},
		},
		{
			name: "aurora mysql cluster extended during grace period",
			resource: policyResource(policyTypeAurora, map[string]string{
				"engine": "aurora-mysql", "engineVersion": "5.7.mysql_aurora.2.11.2",
			}),
			at:   "2024-11-15",
			want: pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
		},
		{
			name: "aurora mysql cluster instance standard",
			resource: policyResource(policyTypeAuroraMember, map[string]string{
				"engine": "aurora-mysql", "engineVersion": "8.0.mysql_aurora.3.05.2",
			}),
			at:   "2026-12-17",
			want: pbc.PolicyOutcome_POLICY_OUTCOME_PASS,
		},
		{
			name: "elasticache redis standard ending within horizon",
			resource: policyResource(policyTypeElastiCache, map[string]string{
				"engine": "redis", "engineVersion": "6.2",
			}),
			at:      "2026-12-17",
			want:    pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
			message: []string{"elasticache-redis", "6.2", "standard support", "2027-02-01", "90-day"},
		},
		{
			name: "elasticache redis 6.x, the Terraform and Pulumi spelling",
			resource: policyResource("aws:elasticache/replicationGroup:ReplicationGroup", map[string]string{
				"engine": "redis", "engineVersion": "6.x",
			}),
			at:      "2026-12-17",
			want:    pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
			message: []string{"elasticache-redis", "6.x", "2027-02-01"},
		},
		{
			name: "eks extended",
			resource: policyResource(policyTypeEKS, map[string]string{
				"version": "1.34",
			}),
			at:      "2026-12-17",
			want:    pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
			message: []string{"eks", "1.34", "extended support", "2026-12-02"},
		},
		{
			name: "eks standard beyond horizon",
			resource: policyResource(policyTypeEKS, map[string]string{
				"version": "1.37",
			}),
			at:   "2026-12-17",
			want: pbc.PolicyOutcome_POLICY_OUTCOME_PASS,
		},
		{
			name: "attributes read before tags",
			resource: &pbc.ResourceDescriptor{
				Provider:     providerAWS,
				ResourceType: policyTypeRDS,
				Tags:         map[string]string{"engine": "postgres", "engineVersion": "17.2"},
				Attributes: &structpb.Struct{Fields: map[string]*structpb.Value{
					"engineVersion": structpb.NewStringValue("11.22"),
				}},
			},
			at:   "2026-12-17",
			want: pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
		},
		{
			name: "region does not matter",
			resource: &pbc.ResourceDescriptor{
				Provider: providerAWS, ResourceType: policyTypeEKS, Region: "eu-west-1",
				Tags: map[string]string{"version": "1.31"},
			},
			at:   "2026-12-17",
			want: pbc.PolicyOutcome_POLICY_OUTCOME_FAIL,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome := ruleOutcome(t, evaluateOne(
				t, tt.resource, policyDate(t, tt.at), horizon, pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY))
			assert.Equal(t, tt.want, outcome.GetOutcome(), outcome.GetMessage())
			if tt.want == pbc.PolicyOutcome_POLICY_OUTCOME_FAIL {
				assert.Equal(t, pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY, outcome.GetSeverity())
			} else {
				assert.Equal(t, pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, outcome.GetSeverity())
			}
			for _, part := range tt.message {
				assert.Contains(t, outcome.GetMessage(), part)
			}
		})
	}
}

// TestEvaluateSupportPolicies_Boundaries pins the outcome on each side of the
// standard support end, the extended billing start, end of life, and the
// horizon. RDS MySQL 8.0 ends standard support on 2026-08-01 and extended
// support on 2029-08-01; RDS PostgreSQL 11 starts billing on 2024-04-01 after
// a grace period that began on 2024-03-01.
func TestEvaluateSupportPolicies_Boundaries(t *testing.T) {
	mysql80 := policyResource(policyTypeRDS, map[string]string{"engine": "mysql", "engineVersion": "8.0.40"})
	pg11 := policyResource(policyTypeRDS, map[string]string{"engine": "postgres", "engineVersion": "11.22"})
	standardEnd := policyDate(t, "2026-08-01")
	endOfLife := policyDate(t, "2029-08-01")
	billingStart := policyDate(t, "2024-04-01")

	const (
		pass = pbc.PolicyOutcome_POLICY_OUTCOME_PASS
		fail = pbc.PolicyOutcome_POLICY_OUTCOME_FAIL
	)
	atHorizon := standardEnd.AddDate(0, 0, -90)

	tests := []struct {
		name     string
		resource *pbc.ResourceDescriptor
		at       time.Time
		horizon  int
		want     pbc.PolicyOutcome
	}{
		{"zero horizon, just before standard end", mysql80, standardEnd.Add(-time.Nanosecond), 0, pass},
		{"zero horizon, at standard end", mysql80, standardEnd, 0, fail},
		{"deadline exactly at the horizon", mysql80, atHorizon, 90, fail},
		{"deadline just past the horizon", mysql80, atHorizon.Add(-time.Nanosecond), 90, pass},
		{"just before billing starts", pg11, billingStart.Add(-time.Nanosecond), 0, fail},
		{"at billing start", pg11, billingStart, 0, fail},
		{"just before end of life", mysql80, endOfLife.Add(-time.Nanosecond), 0, fail},
		{"at end of life", mysql80, endOfLife, 0, fail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome := ruleOutcome(t, evaluateOne(
				t, tt.resource, tt.at, tt.horizon, pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY))
			assert.Equal(t, tt.want, outcome.GetOutcome(), outcome.GetMessage())
		})
	}
}

// TestEvaluateSupportPolicies_HorizonMatchesRecommendations checks that the rule
// and the version upgrade recommendation share one horizon boundary: a
// deadline exactly at the horizon counts as within it for both.
func TestEvaluateSupportPolicies_HorizonMatchesRecommendations(t *testing.T) {
	deadline := policyDate(t, "2026-08-01")
	assert.True(t, withinSupportHorizon(deadline, deadline.AddDate(0, 0, -90), 90))
	assert.False(t, withinSupportHorizon(deadline, deadline.AddDate(0, 0, -90).Add(-time.Nanosecond), 90))
}

// TestEvaluateSupportPolicies_Unknown verifies that a resource the rule covers
// but cannot evaluate gets no result: neither an evaluation nor an error, and
// never PASS. This covers a missing, unknown, unparseable, or uncalendared
// version, and a missing, unknown, or unrecognized engine.
func TestEvaluateSupportPolicies_Unknown(t *testing.T) {
	at := policyDate(t, "2026-12-17")
	tests := []struct {
		name     string
		resource *pbc.ResourceDescriptor
	}{
		{"rds version absent", policyResource(policyTypeRDS, map[string]string{"engine": "postgres"})},
		{"rds version unknown in tag", policyResource(policyTypeRDS, map[string]string{
			"engine": "postgres", "engineVersion": pulumiUnknownValue,
		})},
		{"rds version unknown in attribute", &pbc.ResourceDescriptor{
			Provider: providerAWS, ResourceType: policyTypeRDS,
			Tags: map[string]string{"engine": "postgres"},
			Attributes: &structpb.Struct{Fields: map[string]*structpb.Value{
				"engineVersion": structpb.NewStringValue(pulumiUnknownValue),
			}},
		}},
		{"rds version unparseable", policyResource(policyTypeRDS, map[string]string{
			"engine": "postgres", "engineVersion": "latest",
		})},
		{"rds version not in calendar", policyResource(policyTypeRDS, map[string]string{
			"engine": "postgres", "engineVersion": "9.5.25",
		})},
		{"rds engine absent", policyResource(policyTypeRDS, map[string]string{"engineVersion": "8.0.40"})},
		{"rds engine unknown", policyResource(policyTypeRDS, map[string]string{
			"engine": pulumiUnknownValue, "engineVersion": "8.0.40",
		})},
		{"rds engine unrecognized", policyResource(policyTypeRDS, map[string]string{
			"engine": "postgress", "engineVersion": "11.22",
		})},
		{"aurora engine on a plain instance", policyResource(policyTypeRDS, map[string]string{
			"engine": "aurora-postgresql", "engineVersion": "11.9",
		})},
		{"elasticache engine absent", policyResource(policyTypeElastiCache, map[string]string{"engineVersion": "6.2"})},
		{"elasticache engine unrecognized", policyResource(policyTypeElastiCache, map[string]string{
			"engine": "redis-oss", "engineVersion": "6.2",
		})},
		{"elasticache redis version not in calendar", policyResource(policyTypeElastiCache, map[string]string{
			"engine": "redis", "engineVersion": "7.1",
		})},
		{"eks version absent", policyResource(policyTypeEKS, nil)},
		{"eks version not in calendar", policyResource(policyTypeEKS, map[string]string{"version": "1.99"})},
		{"eks version unknown in attribute, known in tag", &pbc.ResourceDescriptor{
			Provider: providerAWS, ResourceType: policyTypeEKS,
			Tags: map[string]string{"version": "1.37"},
			Attributes: &structpb.Struct{Fields: map[string]*structpb.Value{
				"version": structpb.NewStringValue(pulumiUnknownValue),
			}},
		}},
		{"rds engine unknown in attribute, known in tag", &pbc.ResourceDescriptor{
			Provider: providerAWS, ResourceType: policyTypeRDS,
			Tags: map[string]string{"engine": "postgres", "engineVersion": "11.22"},
			Attributes: &structpb.Struct{Fields: map[string]*structpb.Value{
				"engine": structpb.NewStringValue(pulumiUnknownValue),
			}},
		}},
		{"aurora mysql version malformed", policyResource("aws:rds/cluster:Cluster", map[string]string{
			"engine": "aurora-mysql", "engineVersion": "3.invalid",
		})},
		{"aurora mysql version suffix malformed", policyResource("aws:rds/cluster:Cluster", map[string]string{
			"engine": "aurora-mysql", "engineVersion": "8.0.mysql_aurora.invalid",
		})},
		{"eks version wildcard", policyResource(policyTypeEKS, map[string]string{"version": "1.37.x"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluateOne(t, tt.resource, at, 90, pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY)
			assert.Nil(t, result.GetResult(), "want unknown, got %v", result)
		})
	}
}

// TestEvaluateSupportPolicies_NotApplicable verifies that the rule reports
// NOT_APPLICABLE, with a reason, for resource types it does not cover, other
// providers, and engines that have no AWS extended support.
func TestEvaluateSupportPolicies_NotApplicable(t *testing.T) {
	at := policyDate(t, "2026-12-17")
	tests := []struct {
		name     string
		resource *pbc.ResourceDescriptor
	}{
		{"ec2 instance", policyResource("aws:ec2/instance:Instance", map[string]string{"version": "1.31"})},
		{"eks node group", policyResource("aws:eks/nodeGroup:NodeGroup", map[string]string{"version": "1.31"})},
		{"s3 bucket", policyResource("aws:s3/bucket:Bucket", nil)},
		{"kubernetes deployment", &pbc.ResourceDescriptor{
			Provider: "kubernetes", ResourceType: "kubernetes:apps/v1:Deployment",
		}},
		{"custom provider", &pbc.ResourceDescriptor{Provider: "custom", ResourceType: "compute:instance"}},
		{"foreign provider with an aws type", &pbc.ResourceDescriptor{
			Provider: "azure", ResourceType: policyTypeEKS, Tags: map[string]string{"version": "1.31"},
		}},
		{"rds oracle", policyResource(policyTypeRDS, map[string]string{"engine": "oracle-ee", "engineVersion": "19"})},
		{"rds sql server", policyResource(policyTypeRDS, map[string]string{
			"engine": "sqlserver-se", "engineVersion": "15.00",
		})},
		{"rds mariadb", policyResource(policyTypeRDS, map[string]string{"engine": "mariadb", "engineVersion": "10.6"})},
		{"elasticache memcached", policyResource(policyTypeElastiCache, map[string]string{
			"engine": "memcached", "engineVersion": "1.6.22",
		})},
		{"elasticache valkey", policyResource(policyTypeElastiCache, map[string]string{
			"engine": "valkey", "engineVersion": "8.0",
		})},
		{"aws-native eks node group", &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:eks:Nodegroup",
			Tags: map[string]string{"version": "1.31"},
		}},
		{"aws-native rds proxy", &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:rds:DbProxy",
			Tags: map[string]string{"engineFamily": "POSTGRESQL"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome := ruleOutcome(t, evaluateOne(t, tt.resource, at, 90, pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY))
			assert.Equal(t, pbc.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE, outcome.GetOutcome())
			assert.Equal(t, pbc.PolicySeverity_POLICY_SEVERITY_UNSPECIFIED, outcome.GetSeverity())
			assert.NotEmpty(t, outcome.GetMessage())
		})
	}
}

// TestEvaluateSupportPolicies_AWSNativeTokens verifies that aws-native tokens
// whose classic twin the rule covers are judged the same way, including the
// Aurora cluster and ElastiCache tokens the cost RPCs refuse or decline: the
// rule reads only engine and version, which those schemas carry.
func TestEvaluateSupportPolicies_AWSNativeTokens(t *testing.T) {
	at := policyDate(t, "2026-12-17")
	tests := []struct {
		name     string
		resource *pbc.ResourceDescriptor
	}{
		{"rds db instance", &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:rds:DbInstance",
			Tags: map[string]string{"engine": "postgres", "engineVersion": "11.22"},
		}},
		{"eks cluster", &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:eks:Cluster",
			Tags: map[string]string{"version": "1.34"},
		}},
		{"aurora db cluster", &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:rds:DbCluster",
			Attributes: &structpb.Struct{Fields: map[string]*structpb.Value{
				"engine":        structpb.NewStringValue("aurora-postgresql"),
				"engineVersion": structpb.NewStringValue("13.9"),
			}},
		}},
		{"aurora db instance in a cluster", &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:rds:DbInstance",
			Attributes: &structpb.Struct{Fields: map[string]*structpb.Value{
				"engine":              structpb.NewStringValue("aurora-postgresql"),
				"engineVersion":       structpb.NewStringValue("13.9"),
				"dbClusterIdentifier": structpb.NewStringValue("orders"),
			}},
		}},
		{"aurora db instance in a cluster created at preview", &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:rds:DbInstance",
			Tags: map[string]string{
				"engine": "aurora-mysql", "engineVersion": "5.7.mysql_aurora.2.11.2",
				"dbClusterIdentifier": pulumiUnknownValue,
			},
		}},
		{"elasticache cache cluster", &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:elasticache:CacheCluster",
			Attributes: &structpb.Struct{Fields: map[string]*structpb.Value{
				"engine":        structpb.NewStringValue("redis"),
				"engineVersion": structpb.NewStringValue("5.0.6"),
			}},
		}},
		{"elasticache replication group", &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:elasticache:ReplicationGroup",
			Attributes: &structpb.Struct{Fields: map[string]*structpb.Value{
				"engine":        structpb.NewStringValue("redis"),
				"engineVersion": structpb.NewStringValue("5.0.6"),
			}},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome := ruleOutcome(t, evaluateOne(t, tt.resource, at, 90, pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY))
			assert.Equal(t, pbc.PolicyOutcome_POLICY_OUTCOME_FAIL, outcome.GetOutcome())
		})
	}
}

// TestEvaluateSupportPolicies_NativeAuroraInstanceNeedsCluster verifies that
// an aws-native DbInstance with an Aurora engine is judged as a cluster member
// only when it names a cluster. Without dbClusterIdentifier it gets no result,
// as a classic rds/instance with an Aurora engine does, and never PASS.
func TestEvaluateSupportPolicies_NativeAuroraInstanceNeedsCluster(t *testing.T) {
	at := policyDate(t, "2026-12-17")
	for _, cluster := range []string{"", "  "} {
		resource := &pbc.ResourceDescriptor{
			Provider: "aws-native", ResourceType: "aws-native:rds:DbInstance",
			Tags: map[string]string{
				"engine": "aurora-postgresql", "engineVersion": "13.9", "dbClusterIdentifier": cluster,
			},
		}
		result := evaluateOne(t, resource, at, 90, pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY)
		assert.Nil(t, result.GetResult(), "dbClusterIdentifier %q: want unknown, got %v", cluster, result)
	}
}

// TestEvaluateSupportPolicies_IgnoresPricingOverrides verifies that the rule
// judges the version phase only: a support_type pricing override and an EKS
// standard upgrade policy do not turn a FAIL into a PASS.
func TestEvaluateSupportPolicies_IgnoresPricingOverrides(t *testing.T) {
	at := policyDate(t, "2026-12-17")
	tests := []struct {
		name     string
		resource *pbc.ResourceDescriptor
	}{
		{"rds support_type standard", policyResource(policyTypeRDS, map[string]string{
			"engine": "postgres", "engineVersion": "11.22", "support_type": "standard",
		})},
		{"eks upgrade policy standard", policyResource(policyTypeEKS, map[string]string{
			"version": "1.34", "upgrade_policy": "STANDARD",
		})},
		{"eks supportType standard", policyResource(policyTypeEKS, map[string]string{
			"version": "1.34", "supportType": "standard",
		})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome := ruleOutcome(t, evaluateOne(t, tt.resource, at, 90, pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY))
			assert.Equal(t, pbc.PolicyOutcome_POLICY_OUTCOME_FAIL, outcome.GetOutcome())
		})
	}
}

// TestEvaluateSupportPolicies_BatchOrder verifies one result per resource, in
// request order, across PASS, FAIL, NOT_APPLICABLE, and unknown answers.
func TestEvaluateSupportPolicies_BatchOrder(t *testing.T) {
	req := &pbc.EvaluatePoliciesRequest{Resources: []*pbc.ResourceDescriptor{
		policyResource(policyTypeEKS, map[string]string{"version": "1.37"}),
		policyResource(policyTypeEKS, map[string]string{"version": "1.31"}),
		policyResource("aws:s3/bucket:Bucket", nil),
		policyResource(policyTypeEKS, nil),
	}}
	resp, err := EvaluateSupportPolicies(
		req, policyDate(t, "2026-12-17"), 90, pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY)
	require.NoError(t, err)
	require.NoError(t, pluginsdk.ValidateEvaluatePoliciesResponse(req, resp))
	require.Len(t, resp.GetResults(), 4)
	assert.Equal(t, pbc.PolicyOutcome_POLICY_OUTCOME_PASS, ruleOutcome(t, resp.GetResults()[0]).GetOutcome())
	assert.Equal(t, pbc.PolicyOutcome_POLICY_OUTCOME_FAIL, ruleOutcome(t, resp.GetResults()[1]).GetOutcome())
	assert.Equal(t, pbc.PolicyOutcome_POLICY_OUTCOME_NOT_APPLICABLE, ruleOutcome(t, resp.GetResults()[2]).GetOutcome())
	assert.Nil(t, resp.GetResults()[3].GetResult())
}

// TestEvaluateSupportPolicies_InvalidRequest verifies that the SDK request
// rules apply: an empty batch, an oversize batch, and a resource without a
// provider or type are InvalidArgument.
func TestEvaluateSupportPolicies_InvalidRequest(t *testing.T) {
	oversize := make([]*pbc.ResourceDescriptor, 101)
	for i := range oversize {
		oversize[i] = policyResource(policyTypeEKS, nil)
	}
	tests := []struct {
		name string
		req  *pbc.EvaluatePoliciesRequest
	}{
		{"nil request", nil},
		{"empty batch", &pbc.EvaluatePoliciesRequest{}},
		{"oversize batch", &pbc.EvaluatePoliciesRequest{Resources: oversize}},
		{"no provider", &pbc.EvaluatePoliciesRequest{Resources: []*pbc.ResourceDescriptor{
			{ResourceType: policyTypeEKS},
		}}},
		{"no resource type", &pbc.EvaluatePoliciesRequest{Resources: []*pbc.ResourceDescriptor{
			{Provider: providerAWS},
		}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := EvaluateSupportPolicies(
				tt.req, policyDate(t, "2026-12-17"), 90, pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY)
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
}

// TestSupportPolicySource_OffIsUnchanged verifies that the plain plugin, which
// main serves when FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY is unset or off,
// neither implements pluginsdk.PolicySourceProvider (so the SDK registers no
// PolicySourceService) nor advertises PLUGIN_CAPABILITY_POLICY_SOURCE.
func TestSupportPolicySource_OffIsUnchanged(t *testing.T) {
	p := NewAWSPublicPlugin("us-east-1", "test-version", newMockPricingClient("us-east-1", "USD"), zerolog.Nop())

	_, served := any(p).(pluginsdk.PolicySourceProvider)
	assert.False(t, served)

	info, err := p.GetPluginInfo(context.Background(), &pbc.GetPluginInfoRequest{})
	require.NoError(t, err)
	assert.NotContains(t, info.GetCapabilities(), pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)
}

// TestSupportPolicySource_On verifies the wrapper main serves when the setting
// is advisory or mandatory: it advertises the capability once after the
// plugin's own list, and fails an EKS 1.31 cluster
// (past end of life since 2026-11-26) with the configured severity.
func TestSupportPolicySource_On(t *testing.T) {
	p := NewAWSPublicPlugin("us-east-1", "test-version", newMockPricingClient("us-east-1", "USD"), zerolog.Nop())
	base, err := p.GetPluginInfo(context.Background(), &pbc.GetPluginInfoRequest{})
	require.NoError(t, err)

	for _, severity := range []pbc.PolicySeverity{
		pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY, pbc.PolicySeverity_POLICY_SEVERITY_MANDATORY,
	} {
		t.Run(severity.String(), func(t *testing.T) {
			source := NewSupportPolicySource(p, severity)

			info, err := source.GetPluginInfo(context.Background(), &pbc.GetPluginInfoRequest{})
			require.NoError(t, err)
			want := append(slices.Clone(base.GetCapabilities()), pbc.PluginCapability_PLUGIN_CAPABILITY_POLICY_SOURCE)
			assert.Equal(t, want, info.GetCapabilities())

			resp, err := source.EvaluatePolicies(context.Background(), &pbc.EvaluatePoliciesRequest{
				Resources: []*pbc.ResourceDescriptor{
					policyResource(policyTypeEKS, map[string]string{"version": "1.31"}),
				},
			})
			require.NoError(t, err)
			require.Len(t, resp.GetResults(), 1)
			outcome := ruleOutcome(t, resp.GetResults()[0])
			assert.Equal(t, pbc.PolicyOutcome_POLICY_OUTCOME_FAIL, outcome.GetOutcome())
			assert.Equal(t, severity, outcome.GetSeverity())
		})
	}
}

// TestSupportPolicySource_Conformance runs the finfocus-spec policy source
// conformance suite against the region binary's wrapper.
func TestSupportPolicySource_Conformance(t *testing.T) {
	p := NewAWSPublicPlugin("us-east-1", "test-version", newMockPricingClient("us-east-1", "USD"), zerolog.Nop())
	plugintesting.RunPolicySourceConformance(t, NewSupportPolicySource(p, pbc.PolicySeverity_POLICY_SEVERITY_ADVISORY))
}
