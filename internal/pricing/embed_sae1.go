//go:build region_sae1

package pricing

import _ "embed"

// Per-service pricing data for sa-east-1.
// Each file contains raw AWS Price List API response with preserved metadata.

//go:embed data/ec2_sa-east-1.json
var rawEC2JSON []byte

//go:embed data/s3_sa-east-1.json
var rawS3JSON []byte

//go:embed data/rds_sa-east-1.json
var rawRDSJSON []byte

//go:embed data/eks_sa-east-1.json
var rawEKSJSON []byte

//go:embed data/lambda_sa-east-1.json
var rawLambdaJSON []byte

//go:embed data/dynamodb_sa-east-1.json
var rawDynamoDBJSON []byte

//go:embed data/elb_sa-east-1.json
var rawELBJSON []byte

//go:embed data/vpc_sa-east-1.json
var rawVPCJSON []byte

//go:embed data/cloudwatch_sa-east-1.json
var rawCloudWatchJSON []byte

//go:embed data/elasticache_sa-east-1.json
var rawElastiCacheJSON []byte

//go:embed data/ecs_sa-east-1.json
var rawECSJSON []byte

//go:embed data/efs_sa-east-1.json
var rawEFSJSON []byte

//go:embed data/rdslicense_sa-east-1.json
var rawRDSLicenseJSON []byte
