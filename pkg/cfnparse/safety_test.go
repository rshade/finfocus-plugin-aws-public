package cfnparse_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-aws-public/pkg/cfnparse"
)

// TestSafety_SyntaxErrorReportsFileAndLine verifies that a YAML syntax error is
// InvalidArgument naming the file and line.
func TestSafety_SyntaxErrorReportsFileAndLine(t *testing.T) {
	badYAML := "Resources:\n  Bad:\n    Type: [\n"
	_, err := cfnparse.Parse(t.Context(), contentReq("infra/broken.yaml", badYAML, nil))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "infra/broken.yaml:3")
}

// TestSafety_OptionsAllowlist verifies that unknown option keys and parameter
// values that are not scalars are rejected as InvalidArgument.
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

// TestSafety_YAMLAliasBombAndDepth verifies that alias expansion and nesting
// beyond the parser's limits are rejected rather than expanded.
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

// fanOutChain builds a template whose parameter P<i> default refers to
// P<i-1> through expr, and whose EC2 instance type is the last level.
func fanOutChain(levels int, expr string) string {
	var b strings.Builder
	b.WriteString("Parameters:\n  P0:\n    Type: String\n    Default: x\n")
	for i := 1; i <= levels; i++ {
		fmt.Fprintf(&b, "  P%d:\n    Type: String\n    Default: %s\n", i, fmt.Sprintf(expr, i-1))
	}
	b.WriteString("Resources:\n  Web:\n    Type: AWS::EC2::Instance\n    Properties:\n")
	fmt.Fprintf(&b, "      InstanceType: !Ref P%d\n", levels)
	return b.String()
}

// TestSafety_IntrinsicFanOutIsBounded verifies that references which fan out
// cannot make evaluation take exponential time or memory.
//
// Each level of a chain refers to the previous level twice, so its string
// doubles. Without a bound, the last level costs 2^levels bytes from a
// template of a few kilobytes. The chains stay shallower than MaxNestingDepth,
// which would otherwise cut them short. The parser must reject each template
// with InvalidArgument naming the file, through parameter defaults, Fn::Sub,
// and mapping values.
func TestSafety_IntrinsicFanOutIsBounded(t *testing.T) {
	const mappingLevels = 30
	var mapping strings.Builder
	mapping.WriteString("Mappings:\n  M:\n    K:\n      V0: x\n")
	for i := 1; i <= mappingLevels; i++ {
		fmt.Fprintf(&mapping,
			"      V%d: !Join [\"\", [!FindInMap [M, K, V%d], !FindInMap [M, K, V%d]]]\n", i, i-1, i-1)
	}
	mapping.WriteString("Resources:\n  Web:\n    Type: AWS::EC2::Instance\n    Properties:\n")
	fmt.Fprintf(&mapping, "      InstanceType: !FindInMap [M, K, V%d]\n", mappingLevels)

	tests := []struct {
		name string
		body string
	}{
		{name: "parameter defaults via Fn::Join", body: fanOutChain(30, `!Join ["", [!Ref P%[1]d, !Ref P%[1]d]]`)},
		{name: "parameter defaults via Fn::Sub", body: fanOutChain(30, `!Sub "${P%[1]d}${P%[1]d}"`)},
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

// TestSafety_RepeatedReferencesEvaluateOnce verifies that a parameter default
// is evaluated once per template, however often it is referenced.
//
// Each level selects one element from a list of four references to the
// previous level, so its result stays one character long. Re-evaluating each
// reference would cost 4^levels steps and exhaust MaxEvalSteps; evaluating
// each default once resolves the template in linear time.
func TestSafety_RepeatedReferencesEvaluateOnce(t *testing.T) {
	body := "Conditions:\n  Always: !Equals [a, a]\n" + fanOutChain(14,
		`!Select [0, !If [Always, [!Ref P%[1]d, !Ref P%[1]d, !Ref P%[1]d, !Ref P%[1]d], [y]]]`)

	resp, err := cfnparse.Parse(t.Context(), contentReq("select.yaml", body, regionOpts("us-east-1")))
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 1)
	assert.Equal(t, "x", resp.GetResources()[0].GetResource().GetSku())
}

// sharedChain builds parameter defaults where each level holds two references
// to the previous one in the given shape, so the last level nests the first
// 2^levels times while each level costs a few evaluation steps.
func sharedChain(levels int, shape string) string {
	var b strings.Builder
	b.WriteString("Parameters:\n  P0: {Type: String, Default: x}\n")
	for i := 1; i <= levels; i++ {
		fmt.Fprintf(&b, "  P%d: {Type: String, Default: %s}\n", i, fmt.Sprintf(shape, i-1))
	}
	fmt.Fprintf(
		&b,
		"Resources:\n  S:\n    Type: AWS::S3::Bucket\n    Properties:\n      StorageClass: !Ref P%d\n",
		levels,
	)
	return b.String()
}

// TestSafety_LargeScalarsAreScannedOnce verifies that a large scalar
// evaluated many times is scanned for dynamic references once.
//
// Each level of the chain is an Fn::Sub whose local variables refer to the
// previous level twice and alias one 990 KB scalar. The chain is deeper than
// MaxNestingDepth, so the levels near the cut are evaluated until the step
// budget, about a million steps. Rescanning the scalar on every step took
// about 28 seconds; the parser must reach the step budget well inside the
// deadline.
func TestSafety_LargeScalarsAreScannedOnce(t *testing.T) {
	var b strings.Builder
	b.WriteString("Parameters:\n  Big:\n    Type: String\n    Default: &big \"" +
		strings.Repeat("{{resolve", 110_000) + "\"\n  P0: {Type: String, Default: x}\n")
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&b, "  P%d: {Type: String, Default: !Sub [\"${a}\", {a: !Ref P%d, b: !Ref P%d, c: *big}]}\n",
			i, i-1, i-1)
	}
	b.WriteString("Resources:\n  Web:\n    Type: AWS::EC2::Instance\n    Properties:\n      InstanceType: !Ref P40\n")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, err := cfnparse.Parse(ctx, contentReq("scan.yaml", b.String(), regionOpts("us-east-1")))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "evaluation must not run into the deadline")
	assert.Contains(t, err.Error(), "scan.yaml: intrinsic evaluation exceeds maximum 1000000 steps")
}

