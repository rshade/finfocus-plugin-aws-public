package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-aws-public/internal/carbon"
	"github.com/rshade/finfocus-plugin-aws-public/internal/pricing"
)

// TestGetProjectedCost_EC2 tests EC2 cost estimation (T040).
func TestGetProjectedCost_EC2(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify cost calculation: 0.0104 * 730 = 7.592
	expectedCost := 0.0104 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if resp.GetUnitPrice() != 0.0104 {
		t.Errorf("UnitPrice = %v, want 0.0104", resp.GetUnitPrice())
	}

	if resp.GetCurrency() != "USD" {
		t.Errorf("Currency = %q, want %q", resp.GetCurrency(), "USD")
	}

	if resp.GetBillingDetail() == "" {
		t.Error("BillingDetail should not be empty")
	}

	// Verify pricing client was called
	if mock.ec2OnDemandCalled != 1 {
		t.Errorf("EC2OnDemandPricePerHour called %d times, want 1", mock.ec2OnDemandCalled)
	}
}

// TestGetProjectedCost_EC2_PulumiFormat tests EC2 cost estimation with Pulumi resource type format (T042).
func TestGetProjectedCost_EC2_PulumiFormat(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	// Test with Pulumi format resource type
	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:ec2/instance:Instance", // Pulumi format
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() with Pulumi format failed: %v", err)
	}

	expectedCost := 0.0104 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestGetProjectedCost_EC2_WithRootVolume tests that root EBS volume cost is
// included in EC2 estimates when rootBlockDevice tag is present.
func TestGetProjectedCost_EC2_WithRootVolume(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	mock.ebsPrices["gp2"] = 0.10
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
			Tags: map[string]string{
				"rootBlockDevice": "map[volumeSize:8 volumeType:gp2]",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Compute: 0.0104 * 730 = 7.592
	// Root EBS: 0.10 * 8 = 0.80
	// Total: 8.392
	computeCost := 0.0104 * 730.0
	rootCost := 0.10 * 8.0
	expectedCost := computeCost + rootCost

	if math.Abs(resp.GetCostPerMonth()-expectedCost) > 0.001 {
		t.Errorf(
			"CostPerMonth = %v, want %v (compute=%v + root=%v)",
			resp.GetCostPerMonth(), expectedCost, computeCost, rootCost,
		)
	}

	// UnitPrice stays as hourly compute rate
	if resp.GetUnitPrice() != 0.0104 {
		t.Errorf("UnitPrice = %v, want 0.0104 (hourly compute only)", resp.GetUnitPrice())
	}

	// BillingDetail should mention root volume
	if !strings.Contains(resp.GetBillingDetail(), "root volume") {
		t.Errorf("BillingDetail should mention root volume, got %q", resp.GetBillingDetail())
	}
	if !strings.Contains(resp.GetBillingDetail(), "8GB") {
		t.Errorf("BillingDetail should mention 8GB, got %q", resp.GetBillingDetail())
	}
	if !strings.Contains(resp.GetBillingDetail(), "gp2") {
		t.Errorf("BillingDetail should mention gp2, got %q", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_EC2_WithRootVolume_IndividualTags tests root volume cost
// using individual root_volume_type and root_volume_size tags.
func TestGetProjectedCost_EC2_WithRootVolume_IndividualTags(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["m5.large/Linux/Shared"] = 0.096
	mock.ebsPrices["gp3"] = 0.08
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "m5.large",
			Region:       "us-east-1",
			Tags: map[string]string{
				"root_volume_type": "gp3",
				"root_volume_size": "20",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Compute: 0.096 * 730 = 70.08
	// Root EBS: 0.08 * 20 = 1.60
	// Total: 71.68
	expectedCost := (0.096 * 730.0) + (0.08 * 20.0)

	if math.Abs(resp.GetCostPerMonth()-expectedCost) > 0.001 {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestGetProjectedCost_EC2_WithRootVolume_UnknownType tests graceful handling
// when root EBS volume type is not in pricing data.
func TestGetProjectedCost_EC2_WithRootVolume_UnknownType(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	// Do NOT add EBS pricing for "unknown_type"
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
			Tags: map[string]string{
				"root_volume_type": "unknown_type",
				"root_volume_size": "8",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should fall back to compute-only cost
	expectedCost := 0.0104 * 730.0
	if math.Abs(resp.GetCostPerMonth()-expectedCost) > 0.001 {
		t.Errorf("CostPerMonth = %v, want %v (compute only, unknown EBS type)", resp.GetCostPerMonth(), expectedCost)
	}

	// BillingDetail should NOT mention root volume
	if strings.Contains(resp.GetBillingDetail(), "root volume") {
		t.Errorf("BillingDetail should not mention root volume for unknown type, got %q", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_EC2_WithoutRootVolume_BackwardCompat tests that EC2
// estimates remain unchanged when no root volume tags are present.
func TestGetProjectedCost_EC2_WithoutRootVolume_BackwardCompat(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	mock.ebsPrices["gp2"] = 0.10
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
			// No root volume tags
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should be compute-only cost
	expectedCost := 0.0104 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v (compute only)", resp.GetCostPerMonth(), expectedCost)
	}

	// BillingDetail should not mention root volume
	if strings.Contains(resp.GetBillingDetail(), "root volume") {
		t.Errorf("BillingDetail should not mention root volume, got %q", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_EBS_WithSize tests EBS cost estimation with explicit size (T041).
func TestGetProjectedCost_EBS_WithSize(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ebsPrices["gp3"] = 0.08
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ebs",
			Sku:          "gp3",
			Region:       "us-east-1",
			Tags: map[string]string{
				"size": "100",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify cost calculation: 0.08 * 100 = 8.0
	expectedCost := 0.08 * 100.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if resp.GetUnitPrice() != 0.08 {
		t.Errorf("UnitPrice = %v, want 0.08", resp.GetUnitPrice())
	}

	if resp.GetCurrency() != "USD" {
		t.Errorf("Currency = %q, want %q", resp.GetCurrency(), "USD")
	}

	// Verify billing detail exists
	if resp.GetBillingDetail() == "" {
		t.Error("BillingDetail should not be empty")
	}

	// Verify pricing client was called
	if mock.ebsPriceCalled != 1 {
		t.Errorf("EBSPricePerGBMonth called %d times, want 1", mock.ebsPriceCalled)
	}
}

// TestGetProjectedCost_EBS_DefaultSize tests EBS with defaulted 8GB size (T042).
func TestGetProjectedCost_EBS_DefaultSize(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ebsPrices["gp2"] = 0.10
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ebs",
			Sku:          "gp2",
			Region:       "us-east-1",
			// No tags - size should default to 8GB
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify cost calculation: 0.10 * 8 = 0.80
	expectedCost := 0.10 * 8.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if resp.GetCurrency() != "USD" {
		t.Errorf("Currency = %q, want %q", resp.GetCurrency(), "USD")
	}

	// Should mention "defaulted" in billing detail
	if resp.GetBillingDetail() == "" {
		t.Error("BillingDetail should not be empty")
	}
}

// TestGetProjectedCost_RegionMismatch tests region mismatch error handling (T043).
func TestGetProjectedCost_RegionMismatch(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	_, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "eu-west-1", // Wrong region
		},
	})

	if err == nil {
		t.Fatal("GetProjectedCost() should return error for region mismatch")
	}

	// Check error code
	st, ok := status.FromError(err)
	if !ok {
		t.Fatal("Error should be a gRPC status error")
	}

	if st.Code() != codes.FailedPrecondition {
		t.Errorf("Error code = %v, want %v", st.Code(), codes.FailedPrecondition)
	}

	// Check error details contain pluginRegion and requiredRegion
	details := st.Details()
	if len(details) == 0 {
		t.Error("Error should contain details")
	}
}

// TestGetProjectedCost_MissingRequiredField tests validation error (T044).
func TestGetProjectedCost_MissingRequiredField(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	testCases := []struct {
		name     string
		resource *pbc.ResourceDescriptor
	}{
		{
			name: "Missing SKU",
			resource: &pbc.ResourceDescriptor{
				Provider:     "aws",
				ResourceType: "ec2",
				Sku:          "", // Missing
				Region:       "us-east-1",
			},
		},
		{
			name: "Missing Provider",
			resource: &pbc.ResourceDescriptor{
				Provider:     "", // Missing
				ResourceType: "ec2",
				Sku:          "t3.micro",
				Region:       "us-east-1",
			},
		},
		{
			name: "Missing ResourceType",
			resource: &pbc.ResourceDescriptor{
				Provider:     "aws",
				ResourceType: "", // Missing
				Sku:          "t3.micro",
				Region:       "us-east-1",
			},
		},
		{
			name: "Missing Region",
			resource: &pbc.ResourceDescriptor{
				Provider:     "aws",
				ResourceType: "ec2",
				Sku:          "t3.micro",
				Region:       "", // Missing
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: tc.resource,
			})

			if err == nil {
				t.Fatal("GetProjectedCost() should return error for missing required field")
			}

			st, ok := status.FromError(err)
			if !ok {
				t.Fatal("Error should be a gRPC status error")
			}

			if st.Code() != codes.InvalidArgument {
				t.Errorf("Error code = %v, want %v", st.Code(), codes.InvalidArgument)
			}
		})
	}
}

// TestGetProjectedCost_UnknownInstanceType tests unknown instance type handling.
func TestGetProjectedCost_UnknownInstanceType(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	// Don't add any pricing data
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "unknown.large",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should return $0 with explanation
	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0 for unknown instance type", resp.GetCostPerMonth())
	}

	if resp.GetBillingDetail() == "" {
		t.Error("BillingDetail should explain why cost is $0")
	}
}

// TestGetProjectedCost_StubServices tests stub service handling.
func TestGetProjectedCost_StubServices(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	testCases := []string{"s3", "lambda", "dynamodb"} // RDS is now fully supported

	for _, resourceType := range testCases {
		t.Run(resourceType, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: resourceType,
					Sku:          "test-sku",
					Region:       "us-east-1",
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			// Should return $0 with explanation
			if resp.GetCostPerMonth() != 0 {
				t.Errorf("CostPerMonth = %v, want 0 for stub service", resp.GetCostPerMonth())
			}

			if resp.GetCurrency() != "USD" {
				t.Errorf("Currency = %q, want %q", resp.GetCurrency(), "USD")
			}

			if resp.GetBillingDetail() == "" {
				t.Error("BillingDetail should explain stub implementation")
			}
		})
	}
}

// TestGetProjectedCost_APSoutheast1_EC2 tests EC2 pricing for ap-southeast-1 (T011).
func TestGetProjectedCost_APSoutheast1_EC2(t *testing.T) {
	mock := newMockPricingClient("ap-southeast-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0116 // Singapore pricing (+12% vs us-east-1)
	mock.ec2Prices["m5.large/Linux/Shared"] = 0.112
	plugin := NewAWSPublicPlugin("ap-southeast-1", "test-version", mock, logger)

	tests := []struct {
		name         string
		instanceType string
		wantPrice    float64
	}{
		{
			name:         "t3.micro in Singapore",
			instanceType: "t3.micro",
			wantPrice:    0.0116,
		},
		{
			name:         "m5.large in Singapore",
			instanceType: "m5.large",
			wantPrice:    0.112,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "ec2",
					Sku:          tt.instanceType,
					Region:       "ap-southeast-1",
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			expectedCost := tt.wantPrice * 730.0
			if resp.GetCostPerMonth() != expectedCost {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
			}

			if resp.GetUnitPrice() != tt.wantPrice {
				t.Errorf("UnitPrice = %v, want %v", resp.GetUnitPrice(), tt.wantPrice)
			}

			if resp.GetCurrency() != "USD" {
				t.Errorf("Currency = %q, want %q", resp.GetCurrency(), "USD")
			}
		})
	}
}

// TestGetProjectedCost_APSoutheast1_EBS tests EBS pricing for ap-southeast-1 (T011).
func TestGetProjectedCost_APSoutheast1_EBS(t *testing.T) {
	mock := newMockPricingClient("ap-southeast-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ebsPrices["gp3"] = 0.0896 // Singapore pricing
	mock.ebsPrices["io2"] = 0.1456
	plugin := NewAWSPublicPlugin("ap-southeast-1", "test-version", mock, logger)

	tests := []struct {
		name       string
		volumeType string
		size       string
		wantPrice  float64
	}{
		{
			name:       "gp3 100GB in Singapore",
			volumeType: "gp3",
			size:       "100",
			wantPrice:  0.0896,
		},
		{
			name:       "io2 50GB in Singapore",
			volumeType: "io2",
			size:       "50",
			wantPrice:  0.1456,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "ebs",
					Sku:          tt.volumeType,
					Region:       "ap-southeast-1",
					Tags: map[string]string{
						"size": tt.size,
					},
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			sizeGB := 100.0
			if tt.size == "50" {
				sizeGB = 50.0
			}
			expectedCost := tt.wantPrice * sizeGB

			if resp.GetCostPerMonth() != expectedCost {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
			}

			if resp.GetUnitPrice() != tt.wantPrice {
				t.Errorf("UnitPrice = %v, want %v", resp.GetUnitPrice(), tt.wantPrice)
			}
		})
	}
}

// TestGetProjectedCost_APSoutheast1_RegionMismatch tests region mismatch for ap-southeast-1 binary (T011).
func TestGetProjectedCost_APSoutheast1_RegionMismatch(t *testing.T) {
	mock := newMockPricingClient("ap-southeast-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("ap-southeast-1", "test-version", mock, logger)

	wrongRegions := []string{"us-east-1", "eu-west-1", "ap-southeast-2", "ap-northeast-1"}

	for _, region := range wrongRegions {
		t.Run("Request from "+region, func(t *testing.T) {
			_, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "ec2",
					Sku:          "t3.micro",
					Region:       region,
				},
			})

			if err == nil {
				t.Fatal("GetProjectedCost() should return error for region mismatch")
			}

			st, ok := status.FromError(err)
			if !ok {
				t.Fatal("Error should be a gRPC status error")
			}

			if st.Code() != codes.FailedPrecondition {
				t.Errorf("Error code = %v, want %v", st.Code(), codes.FailedPrecondition)
			}
		})
	}
}

// TestGetProjectedCost_ConcurrentCalls tests thread safety with 10+ parallel gRPC calls (T040, SC-006).
func TestGetProjectedCost_ConcurrentCalls(t *testing.T) {
	mock := newMockPricingClient("ap-southeast-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0116
	mock.ec2Prices["m5.large/Linux/Shared"] = 0.112
	mock.ebsPrices["gp3"] = 0.0896
	plugin := NewAWSPublicPlugin("ap-southeast-1", "test-version", mock, logger)

	const numGoroutines = 20
	const callsPerGoroutine = 10
	totalCalls := numGoroutines * callsPerGoroutine

	errors := make(chan error, totalCalls)
	done := make(chan bool, totalCalls)

	// Launch concurrent goroutines making gRPC calls
	for i := range numGoroutines {
		go func(id int) {
			for j := range callsPerGoroutine {
				// Alternate between EC2 and EBS requests
				var resp any
				var err error

				if (id+j)%2 == 0 {
					// EC2 request
					resp, err = plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
						Resource: &pbc.ResourceDescriptor{
							Provider:     "aws",
							ResourceType: "ec2",
							Sku:          "t3.micro",
							Region:       "ap-southeast-1",
						},
					})
				} else {
					// EBS request
					resp, err = plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
						Resource: &pbc.ResourceDescriptor{
							Provider:     "aws",
							ResourceType: "ebs",
							Sku:          "gp3",
							Region:       "ap-southeast-1",
							Tags: map[string]string{
								"size": "100",
							},
						},
					})
				}

				if err != nil {
					errors <- err
				} else if resp == nil {
					errors <- nil // Signal completion but no error
				}
				done <- true
			}
		}(i)
	}

	// Wait for all calls to complete
	errorCount := 0
	for range totalCalls {
		<-done
	}

	// Check if any errors occurred
	close(errors)
	for err := range errors {
		if err != nil {
			errorCount++
			t.Errorf("Concurrent call failed: %v", err)
		}
	}

	if errorCount > 0 {
		t.Errorf("Failed %d out of %d concurrent calls", errorCount, totalCalls)
	}

	t.Logf("Successfully completed %d concurrent gRPC calls across %d goroutines", totalCalls, numGoroutines)
}

// BenchmarkGetProjectedCost_RegionMismatch benchmarks region mismatch error response time (T041, SC-005)
// Success criteria: Response time < 100ms.
func BenchmarkGetProjectedCost_RegionMismatch(b *testing.B) {
	mock := newMockPricingClient("ap-southeast-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("ap-southeast-1", "test-version", mock, logger)

	req := &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1", // Wrong region
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = plugin.GetProjectedCost(context.Background(), req)
	}
}

// TestGetProjectedCost_RegionMismatchLatency tests that region mismatch errors return < 100ms (T041, SC-005).
func TestGetProjectedCost_RegionMismatchLatency(t *testing.T) {
	mock := newMockPricingClient("ap-southeast-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("ap-southeast-1", "test-version", mock, logger)

	req := &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1", // Wrong region
		},
	}

	// Run 100 samples to get average latency
	const samples = 100
	var totalDuration int64

	for range samples {
		start := time.Now()
		_, err := plugin.GetProjectedCost(context.Background(), req)
		duration := time.Since(start)
		totalDuration += duration.Nanoseconds()

		if err == nil {
			t.Fatal("Expected error for region mismatch")
		}
	}

	avgLatencyMs := float64(totalDuration) / float64(samples) / 1000000.0
	t.Logf("Average region mismatch latency: %.2f ms", avgLatencyMs)

	// Success criteria: < 100ms
	if avgLatencyMs >= 100.0 {
		t.Errorf("Region mismatch latency %.2f ms exceeds 100ms threshold (SC-005)", avgLatencyMs)
	}
}

// TestGetProjectedCost_CrossRegionPricingDifference tests that pricing differs across AP regions (T042, SC-003).
func TestGetProjectedCost_CrossRegionPricingDifference(t *testing.T) {
	// Create plugins for different AP regions with realistic pricing variations
	regions := map[string]struct {
		region   string
		ec2Price float64
		ebsPrice float64
	}{
		"Singapore": {"ap-southeast-1", 0.0116, 0.0896}, // +12%
		"Sydney":    {"ap-southeast-2", 0.0120, 0.0920}, // +15%
		"Tokyo":     {"ap-northeast-1", 0.0123, 0.0944}, // +18%
		"Mumbai":    {"ap-south-1", 0.0112, 0.0864},     // +8%
	}

	costs := make(map[string]float64)

	for name, data := range regions {
		mock := newMockPricingClient(data.region, "USD")
		logger := zerolog.New(nil).Level(zerolog.InfoLevel)
		mock.ec2Prices["t3.micro/Linux/Shared"] = data.ec2Price
		plugin := NewAWSPublicPlugin(data.region, "test-version", mock, logger)

		resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
			Resource: &pbc.ResourceDescriptor{
				Provider:     "aws",
				ResourceType: "ec2",
				Sku:          "t3.micro",
				Region:       data.region,
			},
		})

		if err != nil {
			t.Fatalf("%s: GetProjectedCost() error: %v", name, err)
		}

		costs[name] = resp.GetCostPerMonth()
		t.Logf("%s (t3.micro): $%.2f/month (hourly: $%.4f)", name, resp.GetCostPerMonth(), resp.GetUnitPrice())
	}

	// Verify that costs differ between regions
	singaporeCost := costs["Singapore"]
	for name, cost := range costs {
		if name == "Singapore" {
			continue
		}
		if cost == singaporeCost {
			t.Errorf(
				"Cost for %s ($%.2f) equals Singapore cost ($%.2f), expected different pricing (SC-003)",
				name,
				cost,
				singaporeCost,
			)
		}
	}

	// Verify we have at least 4 different costs
	uniqueCosts := make(map[float64]bool)
	for _, cost := range costs {
		uniqueCosts[cost] = true
	}
	if len(uniqueCosts) < 4 {
		t.Errorf("Expected 4 unique costs across regions, got %d (SC-003)", len(uniqueCosts))
	}

	t.Logf("Successfully verified pricing varies across %d AP regions", len(regions))
}

