package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const csvHeader = "Region,Country,NERC Region,CO2e (metric ton/kWh),Source\n"

// fullCSV returns a CSV with one valid row per mapped region. Rows in
// overrides replace the generated row for that region; a region whose
// override is empty is left out.
func fullCSV(overrides map[string]string) string {
	regions := make([]string, 0, len(AWSRegionMapping))
	for region := range AWSRegionMapping {
		regions = append(regions, region)
	}
	sort.Strings(regions)

	var b strings.Builder
	b.WriteString(csvHeader)
	for _, region := range regions {
		row, ok := overrides[region]
		if !ok {
			row = region + ",Testland,,0.0004,test\n"
		}
		b.WriteString(row)
	}
	return b.String()
}

// TestParseGridFactorsCSV verifies that the CSV is parsed into factors, keeping
// only mapped regions and carrying the NERC region as the note.
func TestParseGridFactorsCSV(t *testing.T) {
	sample := fullCSV(map[string]string{
		"us-east-1":  "us-east-1,United States,SERC,0.000415755,EPA\n",
		"eu-north-1": "eu-north-1,Sweden,,0.000008,EEA\n",
	}) + "cn-north-1,China,,0.000555,carbonfootprint.com\n"

	factors, err := parseGridFactorsCSV(strings.NewReader(sample))
	require.NoError(t, err)
	assert.Len(t, factors, len(AWSRegionMapping))

	byRegion := map[string]GridFactor{}
	for _, f := range factors {
		byRegion[f.Region] = f
	}
	assert.Equal(t,
		GridFactor{Region: "us-east-1", Factor: 0.000415755, Location: "Virginia", Note: "SERC"},
		byRegion["us-east-1"])
	assert.InDelta(t, 0.000008, byRegion["eu-north-1"].Factor, 1e-12)
	assert.NotContains(t, byRegion, "cn-north-1")
}

// TestParseGridFactorsCSV_Rejects verifies every unusable input is an error.
func TestParseGridFactorsCSV_Rejects(t *testing.T) {
	tests := map[string]string{
		"empty":             "",
		"wrong header":      "a,b\n1,2\n",
		"wrong unit header": "Region,Country,NERC Region,CO2e (kg/kWh),Source\nus-east-1,US,SERC,0.4,EPA\n",
		"header only":       csvHeader,
		"non-numeric":       fullCSV(map[string]string{"us-east-1": "us-east-1,US,SERC,abc,EPA\n"}),
		"zero factor":       fullCSV(map[string]string{"us-east-1": "us-east-1,US,SERC,0,EPA\n"}),
		"negative factor":   fullCSV(map[string]string{"us-east-1": "us-east-1,US,SERC,-1,EPA\n"}),
		"huge factor":       fullCSV(map[string]string{"us-east-1": "us-east-1,US,SERC,5,EPA\n"}),
		"duplicate region":  fullCSV(nil) + "us-east-1,US,SERC,0.0004,EPA\n",
		"missing region":    fullCSV(map[string]string{"us-gov-west-1": ""}),
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			factors, err := parseGridFactorsCSV(strings.NewReader(input))
			require.Error(t, err)
			assert.Nil(t, factors)
		})
	}
}

// TestParseGridFactorsCSV_RejectsUnsafeText verifies that upstream text that
// could end a generated comment or otherwise inject code is rejected, naming
// the region, instead of being stripped.
func TestParseGridFactorsCSV_RejectsUnsafeText(t *testing.T) {
	tests := map[string]string{
		"newline code in note": "us-east-1,US,\"SERC\nfunc init() { panic(1) }\",0.0004,EPA\n",
		"carriage return":      "us-east-1,US,\"SERC\r// x\",0.0004,EPA\n",
		"bad region":           "\"us-east-1; x\",US,SERC,0.0004,EPA\n",
		"non-finite factor":    "us-east-1,US,SERC,NaN,EPA\n",
	}
	for name, row := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := parseGridFactorsCSV(strings.NewReader(fullCSV(map[string]string{"us-east-1": row})))
			require.ErrorIs(t, err, errUnsafeCSV)
		})
	}

	_, err := parseGridFactorsCSV(strings.NewReader(
		fullCSV(map[string]string{"us-east-1": tests["newline code in note"]})))
	assert.Contains(t, err.Error(), "us-east-1")
}

// TestRun_FailsClosed verifies that run writes nothing when the source is bad.
func TestRun_FailsClosed(t *testing.T) {
	tests := map[string]string{
		"injected note":  fullCSV(map[string]string{"us-east-1": "us-east-1,US,\"SERC\nvar x = 1\",0.0004,EPA\n"}),
		"bad factor":     fullCSV(map[string]string{"us-east-1": "us-east-1,US,SERC,abc,EPA\n"}),
		"missing region": fullCSV(map[string]string{"sa-east-1": ""}),
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "grid_factors.go")
			require.Error(t, run(strings.NewReader(input), out))
			_, err := os.Stat(out)
			assert.ErrorIs(t, err, os.ErrNotExist, "output file must not be created")
		})
	}
}

// TestRun_WritesGeneratedFile verifies the happy path writes every region.
func TestRun_WritesGeneratedFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "grid_factors.go")
	require.NoError(t, run(strings.NewReader(fullCSV(nil)), out))

	data, err := os.ReadFile(out)
	require.NoError(t, err)
	for region := range AWSRegionMapping {
		assert.Contains(t, string(data), `"`+region+`":`)
	}
}
