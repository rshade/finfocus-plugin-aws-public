package cfnparse_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

func TestSafety_SyntaxErrorReportsFileAndLine(t *testing.T) {
	badYAML := "Resources:\n  Bad:\n    Type: [\n"
	_, err := cfnparse.Parse(t.Context(), contentReq("infra/broken.yaml", badYAML, nil))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "infra/broken.yaml:3")
}

func TestSafety_OptionsAllowlist(t *testing.T) {
	opts, err := structpb.NewStruct(map[string]any{
		"unknownKey": "value",
	})
	require.NoError(t, err)
	_, err = cfnparse.Parse(t.Context(), contentReq("a.yaml", "Resources: {}", opts))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "unknownKey")

	badParamType, err := structpb.NewStruct(map[string]any{
		"parameters": map[string]any{
			"Bad": []any{"nested"},
		},
	})
	require.NoError(t, err)
	_, err = cfnparse.Parse(t.Context(), contentReq("a.yaml", "Resources: {}", badParamType))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestSafety_YAMLAliasBombAndDepth(t *testing.T) {
	var b strings.Builder
	b.WriteString("a: &a0 [\"x\", \"x\", \"x\", \"x\", \"x\", \"x\", \"x\", \"x\", \"x\", \"x\"]\n")
	for i := 1; i <= 9; i++ {
		prev := string(rune('a' + i - 1))
		cur := string(rune('a' + i))
		b.WriteString(
			cur + ": &" + cur + "0 [*" + prev + "0, *" + prev + "0, *" + prev + "0, *" + prev + "0, *" + prev + "0]\n",
		)
	}
	_, err := cfnparse.Parse(t.Context(), contentReq("bomb.yaml", b.String(), nil))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "bomb.yaml")
}

// TestSafety_IntrinsicFanOutIsBounded verifies that references which fan out
// cannot make evaluation take exponential time.
//
// Each level of a chain refers to the previous level several times, so
// evaluating the last level without a bound costs 2^levels steps or more from
// a template of a few kilobytes. The chains stay shallower than
// MaxNestingDepth, which would otherwise cut them short. The Fn::If chain
// evaluates a whole list and keeps one element, so its result stays one
// character long and only a step budget stops it. The parser must reject
// each template with InvalidArgument naming the file.
func TestSafety_IntrinsicFanOutIsBounded(t *testing.T) {
	paramChain := func(levels int, expr string) string {
		var b strings.Builder
		b.WriteString("Parameters:\n  P0:\n    Type: String\n    Default: x\n")
		for i := 1; i <= levels; i++ {
			fmt.Fprintf(&b, "  P%d:\n    Type: String\n    Default: %s\n", i, fmt.Sprintf(expr, i-1))
		}
		b.WriteString("Resources:\n  Web:\n    Type: AWS::EC2::Instance\n    Properties:\n")
		fmt.Fprintf(&b, "      InstanceType: !Ref P%d\n", levels)
		return b.String()
	}

	const mappingLevels = 30
	var mapping strings.Builder
	mapping.WriteString("Mappings:\n  M:\n    K:\n      V0: x\n")
	for i := 1; i <= mappingLevels; i++ {
		fmt.Fprintf(&mapping,
			"      V%d: !Join [\"\", [!FindInMap [M, K, V%d], !FindInMap [M, K, V%d]]]\n", i, i-1, i-1)
	}
	fmt.Fprintf(
		&mapping,
		"Resources:\n  Web:\n    Type: AWS::EC2::Instance\n    Properties:\n      InstanceType: !FindInMap [M, K, V%d]\n",
		mappingLevels,
	)

	tests := []struct {
		name string
		body string
	}{
		{name: "parameter defaults via Fn::Join", body: paramChain(30, `!Join ["", [!Ref P%[1]d, !Ref P%[1]d]]`)},
		{name: "parameter defaults via Fn::Sub", body: paramChain(30, `!Sub "${P%[1]d}${P%[1]d}"`)},
		{
			name: "constant-size result via Fn::If and Fn::Select",
			body: "Conditions:\n  Always: !Equals [a, a]\n" + paramChain(14,
				`!Select [0, !If [Always, [!Ref P%[1]d, !Ref P%[1]d, !Ref P%[1]d, !Ref P%[1]d], [x]]]`),
		},
		{name: "mapping values via Fn::FindInMap", body: mapping.String()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := cfnparse.Parse(t.Context(), contentReq("fanout.yaml", tt.body, regionOpts("us-east-1")))
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
			assert.Contains(t, err.Error(), "fanout.yaml")
			assert.Contains(t, err.Error(), "exceeds maximum")
		})
	}
}