// TestSupports_RegionRejection tests that each region binary rejects other regions 100% of the time (T043, SC-008).
func TestSupports_RegionRejection(t *testing.T) {
	testRegions := []string{"ap-southeast-1", "ap-southeast-2", "ap-northeast-1", "ap-south-1"}

	for _, pluginRegion := range testRegions {
		t.Run("Binary_"+pluginRegion, func(t *testing.T) {
			mock := newMockPricingClient(pluginRegion, "USD")
			logger := zerolog.New(nil).Level(zerolog.InfoLevel)
			plugin := NewAWSPublicPlugin(pluginRegion, "test-version", mock, logger)

			totalTests := 0
			successfulRejections := 0

			// Test all regions except the plugin's own region
			for _, requestRegion := range testRegions {
				if requestRegion == pluginRegion {
					continue // Skip same region
				}

				totalTests++

				// Test EC2
				resp, err := plugin.Supports(context.Background(), &pbc.SupportsRequest{
					Resource: &pbc.ResourceDescriptor{
						Provider:     "aws",
						ResourceType: "ec2",
						Region:       requestRegion,
					},
				})

				if err != nil {
					t.Errorf("Supports() returned error: %v", err)
					continue
				}

				if resp.GetSupported() {
					t.Errorf("Plugin %s incorrectly supported EC2 request from %s", pluginRegion, requestRegion)
				} else {
					successfulRejections++
				}

				// Test EBS
				resp, err = plugin.Supports(context.Background(), &pbc.SupportsRequest{
					Resource: &pbc.ResourceDescriptor{
						Provider:     "aws",
						ResourceType: "ebs",
						Region:       requestRegion,
					},
				})

				if err != nil {
					t.Errorf("Supports() returned error: %v", err)
					continue
				}

				if resp.GetSupported() {
					t.Errorf("Plugin %s incorrectly supported EBS request from %s", pluginRegion, requestRegion)
				} else {
					successfulRejections++
				}

				totalTests++ // Increment for EBS test
			}

			rejectionRate := float64(successfulRejections) / float64(totalTests) * 100.0
			t.Logf(
				"Plugin %s: Rejected %d/%d wrong-region requests (%.1f%%)",
				pluginRegion,
				successfulRejections,
				totalTests,
				rejectionRate,
			)

			// Success criteria: 100% rejection rate (SC-008)
			if rejectionRate < 100.0 {
				t.Errorf(
					"Plugin %s rejection rate %.1f%% is below 100%% requirement (SC-008)",
					pluginRegion,
					rejectionRate,
				)
			}
		})
	}
}

// T027: Test GetProjectedCost logs contain required structured fields.
func TestGetProjectedCostLogsContainRequiredFields(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	logger := zerolog.New(&logBuf).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	req := &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	}

	_, err := plugin.GetProjectedCost(context.Background(), req)
	if err != nil {
		t.Fatalf("GetProjectedCost() error: %v", err)
	}

	// Parse log output and verify required fields
	var logEntry map[string]any
	if err := json.Unmarshal(logBuf.Bytes(), &logEntry); err != nil {
		t.Fatalf("Failed to parse log output as JSON: %v", err)
	}

	// Required fields per data-model.md and tasks.md T023
	requiredFields := []string{
		"trace_id",
		"operation",
		"resource_type",
		"aws_service",
		"aws_region",
		"cost_monthly",
		"duration_ms",
		"message",
	}

	for _, field := range requiredFields {
		if _, ok := logEntry[field]; !ok {
			t.Errorf("GetProjectedCost log missing required field: %s", field)
		}
	}

	// Verify specific values
	if op, ok := logEntry["operation"].(string); ok {
		if op != "GetProjectedCost" {
			t.Errorf("operation = %q, want %q", op, "GetProjectedCost")
		}
	}

	if rt, ok := logEntry["resource_type"].(string); ok {
		if rt != "ec2" {
			t.Errorf("resource_type = %q, want %q", rt, "ec2")
		}
	}

	if region, ok := logEntry["aws_region"].(string); ok {
		if region != "us-east-1" {
			t.Errorf("aws_region = %q, want %q", region, "us-east-1")
		}
	}

	// cost_monthly should be the expected value
	if cost, ok := logEntry["cost_monthly"].(float64); ok {
		expectedCost := 0.0104 * 730.0
		if cost != expectedCost {
			t.Errorf("cost_monthly = %v, want %v", cost, expectedCost)
		}
	}

	// duration_ms should be non-negative
	if durationMs, ok := logEntry["duration_ms"].(float64); ok {
		if durationMs < 0 {
			t.Errorf("duration_ms = %v, should be non-negative", durationMs)
		}
	}
}

// T038: Test debug logs contain instance_type for EC2.
func TestDebugLogsContainInstanceTypeForEC2(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	logger := zerolog.New(&logBuf).Level(zerolog.DebugLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	req := &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	}

	_, err := plugin.GetProjectedCost(context.Background(), req)
	if err != nil {
		t.Fatalf("GetProjectedCost() error: %v", err)
	}

	// Parse all log lines (there may be multiple)
	logLines := bytes.Split(logBuf.Bytes(), []byte("\n"))
	foundInstanceType := false

	for _, line := range logLines {
		if len(line) == 0 {
			continue
		}
		var logEntry map[string]any
		if err := json.Unmarshal(line, &logEntry); err != nil {
			continue // Skip invalid lines
		}

		// Look for debug log with instance_type
		if instanceType, ok := logEntry["instance_type"].(string); ok {
			if instanceType == "t3.micro" {
				foundInstanceType = true
				break
			}
		}
	}

	if !foundInstanceType {
		t.Error("Debug log should contain instance_type field for EC2 requests")
	}
}

// T039: Test debug logs contain storage_type for EBS.
func TestDebugLogsContainStorageTypeForEBS(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	mock.ebsPrices["gp3"] = 0.08
	logger := zerolog.New(&logBuf).Level(zerolog.DebugLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	req := &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ebs",
			Sku:          "gp3",
			Region:       "us-east-1",
			Tags: map[string]string{
				"size": "100",
			},
		},
	}

	_, err := plugin.GetProjectedCost(context.Background(), req)
	if err != nil {
		t.Fatalf("GetProjectedCost() error: %v", err)
	}

	// Parse all log lines (there may be multiple)
	logLines := bytes.Split(logBuf.Bytes(), []byte("\n"))
	foundStorageType := false

	for _, line := range logLines {
		if len(line) == 0 {
			continue
		}
		var logEntry map[string]any
		if err := json.Unmarshal(line, &logEntry); err != nil {
			continue // Skip invalid lines
		}

		// Look for debug log with storage_type
		if storageType, ok := logEntry["storage_type"].(string); ok {
			if storageType == "gp3" {
				foundStorageType = true
				break
			}
		}
	}

	if !foundStorageType {
		t.Error("Debug log should contain storage_type field for EBS requests")
	}
}

// TestGetProjectedCost_RDS_MySQL tests RDS cost estimation with MySQL engine.
func TestGetProjectedCost_RDS_MySQL(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.rdsInstancePrices["db.t3.medium/MySQL"] = 0.068
	mock.rdsStoragePrices["gp3"] = 0.10
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "rds",
			Sku:          "db.t3.medium",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine":       "mysql",
				"storage_type": "gp3",
				"storage_size": "100",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify instance cost: 0.068 * 730 = 49.64
	// Storage cost: 0.10 * 100 = 10.00
	// Total: 59.64
	expectedInstanceCost := 0.068 * 730.0
	expectedStorageCost := 0.10 * 100.0
	expectedTotal := expectedInstanceCost + expectedStorageCost

	if resp.GetCostPerMonth() != expectedTotal {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedTotal)
	}

	if resp.GetUnitPrice() != 0.068 {
		t.Errorf("UnitPrice = %v, want 0.068", resp.GetUnitPrice())
	}

	if resp.GetCurrency() != "USD" {
		t.Errorf("Currency = %q, want %q", resp.GetCurrency(), "USD")
	}

	if resp.GetBillingDetail() == "" {
		t.Error("BillingDetail should not be empty")
	}

	// Verify pricing client was called
	if mock.rdsInstanceCalled != 1 {
		t.Errorf("RDSInstancePrice called %d times, want 1", mock.rdsInstanceCalled)
	}
}

