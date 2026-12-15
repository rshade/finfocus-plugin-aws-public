//go:build (region_use1 || region_usw1 || region_usw2 || region_euw1 || region_apse1 || region_apse2 || region_apne1 || region_aps1 || region_cac1 || region_sae1) && !region_govw1 && !region_gove1

package pricing

// Size floors for the commercial regions. GovCloud builds use
// embed_floors_gov_test.go.
const (
	// RDS: Database instances and storage
	// us-east-1: ~7MB, us-west-1: ~4.4MB (smallest commercial region)
	minRDSSize = 4_000_000

	// EKS: Cluster management fees
	// us-east-1: ~772KB, us-west-1: ~515KB
	minEKSSize = 400_000

	// S3: Storage classes and tiers
	// us-east-1: ~306KB, consistent across commercial regions
	minS3Size = 200_000
)
