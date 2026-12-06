package router

import (
	"context"
	"testing"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/rs/zerolog"

	pbc "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1/pbcconnect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type projectedCostChild struct {
	pbcconnect.UnimplementedCostSourceServiceHandler

	response *pbc.GetProjectedCostResponse
	err      error
}

func (c projectedCostChild) GetProjectedCost(
	context.Context, *pbc.GetProjectedCostRequest,
) (*pbc.GetProjectedCostResponse, error) {
	return c.response, c.err
}

func TestProjectedCostPreservesChildStatus(t *testing.T) {
	t.Parallel()

	const message = "resource.sku is required"
	detail := &pbc.ErrorDetail{Code: pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE, Message: message}
	connectDetail, err := connectproto.NewErrorDetail(detail)
	require.NoError(t, err)
	childErr := connect.NewError(connect.CodeInvalidArgument, message).WithDetail(connectDetail)

	const region = "us-east-1"
	client := newTestChildClient(t, projectedCostChild{err: childErr})
	router := NewPlugin("test", zerolog.New(zerolog.NewTestWriter(t)), t.TempDir(), true, nil)
	router.registry.children[region] = &ChildProcess{region: region, state: ChildStateReady, client: client}
	_, err = router.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{Provider: "aws", Region: region},
	})
	st, ok := status.FromError(err)
	require.True(t, ok, "child error must carry a gRPC status")
	assert.Equal(t, codes.InvalidArgument, st.Code())
	assert.Equal(t, message, st.Message())
	require.Len(t, st.Details(), 1)
	got, ok := st.Details()[0].(*pbc.ErrorDetail)
	require.True(t, ok, "expected a FinFocus error detail")
	assert.Equal(t, pbc.ErrorCode_ERROR_CODE_INVALID_RESOURCE, got.GetCode())
	assert.Equal(t, message, got.GetMessage())
}

func TestProjectedCostPreservesMetadata(t *testing.T) {
	t.Parallel()

	const region = "us-east-1"
	metadata := map[string]string{
		"pricing_as_of":    "2026-09-11T12:45:44Z",
		"pricing_version":  "20260911124544",
		"defaults_applied": "size=8",
		"estimate_quality": "medium",
	}
	client := newTestChildClient(t, projectedCostChild{
		response: &pbc.GetProjectedCostResponse{Currency: "USD", Metadata: metadata},
	})
	router := NewPlugin("test", zerolog.New(zerolog.NewTestWriter(t)), t.TempDir(), true, nil)
	router.registry.children[region] = &ChildProcess{region: region, state: ChildStateReady, client: client}
	response, err := router.GetProjectedCost(t.Context(), &pbc.GetProjectedCostRequest{
		Resource: &pbc.ResourceDescriptor{Provider: "aws", Region: region},
	})
	require.NoError(t, err)
	assert.Equal(t, metadata, response.GetMetadata())
}