// TestSafety_SharedListsAreCharged verifies that reusing a cached list or
// mapping is charged its expanded size, entries and leaf bytes alike.
//
// Nested lists or mappings of references would make converting the value
// into attributes walk 2^levels leaves. A list of long strings reused a few
// times stays small in entries but large in bytes. The parser must reject
// each before the walk.
func TestSafety_SharedListsAreCharged(t *testing.T) {
	var long strings.Builder
	long.WriteString("Parameters:\n  L:\n    Type: String\n    Default:\n")
	for range 40 {
		long.WriteString("      - " + strings.Repeat("a", 20_000) + "\n")
	}
	long.WriteString("Resources:\n  S:\n    Type: AWS::S3::Bucket\n    Properties:\n      StorageClass:\n")
	for range 25 {
		long.WriteString("        - !Ref L\n")
	}

	tests := []struct {
		name string
		body string
	}{
		{name: "nested lists", body: sharedChain(26, "[!Ref P%[1]d, !Ref P%[1]d]")},
		{name: "nested mappings", body: sharedChain(26, "{a: !Ref P%[1]d, b: !Ref P%[1]d}")},
		{name: "long strings reused", body: long.String()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			_, err := cfnparse.Parse(ctx, contentReq("shared.yaml", tt.body, regionOpts("us-east-1")))
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
			assert.Contains(t, err.Error(), "shared.yaml: intrinsic evaluation output exceeds maximum")
		})
	}
}

// TestSafety_EvaluatedBytesAreBounded verifies that the bytes intrinsic
// evaluation builds are bounded per request, not only per string.
//
// Each case builds far more output than its input in few evaluation steps:
// doubling one large value, or joining, encoding, splitting, or substituting
// a large value once per resource. The Fn::Sub local variable keeps each
// result out of the resource, so only the byte budget can stop it. The
// parser must reject each with InvalidArgument before the output is
// allocated.
func TestSafety_EvaluatedBytesAreBounded(t *testing.T) {
	big := strings.Repeat("a", 400_000)
	csv := strings.TrimSuffix(strings.Repeat("a,", 200_000), ",")

	perResource := func(def, expr string, n int) string {
		var b strings.Builder
		b.WriteString("Parameters:\n  Big:\n    Type: String\n    Default: " + def + "\nResources:\n")
		for i := range n {
			fmt.Fprintf(&b, "  R%d:\n    Type: AWS::EC2::Instance\n    Properties:\n      InstanceType: %s\n", i, expr)
		}
		return b.String()
	}

	tests := []struct {
		name string
		body string
	}{
		{name: "doubling a large literal", body: strings.Replace(
			fanOutChain(6, `!Join ["", [!Ref P%[1]d, !Ref P%[1]d]]`), "Default: x", "Default: "+big, 1)},
		{name: "joining a large value into many resources", body: perResource(big,
			`!Sub ["t3.micro", {X: !Join ["", [!Ref Big, x]]}]`, 60)},
		{name: "encoding a large value into many resources", body: perResource(big,
			`!Sub ["t3.micro", {X: !Base64 {Ref: Big}}]`, 60)},
		{
			name: "splitting a large list once per resource",
			body: perResource(csv, `!Select [0, !Split [",", !Ref Big]]`, 20),
		},
		{name: "substituting a large value into many resources", body: perResource(big,
			`!Sub ["t3.micro", {X: !Sub "${Big}"}]`, 60)},
		{name: "repeating a large Fn::Sub prefix through an alias", body: aliasedSubLiteral(400, "${AWS::Region}")},
		{name: "repeating a large Fn::Sub suffix through an alias", body: aliasedSubLiteral(400, "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := cfnparse.Parse(t.Context(), contentReq("bytes.yaml", tt.body, regionOpts("us-east-1")))
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
			assert.Contains(t, err.Error(), "bytes.yaml: intrinsic evaluation output exceeds maximum")
		})
	}
}

