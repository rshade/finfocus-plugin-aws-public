package plugin

import (
	"bytes"
	"encoding/json"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Rates from the us-east-1 Price List (RDS 2026-12-02, ElastiCache 2026-11-25).
const (
	esPostgresM5Large = 0.178 // db.m5.large PostgreSQL, 2 vCPU
	esMySQLM5Large    = 0.171 // db.m5.large MySQL, 2 vCPU
	esGP2PerGBMonth   = 0.115
	esRDSYear12       = 0.10 // per vCPU-hour, MySQL 8.0 and PostgreSQL 11
	esRDSYear3        = 0.20
)

// newExtendedSupportPlugin returns a plugin whose mock carries the us-east-1
// instance, storage, and extended support rates used by the spec examples.
func newExtendedSupportPlugin() *AWSPublicPlugin {
	mock := newMockPricingClient("us-east-1", "USD")
	mock.rdsInstancePrices["db.m5.large/PostgreSQL"] = esPostgresM5Large
	mock.rdsInstancePrices["db.m5.large/MySQL"] = esMySQLM5Large
	mock.rdsInstancePrices["db.m5.large/MariaDB"] = 0.171
	mock.rdsInstancePrices["db.t3.medium/MySQL"] = 0.068
	mock.rdsInstanceVCPUs["db.m5.large/PostgreSQL"] = 2
	mock.rdsInstanceVCPUs["db.m5.large/MySQL"] = 2
	mock.rdsInstanceVCPUs["db.m5.large/MariaDB"] = 2
	mock.rdsStoragePrices["gp2"] = esGP2PerGBMonth
	mock.rdsExtendedRates["PostgreSQL/11/1-2"] = esRDSYear12
	mock.rdsExtendedRates["PostgreSQL/11/3"] = esRDSYear3
	mock.rdsExtendedRates["MySQL/8.0/1-2"] = esRDSYear12
	mock.rdsExtendedRates["MySQL/8.0/3"] = esRDSYear3
	mock.elasticachePrices["cache.r6g.large:Redis"] = 0.206
	mock.elasticachePrices["cache.r6g.large:Valkey"] = 0.165
	mock.elasticachePrices["cache.t4g.micro:Redis"] = 0.016
	mock.cacheExtendedRates["cache.r6g.large:Redis:1-2"] = 0.165
	mock.cacheExtendedRates["cache.r6g.large:Redis:3"] = 0.33
	return NewAWSPublicPlugin("us-east-1", "test-version", mock, zerolog.Nop())
}

// projected runs GetProjectedCost and requires success.
func projected(t *testing.T, plugin *AWSPublicPlugin, resource *pbc.ResourceDescriptor) *pbc.GetProjectedCostResponse {
	t.Helper()
	resp, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: resource})
	require.NoError(t, err)
	return resp
}

// requireValidBreakdown checks the breakdown with the SDK validator, which
// requires the entries to sum to cost_per_month.
func requireValidBreakdown(t *testing.T, resp *pbc.GetProjectedCostResponse) {
	t.Helper()
	require.NotEmpty(t, resp.GetCostBreakdown())
	require.NoError(t, pluginsdk.ValidateGetProjectedCostResponse(resp))
}

// requireInvalidResource checks for InvalidArgument with ERROR_CODE_INVALID_RESOURCE.
func requireInvalidResource(t *testing.T, err error, wantMsg string) {
	t.Helper()
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok, "want a gRPC status, got %v", err)
	assert.Equal(t, codes.InvalidArgument, st.Code())
	assert.Equal(t, wantMsg, st.Message())
	var code pbc.ErrorCode
	for _, d := range st.Details() {
		if detail, isDetail := d.(*pbc.ErrorDetail); isDetail {
			code = detail.GetCode()
		}
	}
	assert.Equal(t, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE, code)
}

