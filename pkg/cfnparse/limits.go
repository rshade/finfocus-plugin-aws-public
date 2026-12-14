// Package cfnparse parses AWS CloudFormation and SAM templates into normalized
// FinFocus ResourceDescriptor messages without calculating costs or making network calls.
package cfnparse

import (
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
)

const (
	// FormatCFN is the CostParseService format identifier for CloudFormation templates.
	FormatCFN = "cfn"

	// InputModeContent indicates in-memory named file content submission.
	InputModeContent = "content"

	// InputModePath indicates root-confined local directory traversal submission.
	InputModePath = "path"

	// DefaultMaxInputBytes is the advertised raw input byte cap (1 MiB).
	DefaultMaxInputBytes int64 = 1 << 20

	// MaxNestingDepth caps YAML AST nesting depth and recursive intrinsic evaluation.
	MaxNestingDepth = 64

	// MaxExpandedNodes caps total YAML AST nodes visited to mitigate alias expansion bombs.
	MaxExpandedNodes = 100000

	// MaxAliasExpansions caps YAML alias dereferences per template document.
	MaxAliasExpansions = 10000

	// MaxEvalSteps caps intrinsic evaluation steps per request, across every
	// template in it.
	MaxEvalSteps = 1000000

	// MaxEvalBytes caps the bytes intrinsic evaluation may produce per request:
	// every string Fn::Join, Fn::Sub, Fn::Base64, or Fn::Split builds. Parameter
	// defaults and mapping values are evaluated once and shared, so repeating a
	// reference costs nothing, but building new strings from it is charged.
	MaxEvalBytes = 16 << 20
)

// Limits returns the parser's advertised CostParseService limits.
func Limits() *pluginsdk.ParseLimits {
	return &pluginsdk.ParseLimits{
		Formats:       []string{FormatCFN},
		InputModes:    []string{InputModeContent, InputModePath},
		MaxInputBytes: DefaultMaxInputBytes,
	}
}

// ParseMetadata returns the discovery metadata keys advertising CloudFormation parsing.
func ParseMetadata() map[string]string {
	info := &pluginsdk.PluginInfo{}
	pluginsdk.WithParseLimits(
		[]string{FormatCFN},
		[]string{InputModeContent, InputModePath},
		DefaultMaxInputBytes,
	)(info)
	return info.Metadata
}
