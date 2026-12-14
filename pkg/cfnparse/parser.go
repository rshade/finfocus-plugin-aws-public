package cfnparse

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	cfnStackResourceType = "AWS::CloudFormation::Stack"
	samTransformName     = "AWS::Serverless-2016-10-31"
)

// Parse parses CloudFormation and supported AWS SAM templates from a validated
// ParseRequest into normalized ResourceDescriptor entries and structured warnings.
func Parse(ctx context.Context, req *pbc.ParseRequest) (*pbc.ParseResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	if err := pluginsdk.ValidateParseRequest(req, Limits()); err != nil {
		return nil, err
	}
	params, err := parseOptions(req.GetOptions())
	if err != nil {
		return nil, err
	}

	docs, err := loadInputDocuments(ctx, req)
	if err != nil {
		return nil, err
	}

	resp := &pbc.ParseResponse{
		Resources: nil,
		Warnings:  nil,
		ExpiresAt: nil,
	}

	cfnMappings := CloudFormationMappings()
	multiFile := len(docs) > 1
	hasRegional := false
	budget := newEvalBudget(ctx)

	for _, doc := range docs {
		emitTransformWarnings(doc, resp)
		evalCtx := newEvalContext(doc, multiFile, params, budget)
		crossRef := buildCrossRefIndex(doc, evalCtx)

		regionalInDoc, evalErr := processDocumentResources(
			doc,
			evalCtx,
			crossRef,
			cfnMappings,
			params[pseudoRegion],
			resp,
		)
		if budget.err != nil {
			return nil, budget.err
		}
		if evalErr != nil {
			return nil, evalErr
		}
		if regionalInDoc {
			hasRegional = true
		}
	}

	if hasRegional && params[pseudoRegion] == "" {
		return nil, status.Errorf(
			codes.InvalidArgument,
			"options.parameters.%s is required when template contains regional resources",
			pseudoRegion,
		)
	}

	if len(resp.GetResources()) == 0 && len(resp.GetWarnings()) == 0 {
		resp.Warnings = append(resp.Warnings, newInfoWarning(
			WarningEmptyTemplate,
			"no supported CloudFormation resources found in input",
			"",
		))
	}

	sortWarnings(resp.GetWarnings())

	if err = pluginsdk.ValidateParseResponse(req, resp); err != nil {
		return nil, status.Errorf(codes.Internal, "parse response validation failed: %v", err)
	}
	return resp, nil
}

func loadInputDocuments(ctx context.Context, req *pbc.ParseRequest) ([]*templateDocument, error) {
	var rawFiles []*pbc.ParseFile
	isPathMode := req.GetRootPath() != ""

	if isPathMode {
		var err error
		rawFiles, err = readRootFiles(ctx, req.GetRootPath(), DefaultMaxInputBytes)
		if err != nil {
			return nil, err
		}
	} else {
		rawFiles = slices.Clone(req.GetFiles().GetFiles())
		sort.Slice(rawFiles, func(i, j int) bool {
			return rawFiles[i].GetPath() < rawFiles[j].GetPath()
		})
	}

	docs := make([]*templateDocument, 0, len(rawFiles))
	for _, f := range rawFiles {
		doc, err := loadTemplateDocument(f.GetPath(), f.GetContent())
		if err != nil {
			if isPathMode && !mayBeTemplate(f.GetContent()) {
				continue
			}
			return nil, err
		}
		if isPathMode && !doc.HasCFNMarker {
			continue
		}
		docs = append(docs, doc)
	}
	return docs, nil
}

// mayBeTemplate reports whether a file that failed to load could still be a
// CloudFormation template. In path mode a file that fails to load is skipped
// as unrelated (a JSON file with comments, a Helm chart) unless it carries a
// marker, so a broken template still fails the request.
func mayBeTemplate(raw []byte) bool {
	return bytes.Contains(raw, []byte("AWSTemplateFormatVersion")) || bytes.Contains(raw, []byte("Resources"))
}

func emitTransformWarnings(doc *templateDocument, resp *pbc.ParseResponse) {
	if !doc.HasTransform {
		return
	}
	if len(doc.TransformNames) == 0 {
		resp.Warnings = append(resp.Warnings, newWarning(
			WarningTransformUnexpanded,
			fmt.Sprintf("template %s declares an unexpanded Transform", doc.Path),
			"",
		))
		return
	}
	for _, name := range doc.TransformNames {
		if name == samTransformName {
			continue
		}
		resp.Warnings = append(resp.Warnings, newWarning(
			WarningTransformUnexpanded,
			fmt.Sprintf("template %s transform %q is not expanded offline", doc.Path, name),
			"",
		))
	}
}

func processDocumentResources(
	doc *templateDocument,
	evalCtx *evalContext,
	crossRef *crossRefIndex,
	cfnMappings map[string]string,
	region string,
	resp *pbc.ParseResponse,
) (bool, error) {
	logicalIDs := make([]string, 0, len(doc.Resources))
	for id := range doc.Resources {
		logicalIDs = append(logicalIDs, id)
	}
	sort.Strings(logicalIDs)

	hasRegional := false
	for _, id := range logicalIDs {
		raw := doc.Resources[id]
		sourceID := formatSourceID(doc.Path, id, evalCtx.multiFile)

		if raw.Condition != "" {
			switch evalCtx.evalCondition(raw.Condition) {
			case condFalse:
				resp.Warnings = append(resp.Warnings, newWarning(
					WarningResourceSkipped,
					fmt.Sprintf("resource %q skipped because condition %q evaluated to false", sourceID, raw.Condition),
					sourceID,
				))
				continue
			case condUnknown:
				resp.Warnings = append(resp.Warnings, newWarning(
					WarningConditionUnresolved,
					fmt.Sprintf(
						"condition %q for resource %q could not be statically evaluated; resource included",
						raw.Condition,
						sourceID,
					),
					sourceID,
				))
			case condTrue:
			}
		}

		if raw.Type == cfnStackResourceType {
			resp.Warnings = append(resp.Warnings, newWarning(
				WarningNestedStackSkipped,
				fmt.Sprintf("nested stack resource %q (%s) is not expanded offline", sourceID, raw.Type),
				sourceID,
			))
			continue
		}

		pulumiType, supported := cfnMappings[raw.Type]
		if !supported {
			resp.Warnings = append(resp.Warnings, newWarning(
				WarningResourceSkipped,
				fmt.Sprintf("unsupported CloudFormation resource type %q skipped", raw.Type),
				sourceID,
			))
			continue
		}

		if isRegionalPulumiType(pulumiType) {
			hasRegional = true
		}

		parsed, err := translateResource(id, raw, pulumiType, evalCtx, doc.Globals, crossRef, sourceID, region)
		if err != nil {
			return false, err
		}
		resp.Resources = append(resp.Resources, parsed)
	}

	return hasRegional, nil
}

func formatSourceID(filePath, logicalID string, multiFile bool) string {
	if multiFile {
		return filePath + ":" + logicalID
	}
	return logicalID
}

func sortWarnings(warnings []*pbc.ParseWarning) {
	sort.Slice(warnings, func(i, j int) bool {
		if warnings[i].GetSourceId() != warnings[j].GetSourceId() {
			return warnings[i].GetSourceId() < warnings[j].GetSourceId()
		}
		if warnings[i].GetCode() != warnings[j].GetCode() {
			return warnings[i].GetCode() < warnings[j].GetCode()
		}
		return warnings[i].GetMessage() < warnings[j].GetMessage()
	})
}