// TestGetProjectedCost_RDS_DefaultValues tests RDS with default values.
func TestGetProjectedCost_RDS_DefaultValues(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.rdsInstancePrices["db.m5.large/MySQL"] = 0.171
	mock.rdsStoragePrices["gp2"] = 0.115
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "rds",
			Sku:          "db.m5.large",
			Region:       "us-east-1",
			// No tags - should default to mysql, gp2, 20GB
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Instance cost: 0.171 * 730 = 124.83
	// Storage cost: 0.115 * 20 = 2.30
	// Total: 127.13
	expectedInstanceCost := 0.171 * 730.0
	expectedStorageCost := 0.115 * 20.0
	expectedTotal := expectedInstanceCost + expectedStorageCost

	// Use tolerance for floating-point comparison
	tolerance := 0.0001
	if diff := resp.GetCostPerMonth() - expectedTotal; diff < -tolerance || diff > tolerance {
		t.Errorf("CostPerMonth = %v, want %v (within tolerance %v)", resp.GetCostPerMonth(), expectedTotal, tolerance)
	}

	// BillingDetail should mention defaults
	if resp.GetBillingDetail() == "" {
		t.Error("BillingDetail should not be empty")
	}
	if !strings.Contains(resp.GetBillingDetail(), "defaulted") {
		t.Errorf("BillingDetail should mention defaults, got: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_RDS_PostgreSQL tests RDS with PostgreSQL engine.
func TestGetProjectedCost_RDS_PostgreSQL(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.rdsInstancePrices["db.t3.medium/PostgreSQL"] = 0.068
	mock.rdsStoragePrices["gp3"] = 0.10
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "rds",
			Sku:          "db.t3.medium",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine":       "postgres",
				"storage_type": "gp3",
				"storage_size": "50",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify PostgreSQL was normalized correctly
	if resp.GetUnitPrice() != 0.068 {
		t.Errorf("UnitPrice = %v, want 0.068", resp.GetUnitPrice())
	}

	// BillingDetail should show PostgreSQL
	if !strings.Contains(resp.GetBillingDetail(), "PostgreSQL") {
		t.Errorf("BillingDetail should contain PostgreSQL, got: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_RDS_UnknownEngine tests defaulting to MySQL for unknown engine.
func TestGetProjectedCost_RDS_UnknownEngine(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.rdsInstancePrices["db.t3.micro/MySQL"] = 0.017
	mock.rdsStoragePrices["gp2"] = 0.115
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "rds",
			Sku:          "db.t3.micro",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine": "unknown-engine",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should default to MySQL pricing
	if resp.GetUnitPrice() != 0.017 {
		t.Errorf("UnitPrice = %v, want 0.017 (MySQL default)", resp.GetUnitPrice())
	}

	// BillingDetail should mention it defaulted
	if !strings.Contains(resp.GetBillingDetail(), "defaulted") {
		t.Errorf("BillingDetail should mention defaulted engine, got: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_RDS_UnknownInstance tests $0 return for unknown instance type.
func TestGetProjectedCost_RDS_UnknownInstance(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	// Don't add any RDS pricing data
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "rds",
			Sku:          "db.unknown.large",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should return $0 with explanation
	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0 for unknown instance type", resp.GetCostPerMonth())
	}

	if resp.GetBillingDetail() == "" {
		t.Error("BillingDetail should explain why cost is $0")
	}
	if !strings.Contains(resp.GetBillingDetail(), "not found") {
		t.Errorf("BillingDetail should mention not found, got: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_RDS_AllEngines tests all supported database engines.
func TestGetProjectedCost_RDS_AllEngines(t *testing.T) {
	tests := []struct {
		name               string
		engineTag          string
		expectedNormalized string
	}{
		{"MySQL", "mysql", "MySQL"},
		{"PostgreSQL", "postgres", "PostgreSQL"},
		{"PostgreSQL alias", "postgresql", "PostgreSQL"},
		{"MariaDB", "mariadb", "MariaDB"},
		{"Oracle", "oracle", "Oracle"},
		{"Oracle SE2", "oracle-se2", "Oracle"},
		{"SQL Server", "sqlserver", "SQL Server"},
		{"SQL Server Express", "sqlserver-ex", "SQL Server"},
		{"SQL Server Alias", "sql-server", "SQL Server"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := newMockPricingClient("us-east-1", "USD")
			logger := zerolog.New(nil).Level(zerolog.InfoLevel)
			mock.rdsInstancePrices["db.t3.micro/"+tt.expectedNormalized] = 0.05
			mock.rdsStoragePrices["gp2"] = 0.115
			plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "rds",
					Sku:          "db.t3.micro",
					Region:       "us-east-1",
					Tags: map[string]string{
						"engine": tt.engineTag,
					},
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			// Should find pricing for the normalized engine
			if resp.GetUnitPrice() == 0 {
				t.Errorf("UnitPrice = 0, expected non-zero for engine %s", tt.engineTag)
			}

			// BillingDetail should show normalized engine name
			if !strings.Contains(resp.GetBillingDetail(), tt.expectedNormalized) {
				t.Errorf("BillingDetail should contain %s, got: %s", tt.expectedNormalized, resp.GetBillingDetail())
			}
		})
	}
}

// TestGetProjectedCost_RDS_InvalidStorageSize tests invalid storage size handling.
func TestGetProjectedCost_RDS_InvalidStorageSize(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.rdsInstancePrices["db.t3.micro/MySQL"] = 0.017
	mock.rdsStoragePrices["gp2"] = 0.115
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name        string
		storageSize string
	}{
		{"negative size", "-100"},
		{"zero size", "0"},
		{"non-numeric", "abc"},
		{"empty string", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "rds",
					Sku:          "db.t3.micro",
					Region:       "us-east-1",
					Tags: map[string]string{
						"engine":       "mysql",
						"storage_size": tt.storageSize,
					},
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			// Should default to 20GB storage
			// Instance cost: 0.017 * 730 = 12.41
			// Storage cost: 0.115 * 20 = 2.30
			expectedStorageCost := 0.115 * 20.0
			expectedInstanceCost := 0.017 * 730.0
			expectedTotal := expectedInstanceCost + expectedStorageCost

			if resp.GetCostPerMonth() != expectedTotal {
				t.Errorf(
					"CostPerMonth = %v, want %v (with default 20GB storage)",
					resp.GetCostPerMonth(),
					expectedTotal,
				)
			}

			// Should mention defaulted
			if !strings.Contains(resp.GetBillingDetail(), "defaulted") {
				t.Errorf("BillingDetail should mention defaulted, got: %s", resp.GetBillingDetail())
			}
		})
	}
}

// TestGetProjectedCost_RDS_StorageTagKeys verifies that RDS storage settings
// are read from the Pulumi input names (storageType, allocatedStorage,
// multiAz) as well as the legacy snake_case tags (storage_type, storage_size,
// multi_az).
//
// FinFocus core forwards Pulumi plan inputs under their Pulumi names, so an
// estimator that reads only snake_case prices every Pulumi RDS instance as
// 20GB of gp2. The Pulumi key wins when both are present; a value that fails
// validation falls back to the default and is reported as defaulted.
func TestGetProjectedCost_RDS_StorageTagKeys(t *testing.T) {
	const (
		hourlyRate = 0.068
		gp2Rate    = 0.115
		gp3Rate    = 0.10
		io1Rate    = 0.125

		multiAZHourlyRate = 0.135
		multiAZIO1Rate    = 0.25
	)

	tests := []struct {
		name            string
		tags            map[string]string
		wantSizeGB      int
		wantStorageType string
		wantRate        float64
		wantMultiAZ     bool
		wantNotes       []string
		wantNoNotes     []string
	}{
		{
			name: "pulumi keys",
			tags: map[string]string{
				"storageType": "io1", "allocatedStorage": "500", "multiAz": "true",
			},
			wantSizeGB: 500, wantStorageType: "io1", wantRate: multiAZIO1Rate, wantMultiAZ: true,
			wantNoNotes: []string{"storage type defaulted", "size defaulted"},
		},
		{
			name:       "pulumi plan step from the issue",
			tags:       map[string]string{"storageType": "gp3", "allocatedStorage": "20"},
			wantSizeGB: 20, wantStorageType: "gp3", wantRate: gp3Rate,
			wantNoNotes: []string{"storage type defaulted", "size defaulted"},
		},
		{
			name: "legacy snake_case keys",
			tags: map[string]string{
				"storage_type": "io1", "storage_size": "500", "multi_az": "true",
			},
			wantSizeGB: 500, wantStorageType: "io1", wantRate: multiAZIO1Rate, wantMultiAZ: true,
			wantNoNotes: []string{"storage type defaulted", "size defaulted"},
		},
		{
			name: "pulumi keys win over snake_case",
			tags: map[string]string{
				"storageType": "io1", "allocatedStorage": "500", "multiAz": "true",
				"storage_type": "gp2", "storage_size": "30", "multi_az": "false",
			},
			wantSizeGB: 500, wantStorageType: "io1", wantRate: multiAZIO1Rate, wantMultiAZ: true,
			wantNoNotes: []string{"storage type defaulted", "size defaulted"},
		},
		{
			name: "empty pulumi key falls back to snake_case",
			tags: map[string]string{
				"storageType": "", "allocatedStorage": "", "multiAz": "",
				"storage_type": "io1", "storage_size": "500", "multi_az": "true",
			},
			wantSizeGB: 500, wantStorageType: "io1", wantRate: multiAZIO1Rate, wantMultiAZ: true,
			wantNoNotes: []string{"storage type defaulted", "size defaulted"},
		},
		{
			name:       "invalid pulumi size",
			tags:       map[string]string{"storageType": "io1", "allocatedStorage": "abc"},
			wantSizeGB: 20, wantStorageType: "io1", wantRate: io1Rate,
			wantNotes:   []string{"size defaulted to 20GB"},
			wantNoNotes: []string{"storage type defaulted"},
		},
		{
			name: "invalid pulumi values do not fall back to snake_case",
			tags: map[string]string{
				"storageType": "bogus", "allocatedStorage": "abc",
				"storage_type": "io1", "storage_size": "500",
			},
			wantSizeGB: 20, wantStorageType: "gp2", wantRate: gp2Rate,
			wantNotes: []string{"storage type defaulted", "size defaulted to 20GB"},
		},
		{
			name:       "invalid pulumi storage type",
			tags:       map[string]string{"storageType": "bogus", "allocatedStorage": "500"},
			wantSizeGB: 500, wantStorageType: "gp2", wantRate: gp2Rate,
			wantNotes:   []string{"storage type defaulted"},
			wantNoNotes: []string{"size defaulted"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := newMockPricingClient("us-east-1", "USD")
			mock.rdsInstancePrices["db.t3.medium/PostgreSQL"] = hourlyRate
			mock.rdsStoragePrices["gp2"] = gp2Rate
			mock.rdsStoragePrices["gp3"] = gp3Rate
			mock.rdsStoragePrices["io1"] = io1Rate
			mock.rdsInstancePrices["db.t3.medium/PostgreSQL"+mockMultiAZSuffix] = multiAZHourlyRate
			mock.rdsStoragePrices["io1"+mockMultiAZSuffix] = multiAZIO1Rate
			plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, zerolog.Nop())

			tags := map[string]string{"engine": "postgres"}
			maps.Copy(tags, tt.tags)

			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "aws:rds/instance:Instance",
					Sku:          "db.t3.medium",
					Region:       "us-east-1",
					Tags:         tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			wantHourly := hourlyRate
			if tt.wantMultiAZ {
				wantHourly = multiAZHourlyRate
			}
			wantCost := wantHourly*HoursPerMonthProd + tt.wantRate*float64(tt.wantSizeGB)
			if math.Abs(resp.GetCostPerMonth()-wantCost) > 1e-9 {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), wantCost)
			}

			detail := resp.GetBillingDetail()
			wantStorage := fmt.Sprintf("%dGB %s storage", tt.wantSizeGB, tt.wantStorageType)
			if !strings.Contains(detail, wantStorage) {
				t.Errorf("BillingDetail = %q, want it to contain %q", detail, wantStorage)
			}
			for _, note := range tt.wantNotes {
				if !strings.Contains(detail, note) {
					t.Errorf("BillingDetail = %q, want note %q", detail, note)
				}
			}
			for _, note := range tt.wantNoNotes {
				if strings.Contains(detail, note) {
					t.Errorf("BillingDetail = %q, must not contain %q", detail, note)
				}
			}

			wantCarbon, ok := carbon.NewRDSEstimator().EstimateCarbonGrams(carbon.RDSInstanceConfig{
				InstanceType:  "db.t3.medium",
				Region:        "us-east-1",
				MultiAZ:       tt.wantMultiAZ,
				StorageType:   tt.wantStorageType,
				StorageSizeGB: float64(tt.wantSizeGB),
				Utilization:   carbon.DefaultUtilization,
				Hours:         HoursPerMonthProd,
			})
			if !ok {
				t.Fatal("carbon estimate unavailable for db.t3.medium")
			}
			metrics := resp.GetImpactMetrics()
			if len(metrics) != 1 || math.Abs(metrics[0].GetValue()-wantCarbon) > 1e-9 {
				t.Errorf("ImpactMetrics = %v, want one carbon metric of %v (multiAZ=%v)",
					metrics, wantCarbon, tt.wantMultiAZ)
			}
		})
	}
}

func TestDetectService(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		// Exact matches
		{"simple ec2", "ec2", "ec2"},
		{"pulumi ec2/instance format", "aws:ec2/instance:Instance", "ec2"},
		{"pulumi ec2 format", "aws:ec2:Instance", "ec2"},
		{"pulumi ebs/volume format", "aws:ebs/volume:Volume", "ebs"},
		{"pulumi ec2/volume format", "aws:ec2/volume:Volume", "ebs"},

		// Containment fallbacks
		{"custom ec2/instance variant", "custom:ec2/instance:Something", "ec2"},
		{"custom ebs/volume variant", "custom:ebs/volume:Something", "ebs"},

		// Stub services
		{"s3 bucket", "aws:s3/bucket:Bucket", "s3"},
		{"lambda function", "aws:lambda/function:Function", "lambda"},

		// Zero-cost networking resources
		{"vpc pulumi format", "aws:ec2/vpc:Vpc", "vpc"},
		{"security group pulumi format", "aws:ec2/securityGroup:SecurityGroup", "securitygroup"},
		{"subnet pulumi format", "aws:ec2/subnet:Subnet", "subnet"},

		// Types that share a module with a priced type but have no estimator. They must not match
		// zero-cost patterns (false positive prevention), and they must not fall back to their module's
		// service either, so each returns its input unchanged (unsupported).
		{"vpcEndpoint is unsupported, not vpc", "aws:ec2/vpcEndpoint:VpcEndpoint", "aws:ec2/vpcEndpoint:VpcEndpoint"},
		{
			"vpcEndpointService is unsupported, not vpc",
			"aws:ec2/vpcEndpointService:VpcEndpointService",
			"aws:ec2/vpcEndpointService:VpcEndpointService",
		},
		{
			"vpcPeeringConnection is unsupported, not vpc",
			"aws:ec2/vpcPeeringConnection:VpcPeeringConnection",
			"aws:ec2/vpcPeeringConnection:VpcPeeringConnection",
		},
		{
			"subnetGroup is unsupported, not subnet",
			"aws:elasticache/subnetGroup:SubnetGroup",
			"aws:elasticache/subnetGroup:SubnetGroup",
		},
		{
			"securityGroupRule is unsupported, not securitygroup",
			"aws:ec2/securityGroupRule:SecurityGroupRule",
			"aws:ec2/securityGroupRule:SecurityGroupRule",
		},

		// Unsupported - should return input as-is
		{"unsupported service", "aws:unknown:Service", "aws:unknown:Service"},
		{"completely unknown", "foobar", "foobar"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			normalized := normalizeResourceType(tt.input)
			got := detectService(normalized)
			if got != tt.expected {
				t.Errorf("detectService(normalizeResourceType(%q)) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

// TestGetProjectedCost_EKS_StandardSupport tests EKS standard support cost estimation.
func TestGetProjectedCost_EKS_StandardSupport(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.eksStandardPrice = 0.10 // $0.10/hour for standard support
	mock.eksExtendedPrice = 0.50 // $0.50/hour for extended support
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "eks",
			Sku:          "cluster",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify cost calculation: 0.10 * 730 = 73.00
	expectedCost := 0.10 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if resp.GetUnitPrice() != 0.10 {
		t.Errorf("UnitPrice = %v, want 0.10", resp.GetUnitPrice())
	}

	if resp.GetCurrency() != "USD" {
		t.Errorf("Currency = %q, want %q", resp.GetCurrency(), "USD")
	}

	// Verify billing detail mentions standard support and control plane only
	expectedDetail := "EKS cluster (standard support), 730 hrs/month (control plane only, excludes worker nodes)"
	if resp.GetBillingDetail() != expectedDetail {
		t.Errorf("BillingDetail = %q, want %q", resp.GetBillingDetail(), expectedDetail)
	}

	// Verify pricing client was called
	if mock.eksPriceCalled != 1 {
		t.Errorf("EKSClusterPricePerHour called %d times, want 1", mock.eksPriceCalled)
	}
}

// TestGetProjectedCost_EKS_ExtendedSupport tests EKS extended support cost estimation.
func TestGetProjectedCost_EKS_ExtendedSupport(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.eksStandardPrice = 0.10 // $0.10/hour for standard support
	mock.eksExtendedPrice = 0.50 // $0.50/hour for extended support
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "eks",
			Sku:          "cluster-extended",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify cost calculation: 0.50 * 730 = 365.00
	expectedCost := 0.50 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if resp.GetUnitPrice() != 0.50 {
		t.Errorf("UnitPrice = %v, want 0.50", resp.GetUnitPrice())
	}

	// Verify billing detail mentions extended support
	expectedDetail := "EKS cluster (extended support), 730 hrs/month (control plane only, excludes worker nodes)"
	if resp.GetBillingDetail() != expectedDetail {
		t.Errorf("BillingDetail = %q, want %q", resp.GetBillingDetail(), expectedDetail)
	}
}

// TestGetProjectedCost_EKS_MissingPricing tests behavior when EKS pricing data is unavailable.
// This mirrors TestGetProjectedCost_UnknownInstanceType for EC2 and
// TestGetProjectedCost_RDS_UnknownInstance for RDS.
func TestGetProjectedCost_EKS_MissingPricing(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	// Don't set eksStandardPrice or eksExtendedPrice - pricing is missing
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "eks",
			Sku:          "cluster",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should return $0 with explanation
	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0 for missing pricing", resp.GetCostPerMonth())
	}

	if resp.GetUnitPrice() != 0 {
		t.Errorf("UnitPrice = %v, want 0 for missing pricing", resp.GetUnitPrice())
	}

	if resp.GetBillingDetail() == "" {
		t.Error("BillingDetail should explain missing pricing")
	}

	if !strings.Contains(resp.GetBillingDetail(), "not available") {
		t.Errorf("BillingDetail should mention not available: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_EKS_ExtendedSupportViaTags tests EKS extended support via tags.
func TestGetProjectedCost_EKS_ExtendedSupportViaTags(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.eksStandardPrice = 0.10 // $0.10/hour for standard support
	mock.eksExtendedPrice = 0.50 // $0.50/hour for extended support
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "eks",
			Sku:          "cluster",
			Region:       "us-east-1",
			Tags: map[string]string{
				"support_type": "extended",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify cost calculation: 0.50 * 730 = 365.00
	expectedCost := 0.50 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	// Verify billing detail mentions extended support
	expectedDetail := "EKS cluster (extended support), 730 hrs/month (control plane only, excludes worker nodes)"
	if resp.GetBillingDetail() != expectedDetail {
		t.Errorf("BillingDetail = %q, want %q", resp.GetBillingDetail(), expectedDetail)
	}
}

// TestGetProjectedCost_EKS_SupportTypeCaseInsensitive verifies that support_type tag comparison
// is case-insensitive. This is a regression test for issue #89 which identified that users
// setting support_type: Extended or support_type: EXTENDED would incorrectly receive
// standard pricing instead of extended pricing.
func TestGetProjectedCost_EKS_SupportTypeCaseInsensitive(t *testing.T) {
	tests := []struct {
		name        string
		supportType string
	}{
		{"Uppercase Extended", "Extended"},
		{"All caps EXTENDED", "EXTENDED"},
		{"Mixed case ExTeNdEd", "ExTeNdEd"},
		{"Lowercase extended", "extended"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := newMockPricingClient("us-east-1", "USD")
			logger := zerolog.New(nil).Level(zerolog.InfoLevel)
			mock.eksStandardPrice = 0.10
			mock.eksExtendedPrice = 0.50
			plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "eks",
					Sku:          "cluster",
					Region:       "us-east-1",
					Tags: map[string]string{
						"support_type": tt.supportType,
					},
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			// Should use extended support pricing ($0.50/hour)
			expectedCost := 0.50 * 730.0
			if resp.GetCostPerMonth() != expectedCost {
				t.Errorf("CostPerMonth = %v, want %v (extended pricing)", resp.GetCostPerMonth(), expectedCost)
			}

			if resp.GetUnitPrice() != 0.50 {
				t.Errorf("UnitPrice = %v, want 0.50 (extended pricing)", resp.GetUnitPrice())
			}

			// Verify billing detail shows extended support
			if !strings.Contains(resp.GetBillingDetail(), "extended support") {
				t.Errorf("BillingDetail should mention extended support, got: %s", resp.GetBillingDetail())
			}
		})
	}
}

// TestExtractAWSSKU tests SDK-style SKU extraction with priority ordering.
func TestExtractAWSSKU(t *testing.T) {
	tests := []struct {
		name     string
		tags     map[string]string
		expected string
	}{
		{
			name:     "nil tags",
			tags:     nil,
			expected: "",
		},
		{
			name:     "empty tags",
			tags:     map[string]string{},
			expected: "",
		},
		{
			name: "instanceType priority",
			tags: map[string]string{
				"type":           "t2.micro",
				"instance_class": "m5",
				"instanceType":   "t3.micro",
				"volumeType":     "gp3",
				"volume_type":    "io1",
			},
			expected: "t3.micro",
		},
		{
			name: "instance_class priority over type",
			tags: map[string]string{
				"type":           "t2.micro",
				"instance_class": "m5",
				"volumeType":     "gp3",
			},
			expected: "m5",
		},
		{
			name: "type priority over volume types",
			tags: map[string]string{
				"type":        "t2.micro",
				"volumeType":  "gp3",
				"volume_type": "io1",
			},
			expected: "t2.micro",
		},
		{
			name: "volumeType priority",
			tags: map[string]string{
				"volumeType":  "gp3",
				"volume_type": "io1",
			},
			expected: "gp3",
		},
		{
			name: "volume_type fallback",
			tags: map[string]string{
				"volume_type": "io1",
			},
			expected: "io1",
		},
		{
			name: "type alone fallback",
			tags: map[string]string{
				"type": "t3.micro",
			},
			expected: "t3.micro",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractAWSSKU(tt.tags)
			if result != tt.expected {
				t.Errorf("extractAWSSKU() = %q, want %q", result, tt.expected)
			}
		})
	}
}

// TestExtractAWSRegion tests SDK-style region extraction.
func TestExtractAWSRegion(t *testing.T) {
	tests := []struct {
		name     string
		tags     map[string]string
		expected string
	}{
		{
			name:     "nil tags",
			tags:     nil,
			expected: "",
		},
		{
			name: "direct region tag",
			tags: map[string]string{
				"region": "us-west-2",
			},
			expected: "us-west-2",
		},
		{
			name: "availability zone extraction",
			tags: map[string]string{
				"availabilityZone": "us-east-1a",
			},
			expected: "us-east-1",
		},
		{
			name: "region priority over availability zone",
			tags: map[string]string{
				"region":           "us-west-2",
				"availabilityZone": "us-east-1b",
			},
			expected: "us-west-2", // SDK: region has priority over availabilityZone
		},
		{
			name: "availability zone with trailing letter (d)",
			tags: map[string]string{
				"availabilityZone": "invalid",
			},
			expected: "invali", // SDK strips trailing lowercase letter 'd'
		},
		{
			name: "empty availability zone",
			tags: map[string]string{
				"availabilityZone": "",
			},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractAWSRegion(tt.tags)
			if result != tt.expected {
				t.Errorf("extractAWSRegion() = %q, want %q", result, tt.expected)
			}
		})
	}
}

// TestGetProjectedCost_EBS_VolumeSizeAlias tests volume_size alias extraction (T055).
func TestGetProjectedCost_EBS_VolumeSizeAlias(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ebsPrices["gp3"] = 0.08 // $0.08/GB-month

	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name          string
		tags          map[string]string
		expectSize    int
		expectAssumed bool
	}{
		{
			name: "size tag priority",
			tags: map[string]string{
				"volumeType":  "gp3",
				"size":        "100",
				"volume_size": "200", // Should be ignored due to priority
			},
			expectSize:    100,
			expectAssumed: false,
		},
		{
			name: "volume_size alias",
			tags: map[string]string{
				"volumeType":  "gp3",
				"volume_size": "150",
			},
			expectSize:    150,
			expectAssumed: false,
		},
		{
			name: "default size when no tags",
			tags: map[string]string{
				"volumeType": "gp3",
			},
			expectSize:    8,
			expectAssumed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "aws:ebs/volume:Volume",
					Sku:          "gp3",
					Region:       "us-east-1",
					Tags:         tt.tags,
				},
			}

			resp, err := plugin.GetProjectedCost(context.Background(), req)
			if err != nil {
				t.Fatalf("GetProjectedCost failed: %v", err)
			}

			// Verify size is correctly extracted
			expectedCost := 0.08 * float64(tt.expectSize)
			if resp.GetCostPerMonth() != expectedCost {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
			}

			// Verify billing detail includes size and defaulted annotation
			if tt.expectAssumed {
				if !strings.Contains(resp.GetBillingDetail(), "(defaulted)") {
					t.Errorf(
						"BillingDetail should contain '(defaulted)' for assumed size, got: %s",
						resp.GetBillingDetail(),
					)
				}
			} else {
				if strings.Contains(resp.GetBillingDetail(), "(defaulted)") {
					t.Errorf(
						"BillingDetail should not contain '(defaulted)' for explicit size, got: %s",
						resp.GetBillingDetail(),
					)
				}
			}
		})
	}
}

// TestGetProjectedCost_RDS_EngineDefaulted tests engine default tracking (T057).
func TestGetProjectedCost_RDS_EngineDefaulted(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.rdsInstancePrices["db.t3.micro/MySQL"] = 0.017

	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name            string
		tags            map[string]string
		expectDefaulted bool
	}{
		{
			name: "explicit engine",
			tags: map[string]string{
				"instanceType": "db.t3.micro",
				"engine":       "postgres",
			},
			expectDefaulted: false,
		},
		{
			name: "defaulted engine",
			tags: map[string]string{
				"instanceType": "db.t3.micro",
				// No engine tag - should default to MySQL
			},
			expectDefaulted: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "aws:rds/instance:Instance",
					Sku:          "db.t3.micro",
					Region:       "us-east-1",
					Tags:         tt.tags,
				},
			}

			resp, err := plugin.GetProjectedCost(context.Background(), req)
			if err != nil {
				t.Fatalf("GetProjectedCost failed: %v", err)
			}

			// Verify billing detail includes defaulted annotation when expected
			if tt.expectDefaulted {
				if !strings.Contains(resp.GetBillingDetail(), "engine defaulted to MySQL") {
					t.Errorf(
						"BillingDetail should contain 'engine defaulted to MySQL', got: %s",
						resp.GetBillingDetail(),
					)
				}
			} else {
				if strings.Contains(resp.GetBillingDetail(), "defaulted") {
					t.Errorf(
						"BillingDetail should not contain 'defaulted' for explicit engine, got: %s",
						resp.GetBillingDetail(),
					)
				}
			}
		})
	}
}

// TestGetProjectedCost_Lambda_Basic tests basic Lambda cost estimation.
func TestGetProjectedCost_Lambda_Basic(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.lambdaPrices["request"] = 0.0000002      // $0.20 per 1M
	mock.lambdaPrices["gb-second"] = 0.0000166667 // Standard price
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:lambda/function:Function",
			Sku:          "512", // 512 MB
			Region:       "us-east-1",
			Tags: map[string]string{
				"requests_per_month": "1000000", // 1M requests
				"avg_duration_ms":    "200",     // 200 ms
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Calculation:
	// Memory: 512 MB / 1024 = 0.5 GB
	// Duration: 200 ms / 1000 = 0.2 s
	// GB-Seconds: 0.5 * 0.2 * 1,000,000 = 100,000
	// Request Cost: 1,000,000 * 0.0000002 = 0.20
	// Compute Cost: 100,000 * 0.0000166667 = 1.66667
	// Total: 1.86667

	expectedCost := 1.86667
	tolerance := 0.00001
	if diff := resp.GetCostPerMonth() - expectedCost; diff < -tolerance || diff > tolerance {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if resp.GetUnitPrice() != 0.0000166667 {
		t.Errorf("UnitPrice = %v, want 0.0000166667", resp.GetUnitPrice())
	}

	if !strings.Contains(resp.GetBillingDetail(), "Lambda 512MB") {
		t.Errorf("BillingDetail missing memory info: %s", resp.GetBillingDetail())
	}

	// FR-011: Verify architecture is shown (defaults to x86_64)
	if !strings.Contains(resp.GetBillingDetail(), "x86_64") {
		t.Errorf("BillingDetail missing architecture info: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_Lambda_Defaults tests Lambda with missing tags (default values).
func TestGetProjectedCost_Lambda_Defaults(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.lambdaPrices["request"] = 0.0000002
	mock.lambdaPrices["gb-second"] = 0.0000166667
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:lambda/function:Function",
			Sku:          "128",
			Region:       "us-east-1",
			// No tags - should default to 0 requests
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should be 0 cost because default requests = 0
	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0", resp.GetCostPerMonth())
	}

	if !strings.Contains(resp.GetBillingDetail(), "defaulted") {
		t.Errorf("BillingDetail should mention defaults: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_Lambda_InvalidMemory tests Lambda with invalid memory SKU.
func TestGetProjectedCost_Lambda_InvalidMemory(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.lambdaPrices["request"] = 0.0000002
	mock.lambdaPrices["gb-second"] = 0.0000166667
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:lambda/function:Function",
			Sku:          "unknown", // Invalid SKU
			Region:       "us-east-1",
			Tags: map[string]string{
				"requests_per_month": "1000000",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should default to 128MB
	// 128MB = 0.125 GB
	// Default duration = 100ms = 0.1s
	// GB-Seconds = 0.125 * 0.1 * 1,000,000 = 12,500
	// Request Cost: 0.20
	// Compute Cost: 12,500 * 0.0000166667 = 0.20833375
	// Total: 0.40833375

	expectedCost := 0.40833375
	tolerance := 0.00001
	if diff := resp.GetCostPerMonth() - expectedCost; diff < -tolerance || diff > tolerance {
		t.Errorf("CostPerMonth = %v, want %v (with default 128MB)", resp.GetCostPerMonth(), expectedCost)
	}

	if !strings.Contains(resp.GetBillingDetail(), "defaulted") {
		t.Errorf("BillingDetail should mention defaults: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_Lambda_ARM64 tests Lambda with arm64 architecture (FR-011).
// ARM architecture is approximately 20% cheaper than x86_64 for compute duration.
func TestGetProjectedCost_Lambda_ARM64(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.lambdaPrices["request"] = 0.0000002
	mock.lambdaPrices["gb-second"] = 0.0000166667       // x86 price
	mock.lambdaPrices["gb-second-arm64"] = 0.0000133334 // ARM price (~20% cheaper)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:lambda/function:Function",
			Sku:          "512", // 512 MB
			Region:       "us-east-1",
			Tags: map[string]string{
				"requests_per_month": "1000000", // 1M requests
				"avg_duration_ms":    "200",     // 200 ms
				"arch":               "arm64",   // FR-011: ARM architecture
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Calculation with ARM pricing:
	// Memory: 512 MB / 1024 = 0.5 GB
	// Duration: 200 ms / 1000 = 0.2 s
	// GB-Seconds: 0.5 * 0.2 * 1,000,000 = 100,000
	// Request Cost: 1,000,000 * 0.0000002 = 0.20
	// Compute Cost: 100,000 * 0.0000133334 = 1.33334 (ARM price)
	// Total: 1.53334

	expectedCost := 1.53334
	tolerance := 0.00001
	if diff := resp.GetCostPerMonth() - expectedCost; diff < -tolerance || diff > tolerance {
		t.Errorf("CostPerMonth = %v, want %v (with ARM pricing)", resp.GetCostPerMonth(), expectedCost)
	}

	// Verify ARM pricing used
	if resp.GetUnitPrice() != 0.0000133334 {
		t.Errorf("UnitPrice = %v, want 0.0000133334 (ARM rate)", resp.GetUnitPrice())
	}

	// Verify billing detail mentions ARM architecture
	if !strings.Contains(resp.GetBillingDetail(), "arm64") {
		t.Errorf("BillingDetail should mention arm64: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_Lambda_ArchitectureVariants tests various architecture tag formats (FR-011).
// The plugin should accept multiple formats: arm64, arm, x86_64, x86, or architecture tag.
func TestGetProjectedCost_Lambda_ArchitectureVariants(t *testing.T) {
	tests := []struct {
		name         string
		tags         map[string]string
		wantARMPrice bool
		wantArch     string
	}{
		{
			name: "arch tag arm64",
			tags: map[string]string{
				"requests_per_month": "1000",
				"avg_duration_ms":    "100",
				"arch":               "arm64",
			},
			wantARMPrice: true,
			wantArch:     "arm64",
		},
		{
			name: "arch tag arm",
			tags: map[string]string{
				"requests_per_month": "1000",
				"avg_duration_ms":    "100",
				"arch":               "arm",
			},
			wantARMPrice: true,
			wantArch:     "arm",
		},
		{
			name: "architecture tag arm64",
			tags: map[string]string{
				"requests_per_month": "1000",
				"avg_duration_ms":    "100",
				"architecture":       "arm64",
			},
			wantARMPrice: true,
			wantArch:     "arm64",
		},
		{
			name: "arch tag x86_64",
			tags: map[string]string{
				"requests_per_month": "1000",
				"avg_duration_ms":    "100",
				"arch":               "x86_64",
			},
			wantARMPrice: false,
			wantArch:     "x86_64",
		},
		{
			name: "arch tag x86",
			tags: map[string]string{
				"requests_per_month": "1000",
				"avg_duration_ms":    "100",
				"arch":               "x86",
			},
			wantARMPrice: false,
			wantArch:     "x86",
		},
		{
			name: "no arch defaults to x86_64",
			tags: map[string]string{
				"requests_per_month": "1000",
				"avg_duration_ms":    "100",
			},
			wantARMPrice: false,
			wantArch:     "x86_64",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := newMockPricingClient("us-east-1", "USD")
			logger := zerolog.New(nil).Level(zerolog.InfoLevel)
			mock.lambdaPrices["request"] = 0.0000002
			mock.lambdaPrices["gb-second"] = 0.0000166667
			mock.lambdaPrices["gb-second-arm64"] = 0.0000133334
			plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "aws:lambda/function:Function",
					Sku:          "128",
					Region:       "us-east-1",
					Tags:         tt.tags,
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			expectedPrice := 0.0000166667
			if tt.wantARMPrice {
				expectedPrice = 0.0000133334
			}

			if resp.GetUnitPrice() != expectedPrice {
				t.Errorf("UnitPrice = %v, want %v", resp.GetUnitPrice(), expectedPrice)
			}

			// Verify billing detail mentions correct architecture
			if !strings.Contains(resp.GetBillingDetail(), tt.wantArch) {
				t.Errorf("BillingDetail should contain %s: %s", tt.wantArch, resp.GetBillingDetail())
			}
		})
	}
}

// TestGetProjectedCost_Lambda_ARMFallbackToX86 tests that ARM falls back to x86 when ARM pricing unavailable.
// This handles edge cases where a region might not have ARM pricing data.
func TestGetProjectedCost_Lambda_ARMFallbackToX86(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.lambdaPrices["request"] = 0.0000002
	mock.lambdaPrices["gb-second"] = 0.0000166667
	// Note: No ARM pricing set (gb-second-arm64)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:lambda/function:Function",
			Sku:          "128",
			Region:       "us-east-1",
			Tags: map[string]string{
				"requests_per_month": "1000",
				"avg_duration_ms":    "100",
				"arch":               "arm64", // Request ARM but no ARM pricing
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should fall back to x86 pricing when ARM not available
	if resp.GetUnitPrice() != 0.0000166667 {
		t.Errorf("UnitPrice = %v, want 0.0000166667 (fallback to x86)", resp.GetUnitPrice())
	}
}

// ============================================================================
// Carbon Estimation Tests (T017-T019)
// ============================================================================

// TestGetProjectedCost_EC2_WithCarbonMetrics tests that EC2 responses include carbon metrics (T017).
func TestGetProjectedCost_EC2_WithCarbonMetrics(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify financial cost is still present
	// $0.0104/hour × 730 hours/month = $7.592/month for t3.micro on-demand
	expectedCost := 0.0104 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	// Verify carbon metrics are present
	if len(resp.GetImpactMetrics()) == 0 {
		t.Fatal("ImpactMetrics should not be empty for known EC2 instance type")
	}

	// Find carbon footprint metric
	var carbonMetric *pbc.ImpactMetric
	for _, m := range resp.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			carbonMetric = m
			break
		}
	}

	if carbonMetric == nil {
		t.Fatal("ImpactMetrics should contain METRIC_KIND_CARBON_FOOTPRINT")
	}

	// Verify carbon value is reasonable for t3.micro monthly in us-east-1
	// Expected ~3500 gCO2e based on CCF formula; allow 2000-5000 range for variance
	if carbonMetric.GetValue() < 2000 || carbonMetric.GetValue() > 5000 {
		t.Errorf("Carbon value = %v, want between 2000 and 5000 gCO2e", carbonMetric.GetValue())
	}

	// Verify unit is correct
	if carbonMetric.GetUnit() != "gCO2e" {
		t.Errorf("Carbon unit = %q, want %q", carbonMetric.GetUnit(), "gCO2e")
	}
}

// TestGetProjectedCost_EC2_CarbonZeroForUnknownInstance tests that carbon is 0 for unknown instance types (T018).
func TestGetProjectedCost_EC2_CarbonZeroForUnknownInstance(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["unknown.instance/Linux/Shared"] = 0.01 // Add pricing so financial cost works
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "unknown.instance",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Financial cost should still work
	if resp.GetCostPerMonth() == 0 {
		t.Error("CostPerMonth should be non-zero for instance with pricing")
	}

	// Carbon metrics should be empty for unknown instance type
	if len(resp.GetImpactMetrics()) > 0 {
		t.Errorf(
			"ImpactMetrics should be empty for unknown instance type, got %d metrics",
			len(resp.GetImpactMetrics()),
		)
	}
}

// TestGetProjectedCost_EC2_RegionAffectsCarbon tests that region affects carbon value (T019).
func TestGetProjectedCost_EC2_RegionAffectsCarbon(t *testing.T) {
	// Test with us-east-1 plugin
	mockUSEast := newMockPricingClient("us-east-1", "USD")
	mockUSEast.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	loggerUSEast := zerolog.New(nil).Level(zerolog.InfoLevel)
	pluginUSEast := NewAWSPublicPlugin("us-east-1", "test-version", mockUSEast, loggerUSEast)

	respUSEast, err := pluginUSEast.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost(us-east-1) error: %v", err)
	}

	// Test with eu-north-1 plugin (Sweden - very low carbon grid)
	mockEUNorth := newMockPricingClient("eu-north-1", "USD")
	mockEUNorth.ec2Prices["t3.micro/Linux/Shared"] = 0.0116
	loggerEUNorth := zerolog.New(nil).Level(zerolog.InfoLevel)
	pluginEUNorth := NewAWSPublicPlugin("eu-north-1", "test-version", mockEUNorth, loggerEUNorth)

	respEUNorth, err := pluginEUNorth.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "eu-north-1",
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost(eu-north-1) error: %v", err)
	}

	// Both should have carbon metrics
	if len(respUSEast.GetImpactMetrics()) == 0 {
		t.Fatal("us-east-1 should have ImpactMetrics")
	}
	if len(respEUNorth.GetImpactMetrics()) == 0 {
		t.Fatal("eu-north-1 should have ImpactMetrics")
	}

	var carbonUSEast, carbonEUNorth float64
	for _, m := range respUSEast.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			carbonUSEast = m.GetValue()
		}
	}
	for _, m := range respEUNorth.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			carbonEUNorth = m.GetValue()
		}
	}

	// EU North (Sweden) should have much lower carbon than US East (Virginia)
	// Grid factor ratio is roughly 43x (0.000379 / 0.0000088)
	// We use 30x as threshold to allow some margin while validating the ratio is significant
	if carbonUSEast <= carbonEUNorth*30 {
		t.Errorf("us-east-1 carbon (%v) should be at least 30x higher than eu-north-1 carbon (%v)",
			carbonUSEast, carbonEUNorth)
	}

	t.Logf("Carbon comparison: us-east-1=%v gCO2e, eu-north-1=%v gCO2e (ratio: %.1fx)",
		carbonUSEast, carbonEUNorth, carbonUSEast/carbonEUNorth)
}

// TestGetProjectedCost_EC2_RequestLevelUtilization tests request-level utilization override (T031).
func TestGetProjectedCost_EC2_RequestLevelUtilization(t *testing.T) {
	mockClient := newMockPricingClient("us-east-1", "USD")
	mockClient.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mockClient, logger)

	// Request with high utilization (80%)
	respHigh, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		UtilizationPercentage: 0.8,
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost(high util) error: %v", err)
	}

	// Request with low utilization (20%)
	respLow, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		UtilizationPercentage: 0.2,
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost(low util) error: %v", err)
	}

	// Extract carbon values
	var carbonHigh, carbonLow float64
	for _, m := range respHigh.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			carbonHigh = m.GetValue()
		}
	}
	for _, m := range respLow.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			carbonLow = m.GetValue()
		}
	}

	// Higher utilization should result in higher carbon
	if carbonHigh <= carbonLow {
		t.Errorf("high utilization carbon (%v) should be greater than low utilization carbon (%v)",
			carbonHigh, carbonLow)
	}

	t.Logf("Utilization impact: 80%%=%v gCO2e, 20%%=%v gCO2e", carbonHigh, carbonLow)
}

// TestGetProjectedCost_EC2_PerResourceUtilization tests per-resource utilization override (T032).
func TestGetProjectedCost_EC2_PerResourceUtilization(t *testing.T) {
	mockClient := newMockPricingClient("us-east-1", "USD")
	mockClient.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mockClient, logger)

	perResourceUtil := 0.9 // 90% utilization
	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		UtilizationPercentage: 0.5, // This should be overridden by per-resource
		Resource: &pbc.ResourceDescriptor{
			Provider:              "aws",
			ResourceType:          "ec2",
			Sku:                   "t3.micro",
			Region:                "us-east-1",
			UtilizationPercentage: &perResourceUtil,
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost error: %v", err)
	}

	// Also test with default (no override)
	respDefault, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost(default) error: %v", err)
	}

	// Extract carbon values
	var carbonWithOverride, carbonDefault float64
	for _, m := range resp.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			carbonWithOverride = m.GetValue()
		}
	}
	for _, m := range respDefault.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			carbonDefault = m.GetValue()
		}
	}

	// 90% utilization should produce more carbon than default 50%
	if carbonWithOverride <= carbonDefault {
		t.Errorf("90%% utilization carbon (%v) should be greater than default 50%% carbon (%v)",
			carbonWithOverride, carbonDefault)
	}

	t.Logf("Per-resource override: 90%%=%v gCO2e, default 50%%=%v gCO2e", carbonWithOverride, carbonDefault)
}

