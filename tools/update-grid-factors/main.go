// Package main provides a tool to update regional grid emission factors from the
// Cloud Carbon Footprint (CCF) cloud-carbon-coefficients repository.
//
// The tool fetches the latest grid emission factors and updates the
// internal/carbon/grid_factors.go file with the new values.
//
// Usage:
//
//	go run ./tools/update-grid-factors [--dry-run] [--validate]
//
// Flags:
//
//	--dry-run   Print changes without writing to file
//	--validate  Validate the fetched values are within expected range
//	--output    Path to grid_factors.go (default: ./internal/carbon/grid_factors.go)
package main

import (
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// CCF grid factors URL - the AWS emissions factors CSV with the columns
	// Region, Country, NERC Region, CO2e (metric ton/kWh), Source.
	ccfGridFactorsURL = "https://raw.githubusercontent.com/cloud-carbon-footprint/cloud-carbon-coefficients/main/data/grid-emissions-factors-aws.csv"

	// Fallback: EPA eGRID data for US regions
	// https://www.epa.gov/egrid/power-profiler

	// Valid range for grid factors (metric tons CO2e per kWh).
	minValidFactor = 0.0        // Some regions like Iceland have near-zero carbon grids
	maxValidFactor = 2.0        // No grid should exceed 2 metric tons CO2e per kWh
	defaultFactor  = 0.00039278 // Global average

	// Template for generating grid_factors.go.
	fileTemplate = `package carbon

// GridEmissionFactors maps AWS region codes to grid carbon intensity.
// Values are in metric tons CO2eq per kWh.
//
// Source: Cloud Carbon Footprint methodology
// Data vintage: %s (update annually using: go run ./tools/update-grid-factors)
// Reference: https://www.cloudcarbonfootprint.org/docs/methodology
// CCF Data: https://github.com/cloud-carbon-footprint/cloud-carbon-coefficients/tree/main/data
var GridEmissionFactors = map[string]float64{
%s}

// DefaultGridFactor is used when a region doesn't have a specific factor.
// This is the global average from CCF.
const DefaultGridFactor = %s

// GetGridFactor returns the grid carbon emission factor for the given AWS region
// in metric tons CO2e per kWh. If the region is not listed in GridEmissionFactors,
// DefaultGridFactor (global average) is returned.
func GetGridFactor(region string) float64 {
	if factor, ok := GridEmissionFactors[region]; ok {
		return factor
	}
	return DefaultGridFactor
}
`
)

var (
	// errUnsafeCSV marks upstream CSV text that must never reach generated source.
	errUnsafeCSV = errors.New("unsafe text in grid factor CSV")

	regionPattern = regexp.MustCompile(`^[a-z0-9-]+$`)
	notePattern   = regexp.MustCompile(`^[A-Za-z0-9 ._(),/-]*$`)
)

// AWSRegionMapping maps AWS region codes to their location descriptions
// and EPA eGRID subregions (for US regions).
//
//nolint:goconst // eGRID subregion codes are lookup-table data, not identifiers
var AWSRegionMapping = map[string]struct {
	location string
	egrid    string // EPA eGRID subregion (for US only)
}{
	"us-east-1":      {"Virginia", "SERC"},
	"us-east-2":      {"Ohio", "RFC"},
	"us-west-1":      {"N. California", "WECC"},
	"us-west-2":      {"Oregon", "WECC"},
	"us-gov-east-1":  {"GovCloud (US-East)", "SERC"},
	"us-gov-west-1":  {"GovCloud (US-West)", "WECC"},
	"ca-central-1":   {"Canada", ""},
	"eu-west-1":      {"Ireland", ""},
	"eu-west-2":      {"London", ""},
	"eu-west-3":      {"Paris", ""},
	"eu-central-1":   {"Frankfurt", ""},
	"eu-north-1":     {"Sweden", ""},
	"eu-south-1":     {"Milan", ""},
	"ap-southeast-1": {"Singapore", ""},
	"ap-southeast-2": {"Sydney", ""},
	"ap-northeast-1": {"Tokyo", ""},
	"ap-northeast-2": {"Seoul", ""},
	"ap-northeast-3": {"Osaka", ""},
	"ap-south-1":     {"Mumbai", ""},
	"ap-east-1":      {"Hong Kong", ""},
	"me-south-1":     {"Bahrain", ""},
	"sa-east-1":      {"São Paulo", ""},
	"af-south-1":     {"Cape Town", ""},
}

