package plugin

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// awsNativeOverride renames or re-services one aws-native token. Set exactly
// one field.
type awsNativeOverride struct {
	// classic is the aws token the native type prices as, for a module or type
	// renamed in classic.
	classic string
	// service is returned directly for a token that has no classic twin.
	service string
}

// awsNativeOverrides lists the aws-native tokens whose generic rewrite names the
// wrong classic token, or that have no classic twin at all.
var awsNativeOverrides = map[string]awsNativeOverride{
	"aws-native:cloudwatch:Alarm":   {classic: "aws:cloudwatch/metricAlarm:MetricAlarm", service: ""},
	"aws-native:logs:LogGroup":      {classic: "aws:cloudwatch/logGroup:LogGroup", service: ""},
	"aws-native:rds:DbInstance":     {classic: "aws:rds/instance:Instance", service: ""},
	"aws-native:ec2:Volume":         {classic: "aws:ebs/volume:Volume", service: ""},
	"aws-native:lambda:WebFunction": {classic: "", service: serviceLambdaWebFunction},
}

// awsNativeDeclines lists the aws-native tokens that stay unsupported even though
// their classic twin is priced by the right service. Each one's estimator reads
// classic input names that the aws-native schema does not carry, so a native
// resource would be quoted from inputs it does not have. Add an entry only with a
// test that proves the decision.
var awsNativeDeclines = map[string]struct{}{
	"aws-native:dynamodb:Table":               {},
	"aws-native:ecs:Service":                  {},
	"aws-native:efs:FileSystem":               {},
	"aws-native:eks:Nodegroup":                {},
	"aws-native:elasticache:ReplicationGroup": {},
}

// classicAWSType returns the aws token that normalizeResourceType classifies
// for an aws-native token. Non-native tokens come back unchanged, and so do
// declined and service-overridden tokens, so a raw-type string check never
// matches them by accident.
func classicAWSType(token string) string {
	if override := awsNativeOverrides[token]; override.classic != "" {
		return override.classic
	}
	if _, declined := awsNativeDeclines[token]; declined || awsNativeOverrides[token].service != "" {
		return token
	}
	module, resource, ok := splitAWSNativeToken(token)
	if !ok {
		return token
	}
	return "aws:" + module + "/" + lowerFirst(resource) + ":" + resource
}

// splitAWSNativeToken splits aws-native:<mod>:<Res> into its module and
// resource. It reports false for any other token.
func splitAWSNativeToken(token string) (string, string, bool) {
	rest, found := strings.CutPrefix(token, "aws-native:")
	if !found {
		return "", "", false
	}
	module, resource, found := strings.Cut(rest, ":")
	if !found || module == "" || resource == "" {
		return "", "", false
	}
	return module, resource, true
}

func lowerFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToLower(r)) + s[size:]
}