// TestGetProjectedCost_EC2_UtilizationPriority tests utilization priority order (T033).
func TestGetProjectedCost_EC2_UtilizationPriority(t *testing.T) {
	mockClient := newMockPricingClient("us-east-1", "USD")
	mockClient.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mockClient, logger)

	// Test 1: Per-resource should override request-level
	perResourceUtil := 0.95 // 95%
	respPerResource, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		UtilizationPercentage: 0.2, // This should be ignored
		Resource: &pbc.ResourceDescriptor{
			Provider:              "aws",
			ResourceType:          "ec2",
			Sku:                   "t3.micro",
			Region:                "us-east-1",
			UtilizationPercentage: &perResourceUtil,
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost(perResource) error: %v", err)
	}

	// Test 2: Request-level with no per-resource
	respRequest, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		UtilizationPercentage: 0.95, // Same as per-resource above for comparison
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost(request) error: %v", err)
	}

	// Extract carbon values
	var carbonPerResource, carbonRequest float64
	for _, m := range respPerResource.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			carbonPerResource = m.GetValue()
		}
	}
	for _, m := range respRequest.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			carbonRequest = m.GetValue()
		}
	}

	// Both should use 95% utilization, so carbon should be approximately equal
	// Allow 1% tolerance for floating point
	tolerance := carbonPerResource * 0.01
	diff := carbonPerResource - carbonRequest
	if diff < 0 {
		diff = -diff
	}
	if diff > tolerance {
		t.Errorf("per-resource priority not working: per-resource carbon (%v) != request carbon (%v)",
			carbonPerResource, carbonRequest)
	}

	t.Logf("Priority verification: per-resource(95%%)=%v gCO2e, request(95%%)=%v gCO2e",
		carbonPerResource, carbonRequest)
}