// TestSafety_EvaluatedStringIsBounded verifies that an intrinsic cannot build
// a string larger than the raw input cap.
//
// A string longer than the whole template can only come from repeating a
// value, so Fn::Join over a large default is rejected with InvalidArgument
// before the doubled string is allocated, even though it takes few steps.
func TestSafety_EvaluatedStringIsBounded(t *testing.T) {
	big := strings.Repeat("a", 700_000)
	body := "Parameters:\n  P0:\n    Type: String\n    Default: " + big + "\n" +
		"  P1:\n    Type: String\n    Default: !Join [\"\", [!Ref P0, !Ref P0]]\n" +
		"Resources:\n  Web:\n    Type: AWS::EC2::Instance\n    Properties:\n      InstanceType: !Ref P1\n"

	_, err := cfnparse.Parse(t.Context(), contentReq("bigjoin.yaml", body, regionOpts("us-east-1")))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "bigjoin.yaml")
	assert.Contains(t, err.Error(), "bytes")
}

func TestSafety_OversizedInputRejected(t *testing.T) {
	big := make([]byte, cfnparse.DefaultMaxInputBytes+1)
	req := &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input: &pbc.ParseRequest_Files{
			Files: &pbc.ParseFileSet{
				Files: []*pbc.ParseFile{{Path: "big.yaml", Content: big}},
			},
		},
	}
	_, err := cfnparse.Parse(t.Context(), req)
	require.Error(t, err)
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestPartial_UnsupportedNestedStackAndTransform(t *testing.T) {
	tmpl := `
AWSTemplateFormatVersion: "2010-09-09"
Transform: AWS::Include
Resources:
  Bucket:
    Type: AWS::S3::Bucket
  ChildStack:
    Type: AWS::CloudFormation::Stack
  WeirdWidget:
    Type: Custom::Widget
  SAMApi:
    Type: AWS::Serverless::Api
`
	resp, err := cfnparse.Parse(t.Context(), contentReq("mixed.yaml", tmpl, regionOpts("us-east-1")))
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 1)
	assert.Equal(t, "Bucket", resp.GetResources()[0].GetSourceId())
	require.Len(t, resp.GetWarnings(), 4)

	codesSeen := make([]string, 0, len(resp.GetWarnings()))
	for _, w := range resp.GetWarnings() {
		codesSeen = append(codesSeen, w.GetCode())
	}
	assert.Contains(t, codesSeen, cfnparse.WarningTransformUnexpanded)
	assert.Contains(t, codesSeen, cfnparse.WarningNestedStackSkipped)
	assert.Contains(t, codesSeen, cfnparse.WarningResourceSkipped)
}

func TestPathMode_FiltersMarkersAndRejectsSymlinkEscapeAndFIFO(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.yaml")
	require.NoError(t, os.WriteFile(outsideFile, []byte("AWSTemplateFormatVersion: '2010-09-09'\n"), 0o600))

	// Valid CFN template and unrelated package.json in root.
	require.NoError(t, os.WriteFile(
		filepath.Join(root, "package.json"),
		[]byte(`{"name": "app", "version": "1.0.0"}`),
		0o600,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(root, "ci.yaml"),
		[]byte("on: push\njobs:\n  test:\n    runs-on: ubuntu-latest\n"),
		0o600,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(root, "stack.template"),
		[]byte("Resources:\n  AppBucket:\n    Type: AWS::S3::Bucket\n"),
		0o600,
	))

	resp, err := cfnparse.Parse(t.Context(), &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input:  &pbc.ParseRequest_RootPath{RootPath: root},
	})
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 1)
	assert.Equal(t, "AppBucket", resp.GetResources()[0].GetSourceId())

	// Escaping symlink must fail.
	symRoot := t.TempDir()
	require.NoError(t, os.Symlink(outsideFile, filepath.Join(symRoot, "escape.yaml")))
	_, err = cfnparse.Parse(t.Context(), &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input:  &pbc.ParseRequest_RootPath{RootPath: symRoot},
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	// Named pipe (FIFO) on Unix must be rejected immediately without blocking.
	if runtime.GOOS != "windows" {
		fifoRoot := t.TempDir()
		require.NoError(t, syscall.Mkfifo(filepath.Join(fifoRoot, "pipe.yaml"), 0o600))
		_, err = cfnparse.Parse(t.Context(), &pbc.ParseRequest{
			Format: cfnparse.FormatCFN,
			Input:  &pbc.ParseRequest_RootPath{RootPath: fifoRoot},
		})
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}
