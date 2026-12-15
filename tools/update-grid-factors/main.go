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
	// Pinned to a commit so a changed upstream cannot alter the output unreviewed;
	// move the SHA when deliberately taking a newer CCF dataset.
	ccfGridFactorsURL = "https://raw.githubusercontent.com/cloud-carbon-footprint/cloud-carbon-coefficients/ae12c382a786f986e9409c9d6b9ef12f8555174c/data/grid-emissions-factors-aws.csv"

	// Valid range for grid factors (metric tons CO2e per kWh); zero is rejected.
	maxValidFactor = 2.0 // No grid should exceed 2 metric tons CO2e per kWh
	factorUnit     = "metric ton/kwh"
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
	dryRun := flag.Bool("dry-run", false, "Print the generated file without writing it")
	output := flag.String("output", "./internal/carbon/grid_factors.go", "Path to grid_factors.go")
	flag.Parse()

	target := *output
	if *dryRun {
		target = dryRunOutput
	}
	if err := fetchAndRun(target); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\nNothing was written.\n", err)
		os.Exit(1)
	}
}

// fetchAndRun downloads the pinned CSV and passes it to run.
func fetchAndRun(output string) error {
	fmt.Println("Fetching Cloud Carbon Footprint grid emission factors...")
	fmt.Printf("Source: %s\n", ccfGridFactorsURL)

	body, err := fetchCSV()
	if err != nil {
		return fmt.Errorf("fetching grid factors: %w", err)
	}
	defer func() { _ = body.Close() }()

	return run(body, output)
}

// dryRunOutput is the run target that prints the generated file to stdout.
const dryRunOutput = "-"

// run parses the CSV from src, validates it, and writes the generated file to
// output ("-" prints to stdout). It fails closed: on any error nothing is
// written, so a bad or incomplete source never produces a partial table.
func run(src io.Reader, output string) error {
	factors, err := parseGridFactorsCSV(src)
	if err != nil {
		return err
	}

	content, err := generateGridFactorsFile(factors)
	if err != nil {
		return err
	}

	if output == dryRunOutput {
		fmt.Println(content)
		return nil
	}

	// 0o644 is intentional: generated Go source needs read permission for go build.
	//nolint:gosec // G306: generated Go source file needs 0o644 for go build
	if err = os.WriteFile(output, []byte(content), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", output, err)
	}

	fmt.Printf("Updated %s with %d regions\n", output, len(factors))
	fmt.Println("Run 'go test ./internal/carbon/...' to verify the changes")
	return nil
}

// fetchCSV downloads the CCF CSV and returns its body; the caller closes it.
func fetchCSV() (io.ReadCloser, error) {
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

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return resp.Body, nil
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
	if len(header) < 4 ||
		!strings.EqualFold(strings.TrimSpace(header[0]), "Region") ||
		!strings.Contains(strings.ToLower(header[3]), factorUnit) {
		return nil, fmt.Errorf("unexpected CSV header (want Region ... CO2e (%s)): %v", factorUnit, header)
	}

	var factors []GridFactor
	seen := make(map[string]bool)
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
		if !ok {
			continue
		}
		if seen[gf.Region] {
			return nil, fmt.Errorf("duplicate row for region %s", gf.Region)
		}
		seen[gf.Region] = true
		factors = append(factors, gf)
	}

	if missing := missingRegions(seen); len(missing) > 0 {
		return nil, fmt.Errorf("CSV has no usable row for: %s", strings.Join(missing, ", "))
	}

	return factors, nil
}

// missingRegions returns the sorted AWSRegionMapping regions absent from seen.
func missingRegions(seen map[string]bool) []string {
	var missing []string
	for region := range AWSRegionMapping {
		if !seen[region] {
			missing = append(missing, region)
		}
	}
	sort.Strings(missing)
	return missing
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
	if factor <= 0 || factor > maxValidFactor {
		return GridFactor{}, false, fmt.Errorf(
			"region %s: factor %v is outside (0, %v] %s", region, factor, maxValidFactor, factorUnit)
	}
	note := strings.TrimSpace(row[2])
	if !notePattern.MatchString(note) {
		return GridFactor{}, false, fmt.Errorf("%w: region %s: NERC Region field %q", errUnsafeCSV, region, note)
	}
	return GridFactor{Region: region, Factor: factor, Location: info.location, Note: note}, true, nil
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