// aliasedSubLiteral builds n resources that each evaluate one Fn::Sub of a
// 50 KB literal, repeated through a YAML alias as an Fn::Sub local variable.
// The literal is the prefix before suffix, or the whole template when suffix
// is empty. Each evaluation copies the literal, so the copies must be
// charged.
func aliasedSubLiteral(n int, suffix string) string {
	var b strings.Builder
	b.WriteString("Resources:\n")
	for i := range n {
		fmt.Fprintf(&b, "  R%d:\n    Type: AWS::EC2::Instance\n    Properties:\n      InstanceType: ", i)
		if i == 0 {
			b.WriteString("!Sub [t3.micro, {X: &lit !Sub \"" + strings.Repeat("a", 50_000) + suffix + "\"}]\n")
			continue
		}
		b.WriteString("!Sub [t3.micro, {X: *lit}]\n")
	}
	return b.String()
}

// TestSafety_StepBudgetBoundsDepthCutFanOut verifies that MaxEvalSteps stops
// a fan-out that memoization cannot.
//
// Each level is an Fn::Sub whose three local variables refer to the previous
// level, and the chain is deeper than MaxNestingDepth. Fn::Sub evaluates
// every local variable even after one is unknown, and a result cut short by
// the depth limit is not cached, so every level within the depth window is
// evaluated again for each reference. Its output stays one character, so
// only the step budget bounds it.
func TestSafety_StepBudgetBoundsDepthCutFanOut(t *testing.T) {
	body := fanOutChain(40, `!Sub [x, {A: !Ref P%[1]d, B: !Ref P%[1]d, C: !Ref P%[1]d}]`)

	_, err := cfnparse.Parse(t.Context(), contentReq("deep.yaml", body, regionOpts("us-east-1")))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "deep.yaml: intrinsic evaluation exceeds maximum 1000000 steps")
}

// cancelAfterEntry is a context that is live for Parse's entry check and
// cancelled for every later check, so a test can cancel a request
// deterministically once evaluation has started.
type cancelAfterEntry struct {
	context.Context

	checks atomic.Int32
}

func (c *cancelAfterEntry) Err() error {
	if c.checks.Add(1) == 1 {
		return nil
	}
	return context.Canceled
}

// TestSafety_CancelledContextStopsEvaluation verifies that evaluation checks
// the request context, so a cancelled request does not run to the step
// budget. The context passes Parse's entry check and is cancelled for every
// later one, so only the evaluator's own check can stop the request.
func TestSafety_CancelledContextStopsEvaluation(t *testing.T) {
	body := fanOutChain(40, `!Sub [x, {A: !Ref P%[1]d, B: !Ref P%[1]d, C: !Ref P%[1]d}]`)
	ctx := &cancelAfterEntry{Context: t.Context()}

	_, err := cfnparse.Parse(ctx, contentReq("deep.yaml", body, regionOpts("us-east-1")))
	require.Error(t, err)
	assert.Equal(t, codes.Canceled, status.Code(err))
}

// TestSafety_ConditionFanOutIsBounded verifies that condition evaluation
// counts against the step budget. Each condition refers to the next one twice
// and the chain is deeper than MaxNestingDepth; results cut short by the
// depth limit are not cached, so without the budget the chain would be
// evaluated 2^levels times.
func TestSafety_ConditionFanOutIsBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString("Conditions:\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "  C%d: !And [{Condition: C%d}, {Condition: C%d}]\n", i, i+1, i+1)
	}
	b.WriteString("  C61: !Equals [a, a]\nResources:\n  Vpc:\n    Type: AWS::EC2::VPC\n    Condition: C1\n")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, err := cfnparse.Parse(ctx, contentReq("conds.yaml", b.String(), regionOpts("us-east-1")))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "evaluation must not run into the deadline")
	assert.Contains(t, err.Error(), "conds.yaml: intrinsic evaluation exceeds maximum 1000000 steps")
}