// TestRDSExtendedSupport_Priced verifies the RDS extended support fee is
// priced per vCPU-hour when support_type is "extended".
//
// db.m5.large PostgreSQL 11 with 100 GB gp2 costs 129.94 compute + 11.50
// storage; the fee adds 2 vCPU x $0.10 x 730 = 146.00 in years 1-2 and
// 2 x $0.20 x 730 = 292.00 in year 3. unit_price stays the instance hourly
// rate, and the breakdown must pass the SDK validator.
func TestRDSExtendedSupport_Priced(t *testing.T) {
	plugin := newExtendedSupportPlugin()
	base := map[string]string{"engine": "postgres", "allocatedStorage": "100", "storageType": "gp2"}
	with := func(extra map[string]string) map[string]string {
		tags := make(map[string]string, len(base)+len(extra))
		maps.Copy(tags, base)
		maps.Copy(tags, extra)
		return tags
	}

	tests := []struct {
		name         string
		resource     *pbc.ResourceDescriptor
		wantFee      float64
		wantDetail   string
		wantDefaults string
	}{
		{
			name: "default year 1-2",
			resource: goldenRDS(with(map[string]string{
				"engine_version": "11.22", "support_type": "extended",
			}), nil),
			wantFee:      146.0,
			wantDetail:   "RDS db.m5.large PostgreSQL, 730 hrs/month + 100GB gp2 storage + extended support year 1-2, 2 vCPU x $0.1000/vCPU-hr",
			wantDefaults: "extended_support_year=1-2",
		},
		{
			name: "year 3",
			resource: goldenRDS(with(map[string]string{
				"engine_version": "11.22", "support_type": "extended", "extended_support_year": "3",
			}), nil),
			wantFee:    292.0,
			wantDetail: "RDS db.m5.large PostgreSQL, 730 hrs/month + 100GB gp2 storage + extended support year 3, 2 vCPU x $0.2000/vCPU-hr",
		},
		{
			name: "explicit year 1-2",
			resource: goldenRDS(with(map[string]string{
				"engine_version": "11.22", "support_type": "extended", "extended_support_year": "1-2",
			}), nil),
			wantFee:    146.0,
			wantDetail: "RDS db.m5.large PostgreSQL, 730 hrs/month + 100GB gp2 storage + extended support year 1-2, 2 vCPU x $0.1000/vCPU-hr",
		},
		{
			name: "year 2 is the 1-2 rate",
			resource: goldenRDS(with(map[string]string{
				"engine_version": "11.22", "support_type": "extended", "extended_support_year": "2",
			}), nil),
			wantFee:    146.0,
			wantDetail: "RDS db.m5.large PostgreSQL, 730 hrs/month + 100GB gp2 storage + extended support year 1-2, 2 vCPU x $0.1000/vCPU-hr",
		},
		{
			name: "upper case support type",
			resource: goldenRDS(with(map[string]string{
				"engine_version": "11.22", "support_type": "EXTENDED",
			}), nil),
			wantFee:      146.0,
			wantDetail:   "RDS db.m5.large PostgreSQL, 730 hrs/month + 100GB gp2 storage + extended support year 1-2, 2 vCPU x $0.1000/vCPU-hr",
			wantDefaults: "extended_support_year=1-2",
		},
		{
			name: "pulumi names on attributes",
			resource: goldenRDS(nil, map[string]any{
				"engine": "postgres", "engineVersion": "11.22", "allocatedStorage": 100, "storageType": "gp2",
				"supportType": "Extended", "extendedSupportYear": "3",
			}),
			wantFee:    292.0,
			wantDetail: "RDS db.m5.large PostgreSQL, 730 hrs/month + 100GB gp2 storage + extended support year 3, 2 vCPU x $0.2000/vCPU-hr",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp := projected(t, plugin, tc.resource)

			requireValidBreakdown(t, resp)
			assert.InDelta(t, 129.94, resp.GetCostBreakdown()[breakdownCompute], 1e-9)
			assert.InDelta(t, 11.5, resp.GetCostBreakdown()[breakdownStorage], 1e-9)
			assert.InDelta(t, tc.wantFee, resp.GetCostBreakdown()[breakdownExtendedSupport], 1e-9)
			assert.InDelta(t, 129.94+11.5+tc.wantFee, resp.GetCostPerMonth(), 1e-9)
			assert.InDelta(t, esPostgresM5Large, resp.GetUnitPrice(), 1e-12)
			assert.Equal(t, tc.wantDetail, resp.GetBillingDetail())
			assert.Equal(t, tc.wantDefaults, resp.GetMetadata()[metadataKeyDefaultsApplied])
		})
	}
}

