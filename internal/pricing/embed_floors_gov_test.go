//go:build region_govw1 || region_gove1

package pricing

// Size floors for the GovCloud regions, which publish less RDS, EKS and S3
// pricing than the commercial regions. Owner-approved 2026-12-15.
//
// Measured 2026-12-15:
//
//	us-gov-east-1: RDS 3.34 MB, EKS 356 KB, S3 147 KB
//	us-gov-west-1: RDS 3.58 MB, EKS 477 KB, S3 153 KB
//
// Each floor sits below the smallest measured size and far above what a
// v0.0.10-style strip (about 85% of the data) would leave, so it still catches
// filtering in tools/generate-pricing.
const (
	minRDSSize = 3_000_000
	minEKSSize = 300_000
	minS3Size  = 120_000
)