// GridFactor represents a grid emission factor for a region.
type GridFactor struct {
	Region   string
	Factor   float64
	Location string
	Note     string
}

func main() {
	dryRun := flag.Bool("dry-run", false, "Print changes without writing to file")
	validate := flag.Bool("validate", true, "Validate fetched values are within expected range")
	output := flag.String("output", "./internal/carbon/grid_factors.go", "Path to grid_factors.go")
	flag.Parse()

	fmt.Println("Fetching Cloud Carbon Footprint grid emission factors...")
	fmt.Printf("Source: %s\n", ccfGridFactorsURL)

	factors, err := fetchGridFactors()
	if errors.Is(err, errUnsafeCSV) {
		fmt.Fprintf(os.Stderr, "Refusing to generate from untrusted CSV: %v\n", err)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error fetching grid factors: %v\n", err)
		fmt.Println("Using default/existing values instead...")
		factors = getDefaultFactors()
	}

	if *validate {
		if valErr := validateFactors(factors); valErr != nil {
			fmt.Fprintf(os.Stderr, "Validation error: %v\n", valErr)
			os.Exit(1)
		}
		fmt.Println("Validation passed")
	}

	// Generate the file content
	content, err := generateGridFactorsFile(factors)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error generating file: %v\n", err)
		os.Exit(1)
	}

	if *dryRun {
		fmt.Println("\n--- Dry run output ---")
		fmt.Println(content)
		return
	}

	// Write the file (0o644 is intentional: generated Go source needs read permission for go build).
	//nolint:gosec // G306: generated Go source file needs 0o644 for go build
	if writeErr := os.WriteFile(*output, []byte(content), 0o644); writeErr != nil {
		fmt.Fprintf(os.Stderr, "Error writing file: %v\n", writeErr)
		os.Exit(1)
	}

	fmt.Printf("Updated %s with %d regions\n", *output, len(factors))
	fmt.Println("Run 'go test ./internal/carbon/...' to verify the changes")
}

// fetchGridFactors fetches grid emission factors from CCF repository.
func fetchGridFactors() ([]GridFactor, error) {
	client := &http.Client{Timeout: 30 * time.Second}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ccfGridFactorsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch grid factors: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		// If the CCF endpoint doesn't exist, use defaults
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return parseGridFactorsCSV(resp.Body)
}

// parseGridFactorsCSV parses the CCF AWS grid emissions CSV and returns the
// factors for the regions listed in AWSRegionMapping. The factor column is
// already in metric tons CO2e per kWh, so no unit conversion is applied.
func parseGridFactorsCSV(r io.Reader) ([]GridFactor, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("failed to read CSV header: %w", err)
	}
	if len(header) < 4 || !strings.EqualFold(strings.TrimSpace(header[0]), "Region") {
		return nil, fmt.Errorf("unexpected CSV header: %v", header)
	}

	var factors []GridFactor
	for {
		row, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return nil, fmt.Errorf("failed to read CSV row: %w", readErr)
		}
		if len(row) < 4 {
			continue
		}
		gf, ok, rowErr := gridFactorFromRow(row)
		if rowErr != nil {
			return nil, rowErr
		}
		if ok {
			factors = append(factors, gf)
		}
	}

	return factors, nil
}