// TestRDSExtendedSupport_DefaultEngineIsMySQL verifies that with no engine
// input the fee uses MySQL, the same engine as the instance rate, and the
// engine default is recorded once, as without the fee.
func TestRDSExtendedSupport_DefaultEngineIsMySQL(t *testing.T) {
	plugin := newExtendedSupportPlugin()

	resp := projected(t, plugin, goldenRDS(map[string]string{
		"engine_version": "8.0.35", "support_type": "extended", "allocatedStorage": "100", "storageType": "gp2",
	}, nil))

	requireValidBreakdown(t, resp)
	assert.InDelta(t, 146.0, resp.GetCostBreakdown()[breakdownExtendedSupport], 1e-9)
	assert.InDelta(t, esMySQLM5Large, resp.GetUnitPrice(), 1e-12)
	assert.Equal(t,
		"RDS db.m5.large MySQL, 730 hrs/month + 100GB gp2 storage (engine defaulted to MySQL)"+
			" + extended support year 1-2, 2 vCPU x $0.1000/vCPU-hr",
		resp.GetBillingDetail())
	assert.Equal(t, "engine=mysql,extended_support_year=1-2", resp.GetMetadata()[metadataKeyDefaultsApplied])
}

// TestRDSExtendedSupport_NotPriced verifies a requested fee that cannot be
// priced leaves the untagged estimate unchanged and says why.
//
// The phase is never inferred and no rate is guessed: the cost, unit price,
// and metadata equal the response without support_type, there is no
// breakdown, and the billing detail ends with the reason.
func TestRDSExtendedSupport_NotPriced(t *testing.T) {
	plugin := newExtendedSupportPlugin()

	tests := []struct {
		name       string
		sku        string
		tags       map[string]string
		wantReason string
	}{
		{"no engine version", "db.m5.large",
			map[string]string{"engine": "postgres"}, "engine_version is required"},
		{"aurora engine", "db.m5.large",
			map[string]string{"engine": "aurora-postgresql", "engine_version": "13.7"},
			"engine aurora-postgresql is not supported"},
		{"no rate for mariadb", "db.m5.large",
			map[string]string{"engine": "mariadb", "engine_version": "10.6"},
			"no price published for MariaDB 10.6 in year 1-2"},
		{"version without a rate", "db.m5.large",
			map[string]string{"engine": "mysql", "engine_version": "8.4.3"},
			"no price published for MySQL 8.4.3 in year 1-2"},
		{"no rate for year 3 of a version", "db.m5.large",
			map[string]string{"engine": "mysql", "engine_version": "5.7.44", "extended_support_year": "3"},
			"no price published for MySQL 5.7.44 in year 3"},
		{"vCPU unknown", "db.t3.medium",
			map[string]string{"engine": "mysql", "engine_version": "8.0.35"},
			"vCPU count unknown for db.t3.medium"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			standardTags := maps.Clone(tc.tags)
			standardTags[aliasSupportType] = "standard"
			standard := goldenRDS(standardTags, nil)
			standard.Sku = tc.sku
			want := projected(t, plugin, standard)

			tags := map[string]string{"support_type": "extended"}
			maps.Copy(tags, tc.tags)
			tagged := goldenRDS(tags, nil)
			tagged.Sku = tc.sku
			got := projected(t, plugin, tagged)

			assert.Empty(t, got.GetCostBreakdown())
			assert.InDelta(t, want.GetCostPerMonth(), got.GetCostPerMonth(), 1e-12)
			assert.InDelta(t, want.GetUnitPrice(), got.GetUnitPrice(), 1e-12)
			assert.Equal(t, want.GetMetadata(), got.GetMetadata())
			assert.Equal(t, want.GetBillingDetail()+" (extended support not priced: "+tc.wantReason+")",
				got.GetBillingDetail())
		})
	}
}

