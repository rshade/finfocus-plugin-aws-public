package cfnparse

import (
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

const (
	// WarningResourceSkipped indicates an unsupported or false-condition resource was skipped.
	WarningResourceSkipped = "resource_skipped"

	// WarningConditionUnresolved indicates a resource's Condition could not be statically evaluated.
	WarningConditionUnresolved = "condition_unresolved"

	// WarningNestedStackSkipped indicates an AWS::CloudFormation::Stack resource was skipped.
	WarningNestedStackSkipped = "nested_stack_skipped"

	// WarningTransformUnexpanded indicates an unexpanded template Transform or macro was encountered.
	WarningTransformUnexpanded = "transform_unexpanded"

	// WarningEmptyTemplate indicates a valid template input yielded zero priceable resources.
	WarningEmptyTemplate = "empty_template"
)

func newWarning(code, message, sourceID string) *pbc.ParseWarning {
	return &pbc.ParseWarning{
		Severity: pbc.ParseWarningSeverity_PARSE_WARNING_SEVERITY_WARNING,
		Code:     code,
		Message:  message,
		SourceId: sourceID,
	}
}

func newInfoWarning(code, message, sourceID string) *pbc.ParseWarning {
	return &pbc.ParseWarning{
		Severity: pbc.ParseWarningSeverity_PARSE_WARNING_SEVERITY_INFO,
		Code:     code,
		Message:  message,
		SourceId: sourceID,
	}
}
