package cfnparse

import (
	"math"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

const optionParametersKey = "parameters"

// parseOptions validates and extracts the strict CloudFormation options allowlist.
// Only "parameters" (a map of scalar strings, numbers, or booleans) is accepted.
func parseOptions(opts *structpb.Struct) (map[string]string, error) {
	result := make(map[string]string)
	if opts == nil || len(opts.GetFields()) == 0 {
		return result, nil
	}

	for key, val := range opts.GetFields() {
		if key != optionParametersKey {
			return nil, status.Errorf(codes.InvalidArgument, "options.%s is unknown for %s format", key, FormatCFN)
		}
		if val == nil {
			return nil, status.Errorf(codes.InvalidArgument, "options.%s must be an object", optionParametersKey)
		}
		paramStruct, ok := val.GetKind().(*structpb.Value_StructValue)
		if !ok || paramStruct.StructValue == nil {
			return nil, status.Errorf(codes.InvalidArgument, "options.%s must be an object", optionParametersKey)
		}
		for paramKey, paramVal := range paramStruct.StructValue.GetFields() {
			if paramKey == "" {
				return nil, status.Errorf(
					codes.InvalidArgument,
					"options.%s keys must be non-empty",
					optionParametersKey,
				)
			}
			str, err := scalarOptionString(paramKey, paramVal)
			if err != nil {
				return nil, err
			}
			result[paramKey] = str
		}
	}

	return result, nil
}

func scalarOptionString(paramKey string, val *structpb.Value) (string, error) {
	if val == nil {
		return "", status.Errorf(
			codes.InvalidArgument,
			"options.%s.%s must be a scalar value",
			optionParametersKey,
			paramKey,
		)
	}
	switch kind := val.GetKind().(type) {
	case *structpb.Value_StringValue:
		return kind.StringValue, nil
	case *structpb.Value_NumberValue:
		if math.IsNaN(kind.NumberValue) || math.IsInf(kind.NumberValue, 0) {
			return "", status.Errorf(
				codes.InvalidArgument,
				"options.%s.%s must be a finite number",
				optionParametersKey,
				paramKey,
			)
		}
		return strconv.FormatFloat(kind.NumberValue, 'f', -1, 64), nil
	case *structpb.Value_BoolValue:
		return strconv.FormatBool(kind.BoolValue), nil
	default:
		return "", status.Errorf(
			codes.InvalidArgument,
			"options.%s.%s must be a string, number, or boolean",
			optionParametersKey,
			paramKey,
		)
	}
}