// TestSafety_ResourceLimitsAreInvalidArgument verifies that a resource whose
// descriptor breaks a protocol limit is rejected as InvalidArgument naming
// the file and resource, not reported as an internal error.
func TestSafety_ResourceLimitsAreInvalidArgument(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "attributes over 64 KiB",
			body: "Resources:\n  B:\n    Type: AWS::S3::Bucket\n    Properties:\n      StorageClass: " +
				strings.Repeat("a", 70_000) + "\n",
			want: "attributes size",
		},
		{
			name: "sku over 128 bytes",
			body: "Resources:\n  B:\n    Type: AWS::EC2::Instance\n    Properties:\n      InstanceType: " +
				strings.Repeat("a", 200) + "\n",
			want: "sku length",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := cfnparse.Parse(t.Context(), contentReq("limits.yaml", tt.body, regionOpts("us-east-1")))
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
			assert.Contains(t, err.Error(), "limits.yaml: resource B")
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

// TestSafety_EvaluationBudgetIsPerRequest verifies that the evaluation budget
// covers a whole request, so splitting a template into files does not
// multiply it.
//
// Each file builds about 10 MiB inside a false condition, so it emits nothing
// and parses on its own. Two such files exceed MaxEvalBytes together and must
// be rejected.
func TestSafety_EvaluationBudgetIsPerRequest(t *testing.T) {
	half := strings.Repeat("a", 350_000)
	var b strings.Builder
	b.WriteString("Parameters:\n  P0:\n    Type: String\n    Default: " + half + "\n")
	for i := 1; i <= 4; i++ {
		fmt.Fprintf(&b, "  P%d:\n    Type: String\n    Default: !Join [\"\", [!Ref P%d, !Ref P%d]]\n", i, i-1, i-1)
	}
	b.WriteString("Conditions:\n  Never: !Equals [!Ref P4, y]\n")
	b.WriteString("Resources:\n  Bucket:\n    Type: AWS::S3::Bucket\n    Condition: Never\n")
	file := b.String()

	_, err := cfnparse.Parse(t.Context(), contentReq("one.yaml", file, nil))
	require.NoError(t, err)

	_, err = cfnparse.Parse(t.Context(), &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input: &pbc.ParseRequest_Files{Files: &pbc.ParseFileSet{Files: []*pbc.ParseFile{
			{Path: "a.yaml", Content: []byte(file)},
			{Path: "b.yaml", Content: []byte(file)},
		}}},
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "b.yaml")
}

// TestSafety_OversizedInputRejected verifies that input larger than
// DefaultMaxInputBytes is ResourceExhausted.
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

// TestPartial_UnsupportedNestedStackAndTransform verifies that nested stacks,
// unexpanded transforms, and unsupported types produce warnings while the
// supported resources in the same template are still returned.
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

// TestPathMode_FiltersMarkersAndRejectsSymlinkEscape verifies that path mode
// parses only files that look like templates, still fails on a broken
// template, and rejects a symlink that escapes the root.
func TestPathMode_FiltersMarkersAndRejectsSymlinkEscape(t *testing.T) {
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
		filepath.Join(root, "tsconfig.json"),
		[]byte("{\n  // comments are not JSON\n  \"compilerOptions\": {}\n}\n"),
		0o600,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(root, "chart.yaml"),
		[]byte("metadata:\n  name: {{ .Release.Name }}\n"),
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

	// A broken file that looks like a template still fails the request.
	brokenRoot := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(brokenRoot, "stack.yaml"),
		[]byte("Resources:\n  AppBucket:\n    Type: [AWS::S3::Bucket\n"),
		0o600,
	))
	_, err = cfnparse.Parse(t.Context(), &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input:  &pbc.ParseRequest_RootPath{RootPath: brokenRoot},
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "stack.yaml")

	// Escaping symlink must fail.
	symRoot := t.TempDir()
	require.NoError(t, os.Symlink(outsideFile, filepath.Join(symRoot, "escape.yaml")))
	_, err = cfnparse.Parse(t.Context(), &pbc.ParseRequest{
		Format: cfnparse.FormatCFN,
		Input:  &pbc.ParseRequest_RootPath{RootPath: symRoot},
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}