// TestRDSExtendedSupport_InvalidYear verifies an unknown year on a requested
// fee is rejected rather than guessed, and that an empty year is the default.
// Without support_type=extended the year is not read (see the golden test
// rds_year_without_support_type).
func TestRDSExtendedSupport_InvalidYear(t *testing.T) {
	plugin := newExtendedSupportPlugin()

	for _, year := range []string{"4", "year 3"} {
		t.Run(year, func(t *testing.T) {
			_, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{
				Resource: goldenRDS(map[string]string{
					"engine": "mysql", "engine_version": "8.0.35",
					"support_type": "extended", "extended_support_year": year,
				}, nil),
			})
			requireInvalidResource(t, err, `invalid extended_support_year "`+year+`": use "1-2" or "3"`)
		})
	}

	t.Run("empty is the default", func(t *testing.T) {
		resp := projected(t, plugin, goldenRDS(map[string]string{
			"engine": "mysql", "engine_version": "8.0.35",
			"support_type": "extended", "extended_support_year": "",
		}, nil))
		requireValidBreakdown(t, resp)
		assert.Contains(t, resp.GetMetadata()[metadataKeyDefaultsApplied], "extended_support_year=1-2")
	})
}

// goldenElastiCacheAttrs builds an ElastiCache descriptor with attributes.
func goldenElastiCacheAttrs(attrs map[string]any) *pbc.ResourceDescriptor {
	r := goldenElastiCache(nil)
	r.Attributes = goldenRDS(nil, attrs).GetAttributes()
	return r
}

// TestElastiCacheExtendedSupport_Priced verifies the ElastiCache extended
// support fee is priced per node-hour for a Redis cluster.
//
// 2 x cache.r6g.large Redis costs 300.76 for the nodes; the fee adds
// 2 x $0.165 x 730 = 240.90 in years 1-2 and 2 x $0.33 x 730 = 481.80 in
// year 3. unit_price stays the node hourly rate.
func TestElastiCacheExtendedSupport_Priced(t *testing.T) {
	plugin := newExtendedSupportPlugin()

	tests := []struct {
		name         string
		resource     *pbc.ResourceDescriptor
		wantCompute  float64
		wantFee      float64
		wantDetail   string
		wantDefaults string
	}{
		{
			name: "two nodes default year",
			resource: goldenElastiCache(map[string]string{
				"engine": "redis", "num_nodes": "2", "support_type": "extended",
			}),
			wantCompute:  300.76,
			wantFee:      240.9,
			wantDetail:   "ElastiCache cache.r6g.large (redis), 2 nodes, 730 hrs/month + extended support year 1-2, 2 nodes x $0.1650/node-hr",
			wantDefaults: "extended_support_year=1-2",
		},
		{
			name: "pulumi names on attributes, year 3",
			resource: goldenElastiCacheAttrs(map[string]any{
				"engine": "redis", "numCacheNodes": 2, "supportType": "Extended", "extendedSupportYear": "3",
			}),
			wantCompute: 300.76,
			wantFee:     481.8,
			wantDetail:  "ElastiCache cache.r6g.large (redis), 2 nodes, 730 hrs/month + extended support year 3, 2 nodes x $0.3300/node-hr",
		},
		{
			name: "engine defaults to redis",
			resource: goldenElastiCache(map[string]string{
				"supportType": "extended", "extended_support_year": "1",
			}),
			wantCompute:  150.38,
			wantFee:      120.45,
			wantDetail:   "ElastiCache cache.r6g.large (redis), 1 node, 730 hrs/month + extended support year 1-2, 1 node x $0.1650/node-hr",
			wantDefaults: "engine=redis,num_nodes=1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp := projected(t, plugin, tc.resource)

			requireValidBreakdown(t, resp)
			assert.Len(t, resp.GetCostBreakdown(), 2)
			assert.InDelta(t, tc.wantCompute, resp.GetCostBreakdown()[breakdownCompute], 1e-9)
			assert.InDelta(t, tc.wantFee, resp.GetCostBreakdown()[breakdownExtendedSupport], 1e-9)
			assert.InDelta(t, tc.wantCompute+tc.wantFee, resp.GetCostPerMonth(), 1e-9)
			assert.InDelta(t, 0.206, resp.GetUnitPrice(), 1e-12)
			assert.Equal(t, tc.wantDetail, resp.GetBillingDetail())
			assert.Equal(t, tc.wantDefaults, resp.GetMetadata()[metadataKeyDefaultsApplied])
		})
	}
}