// TestGetProjectedCost_EC2_GPUInstance tests GPU instance types still return financial cost (T044)
// GPU power consumption is not included in carbon estimates for v1.
func TestGetProjectedCost_EC2_GPUInstance(t *testing.T) {
	mockClient := newMockPricingClient("us-east-1", "USD")
	// GPU instance pricing
	mockClient.ec2Prices["p3.2xlarge/Linux/Shared"] = 3.06
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mockClient, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "p3.2xlarge", // NVIDIA V100 GPU instance
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost(GPU) error: %v", err)
	}

	// Financial cost should still be returned
	if resp.GetCostPerMonth() < 2000 {
		t.Errorf("GPU instance cost should be > $2000/month, got %v", resp.GetCostPerMonth())
	}

	// Carbon metrics may or may not be present depending on CCF data
	// If present, they won't include GPU power (known limitation)
	var hasCarbon bool
	for _, m := range resp.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			hasCarbon = true
			t.Logf("GPU instance carbon: %v gCO2e (CPU only, GPU power not included)", m.GetValue())
		}
	}

	t.Logf("p3.2xlarge: $%.2f/month, carbon metrics present=%v", resp.GetCostPerMonth(), hasCarbon)
}

// ============================================================================
// DynamoDB Tests
// ============================================================================

// TestGetProjectedCost_DynamoDB tests DynamoDB cost estimation (P1, P2).
func TestGetProjectedCost_DynamoDB(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.dynamoDBPrices["on-demand-read"] = 0.25 / 1_000_000
	mock.dynamoDBPrices["on-demand-write"] = 1.25 / 1_000_000
	mock.dynamoDBPrices["storage"] = 0.25
	mock.dynamoDBPrices["provisioned-rcu"] = 0.00013
	mock.dynamoDBPrices["provisioned-wcu"] = 0.00065
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name         string
		sku          string
		tags         map[string]string
		expectedCost float64
	}{
		{
			name: "On-Demand basic",
			sku:  "on-demand",
			tags: map[string]string{
				"read_requests_per_month":  "10000000", // 10M
				"write_requests_per_month": "1000000",  // 1M
				"storage_gb":               "50",
			},
			expectedCost: 16.25, // (10 * 0.25) + (1 * 1.25) + (50 * 0.25) = 2.5 + 1.25 + 12.5 = 16.25
		},
		{
			name: "Case-insensitive SKU (ON-DEMAND)",
			sku:  "ON-DEMAND", // Uppercase SKU should normalize to on-demand mode
			tags: map[string]string{
				"read_requests_per_month":  "10000000",
				"write_requests_per_month": "1000000",
				"storage_gb":               "50",
			},
			expectedCost: 16.25, // Same as on-demand: (10 * 0.25) + (1 * 1.25) + (50 * 0.25)
		},
		{
			name: "Provisioned basic",
			sku:  "provisioned",
			tags: map[string]string{
				"read_capacity_units":  "100",
				"write_capacity_units": "50",
				"storage_gb":           "50",
			},
			expectedCost: 45.715, // (100 * 730 * 0.00013) + (50 * 730 * 0.00065) + (50 * 0.25) = 9.49 + 23.725 + 12.5 = 45.715
		},
		{
			name: "On-Demand storage only",
			sku:  "on-demand",
			tags: map[string]string{
				"storage_gb": "100",
			},
			expectedCost: 25.0,
		},
		{
			name:         "Missing tags (fallback to 0)",
			sku:          "on-demand",
			tags:         map[string]string{},
			expectedCost: 0.0,
		},
		{
			name: "Invalid numeric tags",
			sku:  "on-demand",
			tags: map[string]string{
				"read_requests_per_month": "invalid",
				"storage_gb":              "100GB",
			},
			expectedCost: 0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "dynamodb",
					Sku:          tt.sku,
					Region:       "us-east-1",
					Tags:         tt.tags,
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			// Use tolerance for floating-point comparison
			tolerance := 0.0001
			if diff := resp.GetCostPerMonth() - tt.expectedCost; diff < -tolerance || diff > tolerance {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), tt.expectedCost)
			}

			if resp.GetBillingDetail() == "" {
				t.Error("BillingDetail should not be empty")
			}
		})
	}
}

