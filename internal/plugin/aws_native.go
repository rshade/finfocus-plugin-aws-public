package plugin

// awsNativeServices maps aws-native type tokens to the canonical service that
// normalizeResourceType returns for their aws twin. Keys follow the
// CloudFormation registry (aws-native:ec2:Instance is AWS::EC2::Instance).
// normalizeResourceType is the only reader, so every RPC resolves a native
// token to the same service.
//
// Only types with a verified twin or an explicit usage-based rule belong here.
// Other aws-native tokens stay unsupported rather than collapsing into a
// broader service, which would price them as the wrong resource.
var awsNativeServices = map[string]string{
	"aws-native:ec2:Instance":       serviceEC2,
	"aws-native:ec2:Volume":         serviceEBS,
	"aws-native:rds:DbInstance":     serviceRDS,
	"aws-native:iam:Role":           serviceIAM,
	"aws-native:lambda:WebFunction": serviceLambdaWebFunction,
}