// gridFactorFromRow validates one CSV row and converts it to a GridFactor. The
// bool is false for regions outside AWSRegionMapping. Text that will be written
// into generated source is checked against an allow-list and rejected, never
// stripped, so a poisoned upstream is noticed.
func gridFactorFromRow(row []string) (GridFactor, bool, error) {
	region := strings.TrimSpace(row[0])
	if !regionPattern.MatchString(region) {
		return GridFactor{}, false, fmt.Errorf("%w: region %q", errUnsafeCSV, region)
	}
	info, ok := AWSRegionMapping[region]
	if !ok {
		return GridFactor{}, false, nil
	}
	factor, err := strconv.ParseFloat(strings.TrimSpace(row[3]), 64)
	if err != nil {
		return GridFactor{}, false, fmt.Errorf("region %s: invalid factor %q: %w", region, row[3], err)
	}
	if math.IsNaN(factor) || math.IsInf(factor, 0) {
		return GridFactor{}, false, fmt.Errorf("%w: region %s: non-finite factor %q", errUnsafeCSV, region, row[3])
	}
	note := strings.TrimSpace(row[2])
	if !notePattern.MatchString(note) {
		return GridFactor{}, false, fmt.Errorf("%w: region %s: NERC Region field %q", errUnsafeCSV, region, note)
	}
	return GridFactor{Region: region, Factor: factor, Location: info.location, Note: note}, true, nil
}

// getDefaultFactors returns the default/current grid factors.
// This is used as a fallback if the CCF endpoint is unavailable.
func getDefaultFactors() []GridFactor {
	return []GridFactor{
		{Region: "us-east-1", Factor: 0.000415755, Location: "Virginia", Note: "SERC"},
		{Region: "us-east-2", Factor: 0.000440187, Location: "Ohio", Note: "RFC"},
		{Region: "us-west-1", Factor: 0.000350861, Location: "N. California", Note: "WECC"},
		{Region: "us-west-2", Factor: 0.000350861, Location: "Oregon", Note: "WECC"},
		{Region: "us-gov-east-1", Factor: 0.000415755, Location: "GovCloud (US-East)", Note: "SERC"},
		{Region: "us-gov-west-1", Factor: 0.000350861, Location: "GovCloud (US-West)", Note: "WECC"},
		{Region: "ca-central-1", Factor: 0.00013, Location: "Canada", Note: ""},
		{Region: "eu-west-1", Factor: 0.000316, Location: "Ireland", Note: ""},
		{Region: "eu-north-1", Factor: 0.000008, Location: "Sweden", Note: "very low carbon"},
		{Region: "ap-southeast-1", Factor: 0.0004085, Location: "Singapore", Note: ""},
		{Region: "ap-southeast-2", Factor: 0.00079, Location: "Sydney", Note: ""},
		{Region: "ap-northeast-1", Factor: 0.000506, Location: "Tokyo", Note: ""},
		{Region: "ap-south-1", Factor: 0.000708, Location: "Mumbai", Note: ""},
		{Region: "sa-east-1", Factor: 0.000074, Location: "São Paulo", Note: "very low carbon"},
	}
}

// validateFactors validates that all factors are within expected range.
func validateFactors(factors []GridFactor) error {
	var errors []string

	for _, f := range factors {
		if f.Factor < minValidFactor || f.Factor > maxValidFactor {
			errors = append(errors, fmt.Sprintf(
				"%s: factor %.8f is outside valid range [%.4f, %.4f]",
				f.Region, f.Factor, minValidFactor, maxValidFactor,
			))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("validation failed:\n%s", strings.Join(errors, "\n"))
	}

	return nil
}

// generateGridFactorsFile generates the grid_factors.go file content.
func generateGridFactorsFile(factors []GridFactor) (string, error) {
	// Sort by region name for consistent output
	sort.Slice(factors, func(i, j int) bool {
		return factors[i].Region < factors[j].Region
	})

	// Generate the map entries
	var entries strings.Builder
	for _, f := range factors {
		comment := f.Location
		if f.Note != "" {
			comment += " (" + f.Note + ")"
		}
		fmt.Fprintf(&entries, "\t%q: %s, // %s\n",
			f.Region, strconv.FormatFloat(f.Factor, 'f', -1, 64), comment)
	}

	// Get current date for vintage
	vintage := time.Now().Format("2006")

	content := fmt.Sprintf(fileTemplate, vintage, entries.String(),
		strconv.FormatFloat(defaultFactor, 'f', -1, 64))

	formatted, err := format.Source([]byte(content))
	if err != nil {
		return "", fmt.Errorf("failed to format generated source: %w", err)
	}
	return string(formatted), nil
}