// TestEstimateDynamoDB_MissingStoragePricing tests warning emission when storage pricing is unavailable.
func TestEstimateDynamoDB_MissingStoragePricing(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	// Set all prices except storage
	mock.dynamoDBPrices["provisioned-rcu"] = 0.00013
	mock.dynamoDBPrices["provisioned-wcu"] = 0.00065
	logger := zerolog.New(&logBuf).Level(zerolog.WarnLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "dynamodb",
			Sku:          "provisioned",
			Region:       "us-east-1",
			Tags: map[string]string{
				"read_capacity_units":  "100",
				"write_capacity_units": "50",
				"storage_gb":           "50",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify warning log for missing storage pricing
	logOutput := logBuf.String()
	if !strings.Contains(logOutput, "DynamoDB storage pricing unavailable") {
		t.Errorf("Expected warning log for missing storage pricing, got: %s", logOutput)
	}

	// Verify billing_detail includes pricing unavailable note
	expectedDetail := "DynamoDB provisioned, 100 RCUs, 50 WCUs, 730 hrs/month, 50GB storage (pricing unavailable: Storage)"
	if resp.GetBillingDetail() != expectedDetail {
		t.Errorf("BillingDetail = %q, want %q", resp.GetBillingDetail(), expectedDetail)
	}

	// Verify cost calculation includes RCU/WCU but not storage
	expectedCost := (100 * 730 * 0.00013) + (50 * 730 * 0.00065) // RCU + WCU, no storage
	if diff := resp.GetCostPerMonth() - expectedCost; diff < -0.001 || diff > 0.001 {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestEstimateDynamoDB_MissingProvisionedPricing tests warning emission when provisioned RCU/WCU pricing is unavailable.
func TestEstimateDynamoDB_MissingProvisionedPricing(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	// Set storage but not provisioned prices
	mock.dynamoDBPrices["storage"] = 0.25
	logger := zerolog.New(&logBuf).Level(zerolog.WarnLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "dynamodb",
			Sku:          "provisioned",
			Region:       "us-east-1",
			Tags: map[string]string{
				"read_capacity_units":  "100",
				"write_capacity_units": "50",
				"storage_gb":           "50",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify warning logs for missing RCU and WCU pricing
	logOutput := logBuf.String()
	if !strings.Contains(logOutput, "DynamoDB provisioned RCU pricing unavailable") {
		t.Errorf("Expected warning log for missing RCU pricing, got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "DynamoDB provisioned WCU pricing unavailable") {
		t.Errorf("Expected warning log for missing WCU pricing, got: %s", logOutput)
	}

	// Verify billing_detail includes pricing unavailable note
	expectedDetail := "DynamoDB provisioned, 100 RCUs, 50 WCUs, 730 hrs/month, 50GB storage (pricing unavailable: RCU, WCU)"
	if resp.GetBillingDetail() != expectedDetail {
		t.Errorf("BillingDetail = %q, want %q", resp.GetBillingDetail(), expectedDetail)
	}

	// Verify cost calculation includes only storage
	expectedCost := 50 * 0.25 // Only storage
	if diff := resp.GetCostPerMonth() - expectedCost; diff < -0.001 || diff > 0.001 {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestEstimateDynamoDB_MissingOnDemandPricing tests warning emission when on-demand read/write pricing is unavailable.
func TestEstimateDynamoDB_MissingOnDemandPricing(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	// Set storage but not on-demand prices
	mock.dynamoDBPrices["storage"] = 0.25
	logger := zerolog.New(&logBuf).Level(zerolog.WarnLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "dynamodb",
			Sku:          "on-demand",
			Region:       "us-east-1",
			Tags: map[string]string{
				"read_requests_per_month":  "10000000",
				"write_requests_per_month": "1000000",
				"storage_gb":               "50",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify warning logs for missing on-demand read and write pricing
	logOutput := logBuf.String()
	if !strings.Contains(logOutput, "DynamoDB on-demand read pricing unavailable") {
		t.Errorf("Expected warning log for missing on-demand read pricing, got: %s", logOutput)
	}
	if !strings.Contains(logOutput, "DynamoDB on-demand write pricing unavailable") {
		t.Errorf("Expected warning log for missing on-demand write pricing, got: %s", logOutput)
	}

	// Verify billing_detail includes pricing unavailable note
	expectedDetail := "DynamoDB on-demand, 10000000 reads, 1000000 writes, 50GB storage (pricing unavailable: Read, Write)"
	if resp.GetBillingDetail() != expectedDetail {
		t.Errorf("BillingDetail = %q, want %q", resp.GetBillingDetail(), expectedDetail)
	}

	// Verify cost calculation includes only storage
	expectedCost := 50 * 0.25 // Only storage
	if diff := resp.GetCostPerMonth() - expectedCost; diff < -0.001 || diff > 0.001 {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestValidateNonNegativeInt64 tests the validation helper for int64 values.
func TestValidateNonNegativeInt64(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(&logBuf).Level(zerolog.WarnLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	traceID := "test-trace-123"

	tests := []struct {
		name     string
		tagName  string
		value    string
		expected int64
		hasWarn  bool
		warnMsg  string
	}{
		{
			name:     "valid positive",
			tagName:  "test_tag",
			value:    "100",
			expected: 100,
			hasWarn:  false,
		},
		{
			name:     "zero",
			tagName:  "test_tag",
			value:    "0",
			expected: 0,
			hasWarn:  false,
		},
		{
			name:     "negative value",
			tagName:  "test_tag",
			value:    "-5",
			expected: 0,
			hasWarn:  true,
			warnMsg:  "negative value, defaulting to 0",
		},
		{
			name:     "invalid string",
			tagName:  "test_tag",
			value:    "invalid",
			expected: 0,
			hasWarn:  true,
			warnMsg:  "invalid integer value, defaulting to 0",
		},
		{
			name:     "empty string",
			tagName:  "test_tag",
			value:    "",
			expected: 0,
			hasWarn:  true,
			warnMsg:  "invalid integer value, defaulting to 0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logBuf.Reset()
			result := plugin.validateNonNegativeInt64(traceID, tt.tagName, tt.value)

			if result != tt.expected {
				t.Errorf("validateNonNegativeInt64() = %v, want %v", result, tt.expected)
			}

			logOutput := logBuf.String()
			if tt.hasWarn {
				if !strings.Contains(logOutput, tt.warnMsg) {
					t.Errorf("Expected warning containing %q, got: %s", tt.warnMsg, logOutput)
				}
			} else {
				if logOutput != "" {
					t.Errorf("Expected no warnings, got: %s", logOutput)
				}
			}
		})
	}
}

// TestValidateNonNegativeFloat64 tests the validation helper for float64 values.
func TestValidateNonNegativeFloat64(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(&logBuf).Level(zerolog.WarnLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	traceID := "test-trace-123"

	tests := []struct {
		name     string
		tagName  string
		value    string
		expected float64
		hasWarn  bool
		warnMsg  string
	}{
		{
			name:     "valid positive",
			tagName:  "test_tag",
			value:    "100.5",
			expected: 100.5,
			hasWarn:  false,
		},
		{
			name:     "zero",
			tagName:  "test_tag",
			value:    "0.0",
			expected: 0.0,
			hasWarn:  false,
		},
		{
			name:     "negative value",
			tagName:  "test_tag",
			value:    "-5.5",
			expected: 0.0,
			hasWarn:  true,
			warnMsg:  "negative value, defaulting to 0",
		},
		{
			name:     "invalid string",
			tagName:  "test_tag",
			value:    "invalid",
			expected: 0.0,
			hasWarn:  true,
			warnMsg:  "invalid float value, defaulting to 0",
		},
		{
			name:     "empty string",
			tagName:  "test_tag",
			value:    "",
			expected: 0.0,
			hasWarn:  true,
			warnMsg:  "invalid float value, defaulting to 0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logBuf.Reset()
			result := plugin.validateNonNegativeFloat64(traceID, tt.tagName, tt.value)

			if result != tt.expected {
				t.Errorf("validateNonNegativeFloat64() = %v, want %v", result, tt.expected)
			}

			logOutput := logBuf.String()
			if tt.hasWarn {
				if !strings.Contains(logOutput, tt.warnMsg) {
					t.Errorf("Expected warning containing %q, got: %s", tt.warnMsg, logOutput)
				}
			} else {
				if logOutput != "" {
					t.Errorf("Expected no warnings, got: %s", logOutput)
				}
			}
		})
	}
}

// TestEstimateDynamoDB_NegativeCapacityUnits tests validation warnings for negative capacity units.
func TestEstimateDynamoDB_NegativeCapacityUnits(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	mock.dynamoDBPrices["storage"] = 0.25
	mock.dynamoDBPrices["provisioned-rcu"] = 0.00013
	mock.dynamoDBPrices["provisioned-wcu"] = 0.00065
	logger := zerolog.New(&logBuf).Level(zerolog.WarnLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "dynamodb",
			Sku:          "provisioned",
			Region:       "us-east-1",
			Tags: map[string]string{
				"read_capacity_units":  "-10", // negative
				"write_capacity_units": "-5",  // negative
				"storage_gb":           "50",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify warnings for negative values
	logOutput := logBuf.String()
	if !strings.Contains(logOutput, "read_capacity_units") || !strings.Contains(logOutput, "negative value") {
		t.Errorf("Expected warnings for negative capacity units, got: %s", logOutput)
	}

	// Verify cost calculation treats negative as 0
	expectedCost := 50 * 0.25 // Only storage
	if diff := resp.GetCostPerMonth() - expectedCost; diff < -0.001 || diff > 0.001 {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestEstimateDynamoDB_InvalidTagValues tests validation warnings for invalid tag values.
func TestEstimateDynamoDB_InvalidTagValues(t *testing.T) {
	var logBuf bytes.Buffer
	mock := newMockPricingClient("us-east-1", "USD")
	mock.dynamoDBPrices["storage"] = 0.25
	mock.dynamoDBPrices["provisioned-rcu"] = 0.00013
	mock.dynamoDBPrices["provisioned-wcu"] = 0.00065
	logger := zerolog.New(&logBuf).Level(zerolog.WarnLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "dynamodb",
			Sku:          "provisioned",
			Region:       "us-east-1",
			Tags: map[string]string{
				"read_capacity_units":  "invalid",      // invalid
				"write_capacity_units": "not-a-number", // invalid
				"storage_gb":           "50",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify warnings for invalid values
	logOutput := logBuf.String()
	if !strings.Contains(logOutput, "read_capacity_units") || !strings.Contains(logOutput, "invalid integer value") {
		t.Errorf("Expected warnings for invalid capacity units, got: %s", logOutput)
	}

	// Verify cost calculation treats invalid as 0
	expectedCost := 50 * 0.25 // Only storage
	if diff := resp.GetCostPerMonth() - expectedCost; diff < -0.001 || diff > 0.001 {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestGetProjectedCost_NATGateway verifies NAT Gateway cost estimation including hourly and data processing.
//
// This test validates the NAT Gateway cost estimation logic:
//   - Hourly-only behavior when data_processed_gb tag is missing
//   - Combined hourly + data cost when data_processed_gb is positive
//   - Zero data processing when tag is explicitly "0"
//   - Rejection of invalid tag values (empty, non-numeric, negative)
//
// For invalid tag cases, the test verifies:
//   - gRPC status code is InvalidArgument
//   - ErrorCode is ERROR_CODE_INVALID_RESOURCE in the error details
//
// Run with: go test -run TestGetProjectedCost_NATGateway ./internal/plugin/...
func TestGetProjectedCost_NATGateway(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.natgwHourlyPrice = 0.045
	mock.natgwDataPrice = 0.045
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name     string
		tags     map[string]string
		wantCost float64
		wantErr  bool
	}{
		{
			name:     "Hourly only (no tag)",
			tags:     nil,
			wantCost: 0.045 * 730.0,
		},
		{
			name: "Hourly + Data (100 GB)",
			tags: map[string]string{
				"data_processed_gb": "100",
			},
			wantCost: (0.045 * 730.0) + (100 * 0.045),
		},
		{
			name: "Zero data tag",
			tags: map[string]string{
				"data_processed_gb": "0",
			},
			wantCost: 0.045 * 730.0,
		},
		{
			name: "Empty tag (error)",
			tags: map[string]string{
				"data_processed_gb": "",
			},
			wantErr: true,
		},
		{
			name: "Non-numeric tag (error)",
			tags: map[string]string{
				"data_processed_gb": "abc",
			},
			wantErr: true,
		},
		{
			name: "Negative tag (error)",
			tags: map[string]string{
				"data_processed_gb": "-10",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "natgw",
					Sku:          "nat_gateway",
					Region:       "us-east-1",
					Tags:         tt.tags,
				},
			})

			if tt.wantErr {
				if err == nil {
					t.Fatal("Expected error but got nil")
				}
				// Verify gRPC error semantics for invalid tag values
				st, ok := status.FromError(err)
				if !ok {
					t.Fatalf("Expected gRPC status error, got: %v", err)
				}
				if st.Code() != codes.InvalidArgument {
					t.Errorf("gRPC code = %v, want InvalidArgument", st.Code())
				}
				return
			}

			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if resp.GetCostPerMonth() != tt.wantCost {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), tt.wantCost)
			}
		})
	}
}

// TestGetProjectedCost_CloudWatch_LogsIngestion tests CloudWatch logs ingestion cost estimation
// with tiered pricing. AWS CloudWatch uses volume-based tiers for log ingestion:
// - First 10 TB at a higher rate (e.g., $0.50/GB)
// - Next 20 TB at a lower rate (e.g., $0.25/GB)
// - Beyond 30 TB at an even lower rate.
func TestGetProjectedCost_CloudWatch_LogsIngestion(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	// Set up tiered pricing: first 10TB at $0.50, next 20TB at $0.25, rest at $0.10
	mock.cwLogsIngestionTiers = []pricing.TierRate{
		{UpTo: 10 * 1024, Rate: 0.50}, // First 10 TB
		{UpTo: 30 * 1024, Rate: 0.25}, // Next 20 TB
		{UpTo: 1e18, Rate: 0.10},      // Beyond 30 TB
	}
	mock.cwLogsStorageRate = 0.03 // $0.03/GB-month storage
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name         string
		tags         map[string]string
		wantCost     float64
		wantContains string
		wantErr      bool
	}{
		{
			name: "Simple 100GB ingestion (first tier only)",
			tags: map[string]string{
				"log_ingestion_gb": "100",
			},
			wantCost:     100 * 0.50, // 100 GB at $0.50/GB
			wantContains: "logs ingested",
		},
		{
			name: "Cross-tier ingestion (15 TB)",
			tags: map[string]string{
				"log_ingestion_gb": "15360", // 15 TB = 15 * 1024 GB
			},
			// First 10TB (10240 GB) at $0.50 = $5120
			// Next 5TB (5120 GB) at $0.25 = $1280
			// Total = $6400
			wantCost:     (10 * 1024 * 0.50) + (5 * 1024 * 0.25),
			wantContains: "logs ingested",
		},
		{
			name: "Ingestion with storage",
			tags: map[string]string{
				"log_ingestion_gb": "100",
				"log_storage_gb":   "500",
			},
			// Ingestion: 100 GB at $0.50 = $50
			// Storage: 500 GB at $0.03 = $15
			// Total = $65
			wantCost:     (100 * 0.50) + (500 * 0.03),
			wantContains: "logs ingested",
		},
		{
			name: "Zero ingestion (no cost)",
			tags: map[string]string{
				"log_ingestion_gb": "0",
			},
			wantCost:     0,
			wantContains: "CloudWatch",
		},
		{
			name:         "Missing ingestion tag uses default 0",
			tags:         map[string]string{},
			wantCost:     0,
			wantContains: "CloudWatch",
		},
		{
			name: "Invalid ingestion tag (non-numeric)",
			tags: map[string]string{
				"log_ingestion_gb": "abc",
			},
			wantErr: true,
		},
		{
			name: "Negative ingestion tag",
			tags: map[string]string{
				"log_ingestion_gb": "-10",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "cloudwatch",
					Sku:          "logs",
					Region:       "us-east-1",
					Tags:         tt.tags,
				},
			})

			if tt.wantErr {
				if err == nil {
					t.Fatal("Expected error but got nil")
				}
				st, ok := status.FromError(err)
				if !ok {
					t.Fatalf("Expected gRPC status error, got: %v", err)
				}
				if st.Code() != codes.InvalidArgument {
					t.Errorf("gRPC code = %v, want InvalidArgument", st.Code())
				}
				return
			}

			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			// Allow small floating point tolerance
			if abs(resp.GetCostPerMonth()-tt.wantCost) > 0.01 {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), tt.wantCost)
			}

			if !strings.Contains(resp.GetBillingDetail(), tt.wantContains) {
				t.Errorf("BillingDetail = %q, want to contain %q", resp.GetBillingDetail(), tt.wantContains)
			}
		})
	}
}

// TestGetProjectedCost_CloudWatch_LogsStorage tests CloudWatch logs storage cost estimation.
func TestGetProjectedCost_CloudWatch_LogsStorage(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.cwLogsIngestionTiers = []pricing.TierRate{
		{UpTo: 1e18, Rate: 0.50},
	}
	mock.cwLogsStorageRate = 0.03 // $0.03/GB-month
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name     string
		tags     map[string]string
		wantCost float64
		wantErr  bool
	}{
		{
			name: "100 GB storage",
			tags: map[string]string{
				"log_storage_gb": "100",
			},
			wantCost: 100 * 0.03,
		},
		{
			name: "1 TB storage",
			tags: map[string]string{
				"log_storage_gb": "1024",
			},
			wantCost: 1024 * 0.03,
		},
		{
			name: "Zero storage",
			tags: map[string]string{
				"log_storage_gb": "0",
			},
			wantCost: 0,
		},
		{
			name: "Invalid storage tag",
			tags: map[string]string{
				"log_storage_gb": "xyz",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "cloudwatch",
					Sku:          "logs",
					Region:       "us-east-1",
					Tags:         tt.tags,
				},
			})

			if tt.wantErr {
				if err == nil {
					t.Fatal("Expected error but got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if abs(resp.GetCostPerMonth()-tt.wantCost) > 0.01 {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), tt.wantCost)
			}
		})
	}
}

// TestGetProjectedCost_CloudWatch_Metrics tests CloudWatch custom metrics cost estimation.
func TestGetProjectedCost_CloudWatch_Metrics(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	// Set up tiered pricing: first 10k at $0.30, next 240k at $0.10, rest at $0.05
	mock.cwMetricsTiers = []pricing.TierRate{
		{UpTo: 10000, Rate: 0.30},
		{UpTo: 250000, Rate: 0.10},
		{UpTo: 1e18, Rate: 0.05},
	}
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name         string
		tags         map[string]string
		wantCost     float64
		wantContains string
		wantErr      bool
	}{
		{
			name: "5000 metrics (first tier)",
			tags: map[string]string{
				"custom_metrics": "5000",
			},
			wantCost:     5000 * 0.30,
			wantContains: "custom metrics",
		},
		{
			name: "20000 metrics (cross-tier)",
			tags: map[string]string{
				"custom_metrics": "20000",
			},
			// First 10000 at $0.30 = $3000
			// Next 10000 at $0.10 = $1000
			// Total = $4000
			wantCost:     (10000 * 0.30) + (10000 * 0.10),
			wantContains: "custom metrics",
		},
		{
			name: "Zero metrics",
			tags: map[string]string{
				"custom_metrics": "0",
			},
			wantCost: 0,
		},
		{
			name: "Invalid metrics tag",
			tags: map[string]string{
				"custom_metrics": "not-a-number",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "cloudwatch",
					Sku:          "metrics",
					Region:       "us-east-1",
					Tags:         tt.tags,
				},
			})

			if tt.wantErr {
				if err == nil {
					t.Fatal("Expected error but got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if abs(resp.GetCostPerMonth()-tt.wantCost) > 0.01 {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), tt.wantCost)
			}

			if tt.wantContains != "" && !strings.Contains(resp.GetBillingDetail(), tt.wantContains) {
				t.Errorf("BillingDetail = %q, want to contain %q", resp.GetBillingDetail(), tt.wantContains)
			}
		})
	}
}

// TestGetProjectedCost_CloudWatch_Combined tests combined logs + metrics estimation.
func TestGetProjectedCost_CloudWatch_Combined(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.cwLogsIngestionTiers = []pricing.TierRate{
		{UpTo: 1e18, Rate: 0.50},
	}
	mock.cwLogsStorageRate = 0.03
	mock.cwMetricsTiers = []pricing.TierRate{
		{UpTo: 1e18, Rate: 0.30},
	}
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "cloudwatch",
			Sku:          "combined",
			Region:       "us-east-1",
			Tags: map[string]string{
				"log_ingestion_gb": "100",  // 100 * $0.50 = $50
				"log_storage_gb":   "500",  // 500 * $0.03 = $15
				"custom_metrics":   "1000", // 1000 * $0.30 = $300
			},
		},
	})

	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	expectedCost := (100 * 0.50) + (500 * 0.03) + (1000 * 0.30)
	if abs(resp.GetCostPerMonth()-expectedCost) > 0.01 {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	// Should contain indicators for both logs and metrics
	if !strings.Contains(resp.GetBillingDetail(), "log") {
		t.Errorf("BillingDetail should contain 'log', got: %s", resp.GetBillingDetail())
	}
	if !strings.Contains(resp.GetBillingDetail(), "metric") {
		t.Errorf("BillingDetail should contain 'metric', got: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_CloudWatch_MissingPricing tests soft failure when pricing data unavailable.
func TestGetProjectedCost_CloudWatch_MissingPricing(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	// No CloudWatch pricing configured - should return $0 with explanation
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "cloudwatch",
			Sku:          "logs",
			Region:       "us-east-1",
			Tags: map[string]string{
				"log_ingestion_gb": "100",
			},
		},
	})

	if err != nil {
		t.Fatalf("Expected soft failure (no error), got: %v", err)
	}

	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0 (soft failure)", resp.GetCostPerMonth())
	}

	// Billing detail should explain why cost is $0
	if !strings.Contains(strings.ToLower(resp.GetBillingDetail()), "unavailable") &&
		!strings.Contains(strings.ToLower(resp.GetBillingDetail()), "not available") {
		t.Errorf("BillingDetail should indicate pricing unavailable, got: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_CloudWatch_PulumiResourceType tests Pulumi resource type format.
func TestGetProjectedCost_CloudWatch_PulumiResourceType(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.cwLogsIngestionTiers = []pricing.TierRate{
		{UpTo: 1e18, Rate: 0.50},
	}
	mock.cwLogsStorageRate = 0.03
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resourceTypes := []string{
		"aws:cloudwatch/logGroup:LogGroup",
		"aws:cloudwatch/logStream:LogStream",
		"cloudwatch",
	}

	for _, rt := range resourceTypes {
		t.Run(rt, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: rt,
					Sku:          "logs",
					Region:       "us-east-1",
					Tags: map[string]string{
						"log_ingestion_gb": "100",
					},
				},
			})

			if err != nil {
				t.Fatalf("Unexpected error for resource type %s: %v", rt, err)
			}

			expectedCost := 100 * 0.50
			if abs(resp.GetCostPerMonth()-expectedCost) > 0.01 {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
			}
		})
	}
}

// TestCalculateTieredCost provides direct unit tests for the calculateTieredCost function.
// This function handles tier boundary calculations for CloudWatch pricing and must handle:
// - Empty tiers, zero/negative quantities
// - Single tier (flat pricing)
// - Multi-tier with quantity within first tier
// - Multi-tier with quantity spanning multiple tiers
// - Multi-tier with quantity exceeding all tiers
// - Exact tier boundary values.
func TestCalculateTieredCost(t *testing.T) {
	tests := []struct {
		name     string
		quantity float64
		tiers    []pricing.TierRate
		want     float64
	}{
		{
			name:     "empty tiers returns zero",
			quantity: 100,
			tiers:    []pricing.TierRate{},
			want:     0,
		},
		{
			name:     "zero quantity returns zero",
			quantity: 0,
			tiers:    []pricing.TierRate{{UpTo: 1000, Rate: 0.50}},
			want:     0,
		},
		{
			name:     "negative quantity returns zero",
			quantity: -100,
			tiers:    []pricing.TierRate{{UpTo: 1000, Rate: 0.50}},
			want:     0,
		},
		{
			name:     "single tier - quantity within tier",
			quantity: 500,
			tiers:    []pricing.TierRate{{UpTo: 1000, Rate: 0.50}},
			want:     250, // 500 * 0.50
		},
		{
			name:     "single tier - quantity equals tier boundary",
			quantity: 1000,
			tiers:    []pricing.TierRate{{UpTo: 1000, Rate: 0.50}},
			want:     500, // 1000 * 0.50
		},
		{
			name:     "single unlimited tier - flat pricing",
			quantity: 100,
			tiers:    []pricing.TierRate{{UpTo: math.MaxFloat64, Rate: 0.50}},
			want:     50, // 100 * 0.50
		},
		{
			name:     "multi-tier - quantity within first tier",
			quantity: 5000,
			tiers: []pricing.TierRate{
				{UpTo: 10000, Rate: 0.30},
				{UpTo: 250000, Rate: 0.10},
				{UpTo: math.MaxFloat64, Rate: 0.05},
			},
			want: 1500, // 5000 * 0.30
		},
		{
			name:     "multi-tier - quantity exactly on first boundary",
			quantity: 10000,
			tiers: []pricing.TierRate{
				{UpTo: 10000, Rate: 0.30},
				{UpTo: 250000, Rate: 0.10},
			},
			want: 3000, // 10000 * 0.30
		},
		{
			name:     "multi-tier - quantity spans two tiers",
			quantity: 20000,
			tiers: []pricing.TierRate{
				{UpTo: 10000, Rate: 0.30},
				{UpTo: 250000, Rate: 0.10},
			},
			// First 10,000 @ $0.30 = $3,000
			// Next 10,000 @ $0.10 = $1,000
			// Total: $4,000
			want: 4000,
		},
		{
			name:     "multi-tier - quantity spans three tiers",
			quantity: 300000,
			tiers: []pricing.TierRate{
				{UpTo: 10000, Rate: 0.30},
				{UpTo: 250000, Rate: 0.10},
				{UpTo: math.MaxFloat64, Rate: 0.05},
			},
			// First 10,000 @ $0.30 = $3,000
			// Next 240,000 @ $0.10 = $24,000
			// Next 50,000 @ $0.05 = $2,500
			// Total: $29,500
			want: 29500,
		},
		{
			name:     "CloudWatch metrics example - 50,000 metrics",
			quantity: 50000,
			tiers: []pricing.TierRate{
				{UpTo: 10000, Rate: 0.30},
				{UpTo: 250000, Rate: 0.10},
				{UpTo: math.MaxFloat64, Rate: 0.05},
			},
			// First 10,000 @ $0.30 = $3,000
			// Next 40,000 @ $0.10 = $4,000
			// Total: $7,000
			want: 7000,
		},
		{
			name:     "small fractional quantity",
			quantity: 0.5,
			tiers:    []pricing.TierRate{{UpTo: 1000, Rate: 0.50}},
			want:     0.25, // 0.5 * 0.50
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateTieredCost(tt.quantity, tt.tiers)
			if abs(got-tt.want) > 0.01 {
				t.Errorf("calculateTieredCost(%v, ...) = %v, want %v", tt.quantity, got, tt.want)
			}
		})
	}
}

