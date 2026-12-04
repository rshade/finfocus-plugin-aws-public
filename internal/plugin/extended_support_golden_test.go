package plugin

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite testdata/golden files from current output")

const goldenDir = "testdata/golden/extended_support"

// newGoldenPlugin returns a plugin whose mock rates match the us-east-1 price
// list used in the extended support spec.
func newGoldenPlugin() *AWSPublicPlugin {
	mock := newMockPricingClient("us-east-1", "USD")
	mock.rdsInstancePrices["db.m5.large/MySQL"] = 0.171
	mock.rdsInstancePrices["db.m5.large/PostgreSQL"] = 0.178
	mock.rdsStoragePrices["gp2"] = 0.115
	mock.rdsStoragePrices["gp3"] = 0.115
	mock.elasticachePrices["cache.r6g.large:Redis"] = 0.206
	mock.elasticachePrices["cache.r6g.large:Valkey"] = 0.165
	return NewAWSPublicPlugin("us-east-1", "test", mock, zerolog.Nop())
}

// goldenRDS builds an RDS descriptor for the golden cases.
func goldenRDS(tags map[string]string, attrs map[string]any) *pbc.ResourceDescriptor {
	r := &pbc.ResourceDescriptor{
		Provider:     "aws",
		ResourceType: "aws:rds/instance:Instance",
		Sku:          "db.m5.large",
		Region:       "us-east-1",
		Tags:         tags,
	}
	if attrs != nil {
		s, err := structpb.NewStruct(attrs)
		if err != nil {
			panic(err)
		}
		r.Attributes = s
	}
	return r
}

// goldenElastiCache builds an ElastiCache descriptor for the golden cases.
func goldenElastiCache(tags map[string]string) *pbc.ResourceDescriptor {
	return &pbc.ResourceDescriptor{
		Provider:     "aws",
		ResourceType: "aws:elasticache/cluster:Cluster",
		Sku:          "cache.r6g.large",
		Region:       "us-east-1",
		Tags:         tags,
	}
}

// assertGolden compares msg, rendered as indented JSON, with a golden file.
// Run with -update-golden to rewrite the file from the current output.
func assertGolden(t *testing.T, name string, msg proto.Message) {
	t.Helper()
	assertGoldenIn(t, goldenDir, name, msg)
}

// assertGoldenIn is assertGolden for golden files kept in dir.
func assertGoldenIn(t *testing.T, dir, name string, msg proto.Message) {
	t.Helper()
	raw, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var compact bytes.Buffer
	if err = json.Compact(&compact, raw); err != nil {
		t.Fatalf("compact: %v", err)
	}
	var got bytes.Buffer
	if err = json.Indent(&got, compact.Bytes(), "", "  "); err != nil {
		t.Fatalf("indent: %v", err)
	}
	got.WriteByte('\n')

	path := filepath.Join(dir, name+".json")
	if *updateGolden {
		if err = os.MkdirAll(dir, 0o750); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err = os.WriteFile(path, got.Bytes(), 0o600); err != nil {
			t.Fatalf("write golden: %v", err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with -update-golden on unchanged code)", path, err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("%s differs from golden file\n got: %s\nwant: %s", name, got.String(), want)
	}
}

// withoutCarbonValues returns a copy of resp with carbon metric values zeroed.
// The carbon coefficients come from generated CCF data that CI refreshes, and
// this feature does not touch carbon, so only the metric kind and unit are
// pinned.
func withoutCarbonValues(resp *pbc.GetProjectedCostResponse) *pbc.GetProjectedCostResponse {
	out, ok := proto.Clone(resp).(*pbc.GetProjectedCostResponse)
	if !ok {
		return resp
	}
	for _, m := range out.GetImpactMetrics() {
		m.Value = 0
	}
	return out
}

// TestGolden_ExtendedSupportUntagged pins RDS and ElastiCache responses that do
// not set support_type=extended.
//
// The extended support fee (issue #510) must leave these responses exactly as
// they were: same cost, unit price, billing detail, metadata, growth hint, and
// no cost_breakdown. The golden files were written from the code before the
// fee existed. The PostgreSQL case carries an engine_version that has a
// published extended support price, so it also shows that a version alone
// never adds the fee (the phase is not inferred).
func TestGolden_ExtendedSupportUntagged(t *testing.T) {
	plugin := newGoldenPlugin()

	cases := []struct {
		name     string
		resource *pbc.ResourceDescriptor
	}{
		{"rds_default_engine", goldenRDS(nil, nil)},
		{"rds_postgres_tags", goldenRDS(map[string]string{
			"engine": "postgres", "engine_version": "11.22", "allocatedStorage": "100", "storageType": "gp2",
		}, nil)},
		{"rds_postgres_attributes", goldenRDS(nil, map[string]any{
			"engine": "postgres", "engineVersion": "11.22", "allocatedStorage": 100, "storageType": "gp2",
		})},
		{"rds_support_standard", goldenRDS(map[string]string{
			"engine": "mysql", "engine_version": "8.0.35", "support_type": "standard",
		}, nil)},
		{"rds_year_without_support_type", goldenRDS(map[string]string{
			"engine": "mysql", "engine_version": "8.0.35", "extended_support_year": "4",
		}, nil)},
		{"elasticache_one_node", goldenElastiCache(map[string]string{"engine": "redis"})},
		{"elasticache_three_nodes", goldenElastiCache(map[string]string{"engine": "redis", "numCacheNodes": "3"})},
		{"elasticache_valkey_standard", goldenElastiCache(map[string]string{
			"engine": "valkey", "support_type": "standard",
		})},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{Resource: tc.resource})
			if err != nil {
				t.Fatalf("GetProjectedCost: %v", err)
			}
			assertGolden(t, tc.name, withoutCarbonValues(resp))
		})
	}
}

// TestGolden_ExtendedSupportUntaggedActualCost pins the GetActualCost result for
// an untagged RDS instance over half a month.
func TestGolden_ExtendedSupportUntaggedActualCost(t *testing.T) {
	plugin := newGoldenPlugin()
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	resp, err := plugin.GetActualCost(t.Context(), &pbc.GetActualCostRequest{
		ResourceId: "db-golden",
		Start:      timestamppb.New(from),
		End:        timestamppb.New(from.Add(365 * time.Hour)),
		Resource: goldenRDS(map[string]string{
			"engine": "postgres", "engine_version": "11.22", "allocatedStorage": "100",
		}, nil),
	})
	if err != nil {
		t.Fatalf("GetActualCost: %v", err)
	}
	assertGolden(t, "rds_actual_cost", resp)
}
