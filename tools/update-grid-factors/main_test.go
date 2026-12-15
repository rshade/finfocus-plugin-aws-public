package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseGridFactorsCSV verifies that the CCF CSV is parsed into factors,
// keeping only regions in AWSRegionMapping and carrying the NERC region as the note.
func TestParseGridFactorsCSV(t *testing.T) {
	const sample = `Region,Country,NERC Region,CO2e (metric ton/kWh),Source
us-east-1,United States,SERC,0.000415755,EPA
eu-north-1,Sweden,,0.000008,EEA
cn-north-1,China,,0.000555,carbonfootprint.com
`
	factors, err := parseGridFactorsCSV(strings.NewReader(sample))
	require.NoError(t, err)
	require.Len(t, factors, 2)
	assert.Equal(t,
		GridFactor{Region: "us-east-1", Factor: 0.000415755, Location: "Virginia", Note: "SERC"},
		factors[0])
	assert.Equal(t, "eu-north-1", factors[1].Region)
	assert.InDelta(t, 0.000008, factors[1].Factor, 1e-12)
}

// TestParseGridFactorsCSV_Errors verifies that a bad header or factor is rejected.
func TestParseGridFactorsCSV_Errors(t *testing.T) {
	_, err := parseGridFactorsCSV(strings.NewReader("a,b\n1,2\n"))
	require.Error(t, err)

	const badFactor = "Region,Country,NERC Region,CO2e,Source\nus-east-1,US,SERC,abc,EPA\n"
	_, err = parseGridFactorsCSV(strings.NewReader(badFactor))
	require.Error(t, err)
}

// TestParseGridFactorsCSV_RejectsUnsafeText verifies that upstream text that
// could end a generated comment or otherwise inject code is rejected, naming
// the region, instead of being stripped.
func TestParseGridFactorsCSV_RejectsUnsafeText(t *testing.T) {
	const header = "Region,Country,NERC Region,CO2e,Source\n"
	tests := map[string]string{
		"newline code in note": "us-east-1,US,\"SERC\nfunc init() { panic(1) }\",0.0004,EPA\n",
		"carriage return":      "us-east-1,US,\"SERC\r// x\",0.0004,EPA\n",
		"bad region":           "\"us-east-1; x\",US,SERC,0.0004,EPA\n",
		"non-finite factor":    "us-east-1,US,SERC,NaN,EPA\n",
	}
	for name, row := range tests {
		t.Run(name, func(t *testing.T) {
			factors, err := parseGridFactorsCSV(strings.NewReader(header + row))
			require.ErrorIs(t, err, errUnsafeCSV)
			assert.Nil(t, factors)
		})
	}

	_, err := parseGridFactorsCSV(strings.NewReader(header + tests["newline code in note"]))
	assert.Contains(t, err.Error(), "us-east-1")
}