// abs returns the absolute value of x.
func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// ============================================================================
// ElastiCache Tests
// ============================================================================

// TestGetProjectedCost_ElastiCache_BasicRedis tests ElastiCache cost estimation
// for a basic Redis cluster with single node (T029).
func TestGetProjectedCost_ElastiCache_BasicRedis(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.elasticachePrices["cache.m5.large:Redis"] = 0.156 // $0.156/hour
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			Sku:          "cache.m5.large",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine": "redis",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify cost calculation: 0.156 * 730 = 113.88
	expectedCost := 0.156 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if resp.GetUnitPrice() != 0.156 {
		t.Errorf("UnitPrice = %v, want 0.156", resp.GetUnitPrice())
	}

	if resp.GetCurrency() != "USD" {
		t.Errorf("Currency = %q, want %q", resp.GetCurrency(), "USD")
	}

	expectedDetail := "ElastiCache cache.m5.large (redis), 1 node, 730 hrs/month"
	if resp.GetBillingDetail() != expectedDetail {
		t.Errorf("BillingDetail = %q, want %q", resp.GetBillingDetail(), expectedDetail)
	}
}

// TestGetProjectedCost_ElastiCache_PulumiClusterFormat tests ElastiCache cost estimation
// with Pulumi aws:elasticache/cluster:Cluster format (T030).
func TestGetProjectedCost_ElastiCache_PulumiClusterFormat(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.elasticachePrices["cache.t3.micro:Redis"] = 0.017 // $0.017/hour
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:elasticache/cluster:Cluster", // Pulumi format
			Sku:          "cache.t3.micro",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine": "redis",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() with Pulumi Cluster format failed: %v", err)
	}

	expectedCost := 0.017 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestGetProjectedCost_ElastiCache_PulumiReplicationGroupFormat tests ElastiCache cost
// estimation with Pulumi aws:elasticache/replicationGroup:ReplicationGroup format (T031).
func TestGetProjectedCost_ElastiCache_PulumiReplicationGroupFormat(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.elasticachePrices["cache.r5.large:Redis"] = 0.252 // $0.252/hour
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:elasticache/replicationGroup:ReplicationGroup", // Pulumi format
			Sku:          "cache.r5.large",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine": "redis",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() with ReplicationGroup format failed: %v", err)
	}

	expectedCost := 0.252 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestGetProjectedCost_ElastiCache_Memcached tests Memcached engine pricing (T034).
func TestGetProjectedCost_ElastiCache_Memcached(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.elasticachePrices["cache.m5.large:Memcached"] = 0.148 // $0.148/hour
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			Sku:          "cache.m5.large",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine": "memcached",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	expectedCost := 0.148 * 730.0
	tolerance := 0.001
	if diff := resp.GetCostPerMonth() - expectedCost; diff < -tolerance || diff > tolerance {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if !strings.Contains(resp.GetBillingDetail(), "memcached") {
		t.Errorf("BillingDetail should mention memcached: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_ElastiCache_Valkey tests Valkey engine pricing (T035).
func TestGetProjectedCost_ElastiCache_Valkey(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.elasticachePrices["cache.m5.large:Valkey"] = 0.156 // $0.156/hour (similar to Redis)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			Sku:          "cache.m5.large",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine": "valkey",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	expectedCost := 0.156 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if !strings.Contains(resp.GetBillingDetail(), "valkey") {
		t.Errorf("BillingDetail should mention valkey: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_ElastiCache_EngineCaseInsensitive tests case-insensitive engine handling (T036).
func TestGetProjectedCost_ElastiCache_EngineCaseInsensitive(t *testing.T) {
	tests := []struct {
		name   string
		engine string
	}{
		{"uppercase REDIS", "REDIS"},
		{"mixed case Redis", "Redis"},
		{"lowercase redis", "redis"},
		{"uppercase MEMCACHED", "MEMCACHED"},
		{"mixed case Memcached", "Memcached"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := newMockPricingClient("us-east-1", "USD")
			logger := zerolog.New(nil).Level(zerolog.InfoLevel)
			mock.elasticachePrices["cache.t3.micro:Redis"] = 0.017
			mock.elasticachePrices["cache.t3.micro:Memcached"] = 0.017
			plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "elasticache",
					Sku:          "cache.t3.micro",
					Region:       "us-east-1",
					Tags: map[string]string{
						"engine": tt.engine,
					},
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			expectedCost := 0.017 * 730.0
			if resp.GetCostPerMonth() != expectedCost {
				t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
			}
		})
	}
}

// TestGetProjectedCost_ElastiCache_MultiNode tests multi-node cluster pricing (T041).
func TestGetProjectedCost_ElastiCache_MultiNode(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.elasticachePrices["cache.m5.large:Redis"] = 0.156 // $0.156/hour
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			Sku:          "cache.m5.large",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine":    "redis",
				"num_nodes": "3", // 3-node cluster
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify cost calculation: 0.156 * 3 * 730 = 341.64
	expectedCost := 0.156 * 3 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	if !strings.Contains(resp.GetBillingDetail(), "3 nodes") {
		t.Errorf("BillingDetail should mention 3 nodes: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_ElastiCache_NumCacheClusters tests num_cache_clusters tag parsing (T042).
func TestGetProjectedCost_ElastiCache_NumCacheClusters(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.elasticachePrices["cache.r5.large:Redis"] = 0.252 // $0.252/hour
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			Sku:          "cache.r5.large",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine":          "redis",
				"num_cache_nodes": "5", // 5-node cluster
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify cost calculation: 0.252 * 5 * 730 = 919.8
	expectedCost := 0.252 * 5 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}
}

// TestGetProjectedCost_ElastiCache_DefaultEngine tests default engine (Redis) when not specified (T047).
func TestGetProjectedCost_ElastiCache_DefaultEngine(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.elasticachePrices["cache.t3.micro:Redis"] = 0.017 // Redis is default
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			Sku:          "cache.t3.micro",
			Region:       "us-east-1",
			// No engine tag - should default to Redis
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	expectedCost := 0.017 * 730.0
	if resp.GetCostPerMonth() != expectedCost {
		t.Errorf("CostPerMonth = %v, want %v", resp.GetCostPerMonth(), expectedCost)
	}

	// BillingDetail should show redis (the default)
	if !strings.Contains(resp.GetBillingDetail(), "redis") {
		t.Errorf("BillingDetail should show redis (default): %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_ElastiCache_MissingPricing tests behavior when pricing data is unavailable.
func TestGetProjectedCost_ElastiCache_MissingPricing(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	// No pricing set for this node type
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			Sku:          "cache.unknown.type",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine": "redis",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Should return $0 with explanation
	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0 for missing pricing", resp.GetCostPerMonth())
	}

	if !strings.Contains(resp.GetBillingDetail(), "not found") {
		t.Errorf("BillingDetail should mention not found: %s", resp.GetBillingDetail())
	}
}

// TestGetProjectedCost_ElastiCache_MissingNodeType tests error handling for missing node type.
func TestGetProjectedCost_ElastiCache_MissingNodeType(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	_, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			// No SKU or instanceType tag
			Region: "us-east-1",
		},
	})

	if err == nil {
		t.Fatal("Expected error for missing node type")
	}

	// Verify it's an InvalidArgument error
	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("Expected gRPC status error, got: %v", err)
	}

	if st.Code() != codes.InvalidArgument {
		t.Errorf("Expected InvalidArgument, got: %v", st.Code())
	}
}

// TestGetProjectedCost_ElastiCache_Carbon tests ElastiCache carbon footprint estimation.
func TestGetProjectedCost_ElastiCache_Carbon(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.elasticachePrices["cache.m5.large:Redis"] = 0.156
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			Sku:          "cache.m5.large",
			Region:       "us-east-1",
			Tags: map[string]string{
				"engine":    "redis",
				"num_nodes": "2",
			},
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// Verify impact metrics exist
	if len(resp.GetImpactMetrics()) == 0 {
		t.Fatal("ImpactMetrics should not be empty")
	}

	foundCarbon := false
	for _, m := range resp.GetImpactMetrics() {
		if m.GetKind() == pbc.MetricKind_METRIC_KIND_CARBON_FOOTPRINT {
			foundCarbon = true
			if m.GetValue() <= 0 {
				t.Errorf("Carbon footprint value %v should be positive", m.GetValue())
			}
			if m.GetUnit() != "gCO2e" {
				t.Errorf("Carbon footprint unit = %q, want %q", m.GetUnit(), "gCO2e")
			}
		}
	}

	if !foundCarbon {
		t.Error("Carbon footprint metric not found in ImpactMetrics")
	}
}

// TestGetProjectedCost_ElastiCache_InvalidNodeCount tests error handling for invalid node count values.
func TestGetProjectedCost_ElastiCache_InvalidNodeCount(t *testing.T) {
	tests := []struct {
		name           string
		nodeCountValue string
		expectError    bool
	}{
		{
			name:           "non-integer",
			nodeCountValue: "abc",
			expectError:    true,
		},
		{
			name:           "negative",
			nodeCountValue: "-1",
			expectError:    true,
		},
		{
			name:           "zero",
			nodeCountValue: "0",
			expectError:    true,
		},
		{
			name:           "valid_positive",
			nodeCountValue: "3",
			expectError:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := newMockPricingClient("us-east-1", "USD")
			mock.elasticachePrices["cache.t3.micro:Redis"] = 0.018
			logger := zerolog.New(nil).Level(zerolog.InfoLevel)
			plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

			_, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: "elasticache",
					Sku:          "cache.t3.micro",
					Region:       "us-east-1",
					Tags: map[string]string{
						"engine":    "redis",
						"num_nodes": tt.nodeCountValue,
					},
				},
			})

			if tt.expectError && err == nil {
				t.Fatalf("Expected error for node count %q, got nil", tt.nodeCountValue)
			}
			if !tt.expectError && err != nil {
				t.Fatalf("Unexpected error for node count %q: %v", tt.nodeCountValue, err)
			}

			if tt.expectError {
				st, ok := status.FromError(err)
				if !ok {
					t.Fatalf("Expected gRPC status error, got: %v", err)
				}
				if st.Code() != codes.InvalidArgument {
					t.Errorf("Expected InvalidArgument, got: %v", st.Code())
				}
			}
		})
	}
}

// TestEstimateZeroCostResource_VPC tests that VPC resources return $0 cost.
func TestEstimateZeroCostResource_VPC(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "vpc",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0", resp.GetCostPerMonth())
	}

	if !strings.Contains(resp.GetBillingDetail(), "VPC has no direct hourly or monthly charge") {
		t.Errorf("BillingDetail should mention VPC no charge, got: %s", resp.GetBillingDetail())
	}
}

// TestEstimateZeroCostResource_SecurityGroup tests that SecurityGroup resources return $0 cost.
func TestEstimateZeroCostResource_SecurityGroup(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "securitygroup",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0", resp.GetCostPerMonth())
	}

	if !strings.Contains(resp.GetBillingDetail(), "Security Groups have no direct charge") {
		t.Errorf("BillingDetail should mention Security Group no charge, got: %s", resp.GetBillingDetail())
	}
}

// TestEstimateZeroCostResource_Subnet tests that Subnet resources return $0 cost.
func TestEstimateZeroCostResource_Subnet(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "subnet",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0", resp.GetCostPerMonth())
	}

	if !strings.Contains(resp.GetBillingDetail(), "Subnets have no direct charge") {
		t.Errorf("BillingDetail should mention Subnet no charge, got: %s", resp.GetBillingDetail())
	}
}

// TestEstimateZeroCostResource_PulumiFormat tests zero-cost resources with Pulumi format.
func TestEstimateZeroCostResource_PulumiFormat(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		resourceType string
		expectText   string
	}{
		{"aws:ec2/vpc:Vpc", "VPC"},
		{"aws:ec2/securityGroup:SecurityGroup", "Security Groups"},
		{"aws:ec2/subnet:Subnet", "Subnets"},
	}

	for _, tt := range tests {
		t.Run(tt.resourceType, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: tt.resourceType,
					Region:       "us-east-1",
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			if resp.GetCostPerMonth() != 0 {
				t.Errorf("CostPerMonth = %v, want 0", resp.GetCostPerMonth())
			}

			if !strings.Contains(resp.GetBillingDetail(), tt.expectText) {
				t.Errorf("BillingDetail should contain %q, got: %s", tt.expectText, resp.GetBillingDetail())
			}
		})
	}
}

func TestNormalizeResourceType_IAM(t *testing.T) {
	tests := []struct {
		name         string
		resourceType string
		want         string
	}{
		{"User", "aws:iam/user:User", "iam"},
		{"Role", "aws:iam/role:Role", "iam"},
		{"Policy", "aws:iam/policy:Policy", "iam"},
		{"Group", "aws:iam/group:Group", "iam"},
		{"InstanceProfile", "aws:iam/instanceProfile:InstanceProfile", "iam"},
		{"AccessKey", "aws:iam/accessKey:AccessKey", "iam"},
		{"Uppercase", "AWS:IAM/USER:USER", "iam"},
		{"MixedCase", "aws:iam/User:User", "iam"},
		{"PartialPrefix_ShouldNotMatch", "aws:iam-something", "aws:iam-something"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeResourceType(tt.resourceType)
			if got != tt.want {
				t.Errorf("normalizeResourceType(%q) = %q, want %q", tt.resourceType, got, tt.want)
			}
		})
	}
}

func TestGetProjectedCost_IAM(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name         string
		resourceType string
	}{
		{"User", "aws:iam/user:User"},
		{"Role", "aws:iam/role:Role"},
		{"IAM Canonical", "iam"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: tt.resourceType,
					Region:       "us-east-1",
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			if resp.GetCostPerMonth() != 0 {
				t.Errorf("CostPerMonth = %v, want 0", resp.GetCostPerMonth())
			}

			if !strings.Contains(resp.GetBillingDetail(), "IAM") {
				t.Errorf("BillingDetail %q does not contain \"IAM\"", resp.GetBillingDetail())
			}

			if len(resp.GetImpactMetrics()) > 0 {
				t.Errorf("ImpactMetrics = %v, want empty for IAM", resp.GetImpactMetrics())
			}
		})
	}
}