// TestElastiCacheExtendedSupport_NotPriced verifies engines and node types
// without a published fee leave the estimate unchanged and say why.
func TestElastiCacheExtendedSupport_NotPriced(t *testing.T) {
	plugin := newExtendedSupportPlugin()

	tests := []struct {
		name       string
		sku        string
		engine     string
		wantReason string
	}{
		{"valkey", "cache.r6g.large", "valkey", "no price published for cache.r6g.large Valkey in year 1-2"},
		{"node type without a row", "cache.t4g.micro", "redis",
			"no price published for cache.t4g.micro Redis in year 1-2"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			untagged := goldenElastiCache(map[string]string{"engine": tc.engine})
			untagged.Sku = tc.sku
			want := projected(t, plugin, untagged)

			tagged := goldenElastiCache(map[string]string{"engine": tc.engine, "support_type": "extended"})
			tagged.Sku = tc.sku
			got := projected(t, plugin, tagged)

			assert.Empty(t, got.GetCostBreakdown())
			assert.InDelta(t, want.GetCostPerMonth(), got.GetCostPerMonth(), 1e-12)
			assert.Equal(t, want.GetMetadata(), got.GetMetadata())
			assert.Equal(t, want.GetBillingDetail()+" (extended support not priced: "+tc.wantReason+")",
				got.GetBillingDetail())
		})
	}
}

// TestElastiCacheExtendedSupport_InvalidYear verifies an unknown year on a
// requested fee is rejected for ElastiCache too.
func TestElastiCacheExtendedSupport_InvalidYear(t *testing.T) {
	plugin := newExtendedSupportPlugin()

	for _, year := range []string{"4", "year 3"} {
		t.Run(year, func(t *testing.T) {
			_, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{
				Resource: goldenElastiCache(map[string]string{
					"engine": "redis", "support_type": "extended", "extended_support_year": year,
				}),
			})
			requireInvalidResource(t, err, `invalid extended_support_year "`+year+`": use "1-2" or "3"`)
		})
	}
}

// TestExtendedSupport_ActualCostIncludesFee verifies GetActualCost prices from
// the same estimators, so the fee is included and pro-rated by runtime.
func TestExtendedSupport_ActualCostIncludesFee(t *testing.T) {
	plugin := newExtendedSupportPlugin()
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		resource *pbc.ResourceDescriptor
		monthly  float64
	}{
		{"rds", goldenRDS(map[string]string{
			"engine": "postgres", "engine_version": "11.22", "allocatedStorage": "100", "storageType": "gp2",
			"support_type": "extended",
		}, nil), 287.44},
		{"elasticache", goldenElastiCache(map[string]string{
			"engine": "redis", "num_nodes": "2", "support_type": "extended", "extended_support_year": "3",
		}), 782.56},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.InDelta(t, tc.monthly, projected(t, plugin, tc.resource).GetCostPerMonth(), 1e-9)

			resp, err := plugin.GetActualCost(t.Context(), &pbc.GetActualCostRequest{
				ResourceId: "extended-" + tc.name,
				Start:      timestamppb.New(from),
				End:        timestamppb.New(from.Add(365 * time.Hour)),
				Resource:   tc.resource,
			})
			require.NoError(t, err)
			require.Len(t, resp.GetResults(), 1)
			assert.InDelta(t, tc.monthly/2, resp.GetResults()[0].GetCost(), 0.01)
		})
	}
}

