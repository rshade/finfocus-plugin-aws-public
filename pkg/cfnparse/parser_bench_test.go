package cfnparse_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

func buildBenchTemplate(resourceCount int) string {
	var sb strings.Builder
	sb.WriteString("AWSTemplateFormatVersion: \"2010-09-09\"\nResources:\n")
	for i := range resourceCount {
		switch i % 5 {
		case 0:
			fmt.Fprintf(&sb,
				"  WebInstance%d:\n    Type: AWS::EC2::Instance\n    Properties:\n"+
					"      InstanceType: t3.medium\n      ImageId: ami-12345678\n"+
					"      BlockDeviceMappings:\n        - DeviceName: /dev/xvda\n"+
					"          Ebs:\n            VolumeType: gp3\n            VolumeSize: 50\n",
				i)
		case 1:
			fmt.Fprintf(&sb,
				"  DataBucket%d:\n    Type: AWS::S3::Bucket\n    Properties:\n"+
					"      BucketName: bench-bucket-%d\n",
				i, i)
		case 2:
			fmt.Fprintf(&sb,
				"  AppTable%d:\n    Type: AWS::DynamoDB::Table\n    Properties:\n"+
					"      BillingMode: PAY_PER_REQUEST\n",
				i)
		case 3:
			fmt.Fprintf(&sb,
				"  WorkerFn%d:\n    Type: AWS::Lambda::Function\n    Properties:\n"+
					"      Runtime: python3.12\n      MemorySize: 512\n      Timeout: 30\n"+
					"      Architectures:\n        - arm64\n",
				i)
		case 4:
			fmt.Fprintf(&sb,
				"  DataVol%d:\n    Type: AWS::EC2::Volume\n    Properties:\n"+
					"      VolumeType: gp3\n      Size: 100\n",
				i)
		}
	}
	return sb.String()
}

// BenchmarkParse50Resources measures parsing one template of 50 mixed resources
// and fails if any resource is missing from the response.
func BenchmarkParse50Resources(b *testing.B) {
	const benchResourceCount = 50
	tmpl := buildBenchTemplate(benchResourceCount)
	req := contentReq("bench-stack.yaml", tmpl, regionOpts("us-east-1"))
	ctx := b.Context()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		resp, err := cfnparse.Parse(ctx, req)
		if err != nil {
			b.Fatalf("Parse failed: %v", err)
		}
		if len(resp.GetResources()) != benchResourceCount {
			b.Fatalf("expected %d resources, got %d", benchResourceCount, len(resp.GetResources()))
		}
	}
}