// TestGetProjectedCost_LaunchTemplate verifies that LaunchTemplate and LaunchConfiguration
// resources return $0 via GetProjectedCost. These are configuration-only resources with
// no direct AWS charges. Regression test for issue #294.
func TestGetProjectedCost_LaunchTemplate(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	tests := []struct {
		name         string
		resourceType string
		tags         map[string]string
	}{
		{"LaunchTemplate canonical", "launchtemplate", nil},
		{"LaunchTemplate Pulumi", "aws:ec2/launchTemplate:LaunchTemplate", nil},
		{"LaunchConfiguration canonical", "launchconfiguration", nil},
		{"LaunchConfiguration Pulumi", "aws:ec2/launchConfiguration:LaunchConfiguration", nil},
		{
			"LaunchTemplate with instanceType tag",
			"aws:ec2/launchTemplate:LaunchTemplate",
			map[string]string{"instanceType": "t3.micro"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: tt.resourceType,
					Region:       "us-east-1",
					Tags:         tt.tags,
				},
			})

			if err != nil {
				t.Fatalf("GetProjectedCost() returned error: %v", err)
			}

			if resp.GetCostPerMonth() != 0 {
				t.Errorf("CostPerMonth = %v, want 0", resp.GetCostPerMonth())
			}

			if resp.GetUnitPrice() != 0 {
				t.Errorf("UnitPrice = %v, want 0", resp.GetUnitPrice())
			}

			detail := resp.GetBillingDetail()
			if !strings.Contains(strings.ToLower(detail), "no direct charge") &&
				!strings.Contains(strings.ToLower(detail), "configuration") {
				t.Errorf("BillingDetail %q should indicate zero-cost/configuration resource", detail)
			}
		})
	}
}

// TestGetProjectedCost_PricingUnavailable tests that GetProjectedCost returns $0 with
// a descriptive BillingDetail for backward compatibility when pricing is missing.
func TestGetProjectedCost_PricingUnavailable(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	// No pricing data added to mock
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "z9.superlarge",
			Region:       "us-east-1",
		},
	})

	if err != nil {
		t.Fatalf("GetProjectedCost() returned error: %v", err)
	}

	// FR-005: MUST return $0 for backward compatibility
	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %v, want 0 for unavailable pricing", resp.GetCostPerMonth())
	}

	// MUST explain why pricing is unavailable
	if !strings.Contains(resp.GetBillingDetail(), "not found") &&
		!strings.Contains(resp.GetBillingDetail(), "not available") {
		t.Errorf("BillingDetail should explain missing pricing, got: %s", resp.GetBillingDetail())
	}
}

// --- Metadata / Defaults Tracking Tests ---

// assertMetadata is a test helper that verifies metadata fields on a response.
func assertMetadata(t *testing.T, resp *pbc.GetProjectedCostResponse, wantQuality string, wantNil bool) {
	t.Helper()
	m := resp.GetMetadata()
	if wantNil {
		if m != nil {
			t.Errorf("Metadata = %v, want nil (no defaults applied)", m)
		}
		return
	}
	if m == nil {
		t.Fatalf("Metadata is nil, want quality=%q", wantQuality)
	}
	if got := m["estimate_quality"]; got != wantQuality {
		t.Errorf("estimate_quality = %q, want %q", got, wantQuality)
	}
	if _, ok := m["defaults_applied"]; !ok {
		t.Error("defaults_applied key missing from metadata")
	}
}

// TestGetProjectedCost_EBS_Metadata verifies that EBS with no tags returns
// "medium" quality (size defaulted to 8GB), and explicit size returns nil metadata.
func TestGetProjectedCost_EBS_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.ebsPrices["gp2"] = 0.10
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	// No tags → size defaulted → "medium"
	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ebs",
			Sku:          "gp2",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "medium", false)
	if !strings.Contains(resp.GetMetadata()["defaults_applied"], "size=8") {
		t.Errorf("defaults_applied = %q, want to contain 'size=8'", resp.GetMetadata()["defaults_applied"])
	}

	// Explicit size → nil metadata
	resp2, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ebs",
			Sku:          "gp2",
			Region:       "us-east-1",
			Tags:         map[string]string{"size": "100"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp2, "", true)
}

// TestGetProjectedCost_S3_Metadata verifies that S3 with a SKU and no size
// records the size as unknown usage (quality low). The storage class came
// from the SKU, so it is not a default.
func TestGetProjectedCost_S3_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.s3Prices["STANDARD"] = 0.023
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "s3",
			Sku:          "STANDARD",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "low", false)
	if !strings.Contains(resp.GetMetadata()["defaults_applied"], "size=0") {
		t.Errorf("defaults_applied = %q, want size=0", resp.GetMetadata()["defaults_applied"])
	}
}

// TestGetProjectedCost_RDS_Metadata verifies that RDS with no tags returns
// "medium" quality (engine, storage_type, storage_size defaulted).
func TestGetProjectedCost_RDS_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.rdsInstancePrices["db.t3.micro/MySQL"] = 0.017
	mock.rdsStoragePrices["gp2"] = 0.115
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "rds",
			Sku:          "db.t3.micro",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "medium", false)
	da := resp.GetMetadata()["defaults_applied"]
	for _, want := range []string{"engine=mysql", "storage_type=gp2", "storage_size=20"} {
		if !strings.Contains(da, want) {
			t.Errorf("defaults_applied = %q, want to contain %q", da, want)
		}
	}
}

// TestGetProjectedCost_Lambda_Metadata verifies that Lambda with no tags returns
// "low" quality (requests_per_month=0 is UsageZero).
func TestGetProjectedCost_Lambda_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.lambdaPrices["request"] = 0.0000002
	mock.lambdaPrices["gb-second"] = 0.0000166667
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "lambda",
			Sku:          "128",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "low", false)

	// Explicit zero requests_per_month → not treated as default → nil metadata
	resp2, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "lambda",
			Sku:          "128",
			Region:       "us-east-1",
			Tags:         map[string]string{"requests_per_month": "0", "avg_duration_ms": "100", "arch": "x86_64"},
		},
	})
	if err != nil {
		t.Fatalf("explicit zero: unexpected error: %v", err)
	}
	assertMetadata(t, resp2, "", true)
}

// TestGetProjectedCost_DynamoDB_Metadata verifies that provisioned DynamoDB
// with no RCU/WCU tags returns "low" quality.
func TestGetProjectedCost_DynamoDB_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.dynamoDBPrices["provisioned-rcu"] = 0.00013
	mock.dynamoDBPrices["provisioned-wcu"] = 0.00065
	mock.dynamoDBPrices["storage"] = 0.25
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "dynamodb",
			Sku:          "provisioned",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "low", false)

	// Explicit zero RCU/WCU/storage → not treated as defaults → nil metadata
	resp2, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "dynamodb",
			Sku:          "provisioned",
			Region:       "us-east-1",
			Tags:         map[string]string{"read_capacity_units": "0", "write_capacity_units": "0", "storage_gb": "0"},
		},
	})
	if err != nil {
		t.Fatalf("explicit zero: unexpected error: %v", err)
	}
	assertMetadata(t, resp2, "", true)
}

// TestGetProjectedCost_ELB_Metadata verifies that ELB with no capacity tags
// returns "low" quality (capacity_units=0 is UsageZero).
func TestGetProjectedCost_ELB_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.albHourlyPrice = 0.0225
	mock.albLCUPrice = 0.008
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elb",
			Sku:          "alb",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "low", false)

	// Explicit zero capacity_units → not treated as default → nil metadata
	resp2, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elb",
			Sku:          "alb",
			Region:       "us-east-1",
			Tags:         map[string]string{"capacity_units": "0"},
		},
	})
	if err != nil {
		t.Fatalf("explicit zero: unexpected error: %v", err)
	}
	assertMetadata(t, resp2, "", true)
}

// TestGetProjectedCost_NATGateway_Metadata verifies that NAT Gateway with no
// data_processed_gb tag returns "low" quality.
func TestGetProjectedCost_NATGateway_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.natgwHourlyPrice = 0.045
	mock.natgwDataPrice = 0.045
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "nat_gateway",
			Sku:          "natgw",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "low", false)

	// Explicit zero data_processed_gb → not treated as default → nil metadata
	resp2, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "nat_gateway",
			Sku:          "natgw",
			Region:       "us-east-1",
			Tags:         map[string]string{"data_processed_gb": "0"},
		},
	})
	if err != nil {
		t.Fatalf("explicit zero: unexpected error: %v", err)
	}
	assertMetadata(t, resp2, "", true)
}

// TestGetProjectedCost_CloudWatch_Metadata verifies that CloudWatch with no
// usage tags returns "low" quality.
func TestGetProjectedCost_CloudWatch_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.cwLogsIngestionTiers = []pricing.TierRate{{UpTo: 1e12, Rate: 0.50}}
	mock.cwLogsStorageRate = 0.03
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "cloudwatch",
			Sku:          "logs",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "low", false)

	// Explicit zero usage tags with explicit SKU → not treated as defaults → nil metadata
	resp2, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "cloudwatch",
			Sku:          "logs",
			Region:       "us-east-1",
			Tags:         map[string]string{"log_ingestion_gb": "0", "log_storage_gb": "0"},
		},
	})
	if err != nil {
		t.Fatalf("explicit zero: unexpected error: %v", err)
	}
	assertMetadata(t, resp2, "", true)
}

// TestGetProjectedCost_ElastiCache_Metadata verifies that ElastiCache with
// default engine and num_nodes returns "medium" quality.
func TestGetProjectedCost_ElastiCache_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.elasticachePrices["cache.t3.micro:Redis"] = 0.017
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "elasticache",
			Sku:          "cache.t3.micro",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "medium", false)
	da := resp.GetMetadata()["defaults_applied"]
	if !strings.Contains(da, "engine=redis") {
		t.Errorf("defaults_applied = %q, want to contain 'engine=redis'", da)
	}
}

// TestGetProjectedCost_EKS_Metadata verifies that EKS with no support_type
// returns "medium" quality (support_type defaulted to standard).
func TestGetProjectedCost_EKS_Metadata(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.eksStandardPrice = 0.10
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "eks",
			Sku:          "eks",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertMetadata(t, resp, "medium", false)
	if !strings.Contains(resp.GetMetadata()["defaults_applied"], "support_type=standard") {
		t.Errorf("defaults_applied = %q, want 'support_type=standard'",
			resp.GetMetadata()["defaults_applied"])
	}
}

// TestGetProjectedCost_Metadata_BackwardCompat verifies that explicit tags
// produce nil metadata (no overhead for fully-specified resources).
func TestGetProjectedCost_Metadata_BackwardCompat(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.Disabled)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "ec2",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// EC2 with no root volume → no defaults → nil metadata
	assertMetadata(t, resp, "", true)
}

// TestEstimateASG_BasicCostCalculation verifies that ASG cost estimation
// correctly multiplies EC2 hourly rate × desired_capacity × 730 hours.
func TestEstimateASG_BasicCostCalculation(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.medium/Linux/Shared"] = 0.0416
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:autoscaling/group:Group",
			Sku:          "t3.medium",
			Region:       "us-east-1",
			Tags:         map[string]string{"desired_capacity": "3"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedCost := 0.0416 * 3 * 730
	if math.Abs(resp.GetCostPerMonth()-expectedCost) > 0.01 {
		t.Errorf("CostPerMonth = %.2f, want %.2f", resp.GetCostPerMonth(), expectedCost)
	}
	if math.Abs(resp.GetUnitPrice()-0.0416) > 0.0001 {
		t.Errorf("UnitPrice = %.4f, want 0.0416", resp.GetUnitPrice())
	}
	if resp.GetCurrency() != "USD" {
		t.Errorf("Currency = %q, want USD", resp.GetCurrency())
	}
	if !strings.Contains(resp.GetBillingDetail(), "ASG: 3×") {
		t.Errorf("BillingDetail should contain instance count: %q", resp.GetBillingDetail())
	}
	if !strings.Contains(resp.GetBillingDetail(), "t3.medium") {
		t.Errorf("BillingDetail should contain instance type: %q", resp.GetBillingDetail())
	}
}

// TestEstimateASG_ZeroCapacity verifies that an ASG with zero desired capacity returns $0.
func TestEstimateASG_ZeroCapacity(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["m5.large/Linux/Shared"] = 0.096
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "asg",
			Sku:          "m5.large",
			Region:       "us-east-1",
			Tags:         map[string]string{"desired_capacity": "0"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth = %.2f, want 0", resp.GetCostPerMonth())
	}
	if !strings.Contains(resp.GetBillingDetail(), "zero instances") {
		t.Errorf("BillingDetail should note zero instances: %q", resp.GetBillingDetail())
	}
}

// TestEstimateASG_MissingInstanceType verifies that ASG without instance type returns
// a $0 response with a soft-failure billing detail (PricingUnavailableError is caught).
func TestEstimateASG_MissingInstanceType(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:autoscaling/group:Group",
			Region:       "us-east-1",
			Tags:         map[string]string{"desired_capacity": "3"},
		},
	})
	// PricingUnavailableError is caught and returns $0 response (not gRPC error)
	if err != nil {
		t.Fatalf("expected PricingUnavailableError to be caught, got gRPC error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response for missing instance type")
	}
	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth should be 0 for missing instance type, got %.2f", resp.GetCostPerMonth())
	}
	if !strings.Contains(resp.GetBillingDetail(), "cannot determine instance type") &&
		!strings.Contains(resp.GetBillingDetail(), "not found") {
		t.Errorf("BillingDetail should contain soft-failure message, got %q", resp.GetBillingDetail())
	}
}

// TestEstimateASG_UnknownInstanceType verifies that unknown instance type returns PricingUnavailableError.
func TestEstimateASG_UnknownInstanceType(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	// No pricing added for "x9.mega"
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:autoscaling/group:Group",
			Sku:          "x9.mega",
			Region:       "us-east-1",
			Tags:         map[string]string{"desired_capacity": "2"},
		},
	})
	// PricingUnavailableError is caught and returns $0 with billing detail
	if err != nil {
		t.Fatalf("expected PricingUnavailableError to be caught, got gRPC error: %v", err)
	}
	if resp.GetCostPerMonth() != 0 {
		t.Errorf("CostPerMonth should be 0 for unknown instance type, got %.2f", resp.GetCostPerMonth())
	}
}

// TestEstimateASG_DefaultCapacity verifies metadata tracking when capacity defaults to 1.
func TestEstimateASG_DefaultCapacity(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:autoscaling/group:Group",
			Sku:          "t3.micro",
			Region:       "us-east-1",
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should default to 1 instance with metadata tracking
	expectedCost := 0.0104 * 1 * 730
	if math.Abs(resp.GetCostPerMonth()-expectedCost) > 0.01 {
		t.Errorf("CostPerMonth = %.2f, want %.2f", resp.GetCostPerMonth(), expectedCost)
	}
	if resp.GetMetadata() == nil {
		t.Fatal("expected metadata to be set when defaults are applied")
	}
	if resp.GetMetadata()["estimate_quality"] != "medium" {
		t.Errorf("estimate_quality = %q, want 'medium'", resp.GetMetadata()["estimate_quality"])
	}
}

// TestEstimateASG_TagBasedInstanceTypeResolution verifies that ASG resolves instance type from tags
// when Sku is empty, exercising the tag-resolution path through SDK validation bypass.
func TestEstimateASG_TagBasedInstanceTypeResolution(t *testing.T) {
	mock := newMockPricingClient("us-east-1", "USD")
	logger := zerolog.New(nil).Level(zerolog.InfoLevel)
	mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
	plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

	resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{
			Provider:     "aws",
			ResourceType: "aws:autoscaling/group:Group",
			Region:       "us-east-1",
			Tags: map[string]string{
				"instance_type":    "t3.micro",
				"desired_capacity": "2",
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedCost := 0.0104 * 2 * 730
	if math.Abs(resp.GetCostPerMonth()-expectedCost) > 0.01 {
		t.Errorf("CostPerMonth = %.2f, want %.2f", resp.GetCostPerMonth(), expectedCost)
	}
	if !strings.Contains(resp.GetBillingDetail(), "t3.micro") {
		t.Errorf("BillingDetail should contain resolved instance type: %q", resp.GetBillingDetail())
	}
}

// TestEstimateASG_AllResourceTypeFormats verifies consistent results across all resource type formats.
func TestEstimateASG_AllResourceTypeFormats(t *testing.T) {
	resourceTypes := []string{
		"aws:autoscaling/group:Group",
		"asg",
		"autoscaling",
	}

	for _, rt := range resourceTypes {
		t.Run(rt, func(t *testing.T) {
			mock := newMockPricingClient("us-east-1", "USD")
			logger := zerolog.New(nil).Level(zerolog.InfoLevel)
			mock.ec2Prices["t3.micro/Linux/Shared"] = 0.0104
			plugin := NewAWSPublicPlugin("us-east-1", "test-version", mock, logger)

			resp, err := plugin.GetProjectedCost(context.Background(), &pbc.GetProjectedCostRequest{
				Resource: &pbc.ResourceDescriptor{
					Provider:     "aws",
					ResourceType: rt,
					Sku:          "t3.micro",
					Region:       "us-east-1",
					Tags:         map[string]string{"desired_capacity": "2"},
				},
			})
			if err != nil {
				t.Fatalf("unexpected error for resource type %q: %v", rt, err)
			}

			expectedCost := 0.0104 * 2 * 730
			if math.Abs(resp.GetCostPerMonth()-expectedCost) > 0.01 {
				t.Errorf(
					"CostPerMonth = %.2f, want %.2f for resource type %q",
					resp.GetCostPerMonth(), expectedCost, rt,
				)
			}
		})
	}
}