// TestRDSExtendedSupport_PricingSpec verifies GetPricingSpec for RDS keeps the
// instance hourly rate and states the fee as an assumption.
func TestRDSExtendedSupport_PricingSpec(t *testing.T) {
	plugin := newExtendedSupportPlugin()

	tests := []struct {
		name string
		tags map[string]string
		want string
	}{
		{"priced", map[string]string{"engine": "postgres", "engine_version": "11.22", "support_type": "extended"},
			"Extended support year 1-2: $0.1000 per vCPU-hour x 2 vCPU, billed in addition"},
		{"not priced", map[string]string{"engine": "postgres", "support_type": "extended"},
			"Extended support not priced: engine_version is required"},
		{"invalid year", map[string]string{
			"engine": "postgres", "engine_version": "11.22", "support_type": "extended", "extended_support_year": "4",
		}, `Extended support not priced: invalid extended_support_year "4": use "1-2" or "3"`},
		{"not requested", map[string]string{"engine": "postgres", "engine_version": "11.22"}, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := plugin.GetPricingSpec(
				t.Context(),
				&pbc.GetPricingSpecRequest{Resource: goldenRDS(tc.tags, nil)},
			)
			require.NoError(t, err)

			spec := resp.GetSpec()
			assert.InDelta(t, esPostgresM5Large, spec.GetRatePerUnit(), 1e-12, "rate_per_unit must stay the unit_price")
			var fee []string
			for _, a := range spec.GetAssumptions() {
				if strings.HasPrefix(a, "Extended support") {
					fee = append(fee, a)
				}
			}
			if tc.want == "" {
				assert.Empty(t, fee)
				return
			}
			assert.Equal(t, []string{tc.want}, fee)
		})
	}
}

// TestExtendedSupport_EstimateCostUnversioned preserves the legacy result
// when no engine version was supplied.
func TestExtendedSupport_EstimateCostUnversioned(t *testing.T) {
	plugin := newExtendedSupportPlugin()
	attrs, err := structpb.NewStruct(map[string]any{
		"instanceClass": "db.m5.large", "engine": "postgres", "supportType": "extended",
	})
	require.NoError(t, err)

	resp, err := plugin.EstimateCost(t.Context(), &pbc.EstimateCostRequest{
		ResourceType: "aws:rds/instance:Instance",
		Attributes:   attrs,
	})
	require.NoError(t, err)
	assert.Zero(t, resp.GetCostMonthly())
}

// TestExtendedSupport_SkipLogNamesSentEngine verifies the "not priced" warning
// logs the engine that was sent, not the MySQL fallback the base estimate
// used, so an Aurora request is recognizable in the logs.
func TestExtendedSupport_SkipLogNamesSentEngine(t *testing.T) {
	var buf bytes.Buffer
	plugin := newExtendedSupportPlugin()
	plugin.logger = zerolog.New(&buf)

	projected(t, plugin, goldenRDS(map[string]string{
		"engine": "aurora-postgresql", "engine_version": "13.7", "support_type": "extended",
	}, nil))

	var entry map[string]any
	for line := range bytes.Lines(buf.Bytes()) {
		if bytes.Contains(line, []byte("extended support requested but not priced")) {
			require.NoError(t, json.Unmarshal(line, &entry))
		}
	}
	require.NotNil(t, entry, "no skip warning logged:\n%s", buf.String())
	assert.Equal(t, "aurora-postgresql", entry["engine"])
	assert.Equal(t, "MySQL", entry["priced_engine"])
	assert.Equal(t, "engine aurora-postgresql is not supported", entry["reason"])
}
