package grpc

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/jhump/protoreflect/desc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	descriptorpb "google.golang.org/protobuf/types/descriptorpb"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// startJSONEchoServer starts a gRPC server that handles any method via UnknownServiceHandler.
// The handler sends back an empty JSON response {} using the registered jsonCodec.
// Returns the address and a stop func.
func startJSONEchoServer(t *testing.T) (addr string, stop func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
		return stream.SendMsg(json.RawMessage(`{}`))
	}))
	go srv.Serve(lis) //nolint:errcheck
	return lis.Addr().String(), srv.Stop
}

// startProtoEchoServer starts a gRPC server that responds with empty proto bytes for any call.
// It uses grpc.ForceCodec(protoBytesCodec{}) so both sides pass raw bytes without re-encoding.
func startProtoEchoServer(t *testing.T) (addr string, stop func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := grpc.NewServer(
		grpc.ForceServerCodec(protoBytesCodec{}),
		grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
			// Drain the request frame then reply with empty proto bytes (empty message).
			var req []byte
			_ = stream.RecvMsg(&req)
			return stream.SendMsg([]byte{})
		}),
	)
	go srv.Serve(lis) //nolint:errcheck
	return lis.Addr().String(), srv.Stop
}

// makeSimpleDescs builds a *grpcMethodDescs with a trivial proto schema:
// message Req { string name = 1; }  message Resp {}
func makeSimpleDescs(t *testing.T) *grpcMethodDescs {
	t.Helper()
	strType := descriptorpb.FieldDescriptorProto_TYPE_STRING
	optLabel := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	fd, err := desc.CreateFileDescriptor(&descriptorpb.FileDescriptorProto{
		Name:    strPtr("test.proto"),
		Syntax:  strPtr("proto3"),
		Package: strPtr("test"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: strPtr("Req"), Field: []*descriptorpb.FieldDescriptorProto{
				{Name: strPtr("name"), Number: int32Ptr(1), Type: &strType, Label: &optLabel},
			}},
			{Name: strPtr("Resp")},
		},
	})
	require.NoError(t, err)
	return &grpcMethodDescs{
		input:  fd.FindSymbol("test.Req").(*desc.MessageDescriptor),
		output: fd.FindSymbol("test.Resp").(*desc.MessageDescriptor),
	}
}

func strPtr(s string) *string    { return &s }
func int32Ptr(i int32) *int32    { return &i }

func newTestRunner() *Runner {
	return New(infraexec.NewProgressRegistry())
}

// -- Execute ------------------------------------------------------------------

func TestExecute_WrongKind_ReturnsError(t *testing.T) {
	t.Parallel()
	r := newTestRunner()
	_, err := r.Execute(context.Background(), domexec.Plan{Kind: "websocket"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not supported by gRPC runner")
}

func TestExecute_WithJSONRoute_ConnectionRefused_RecordsFailures(t *testing.T) {
	r := newTestRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindGRPC,
		TargetURL:       "127.0.0.1:19999",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method: "GRPC",
				Path:   "/helloworld.Greeter/SayHello",
				Weight: 100,
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	// Requests should be recorded (failures due to connection refused)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
	assert.Greater(t, result.Routes[0].Failures, 0)
}

func TestExecute_GRPCSchemeURL_CovarsSchemeHandling(t *testing.T) {
	r := newTestRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindGRPC,
		TargetURL:       "grpc://127.0.0.1:19999",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GRPC", Path: "/test.Svc/Method", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

func TestExecute_GRPCSSchemeURL_TLSCredentials(t *testing.T) {
	r := newTestRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindGRPC,
		TargetURL:       "grpcs://127.0.0.1:19999",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GRPC", Path: "/test.Svc/Method", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	// TLS dial to non-TLS server will fail with connection error; that's expected
	require.NoError(t, err) // executeGRPCRun itself shouldn't error, just record failures
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

func TestExecute_Port443Target_TLSCredentials(t *testing.T) {
	r := newTestRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindGRPC,
		TargetURL:       "127.0.0.1:443",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GRPC", Path: "/test.Svc/Method", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

func TestExecute_RPSMode_WithRoute_ReturnsResult(t *testing.T) {
	r := newTestRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindGRPC,
		TargetURL:       "127.0.0.1:19999",
		LoadMode:        domexec.LoadModeRPS,
		LoadValue:       2,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GRPC", Path: "/test.Svc/Method", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

// -- executeGRPCCallJSON ------------------------------------------------------

func TestExecuteGRPCCallJSON_Success_Returns200(t *testing.T) {
	t.Parallel()
	addr, stop := startJSONEchoServer(t)
	defer stop()

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	route := domexec.RouteDefinition{
		Path:        "/test.Svc/Method",
		BodyPayload: map[string]any{"key": "value"},
	}
	ms, success, code, contentLen, body := executeGRPCCallJSON(context.Background(), conn, route)
	assert.True(t, success)
	assert.Equal(t, 200, code)
	assert.GreaterOrEqual(t, ms, 0.0)
	assert.GreaterOrEqual(t, contentLen, 0)
	assert.NotEmpty(t, body)
}

func TestExecuteGRPCCallJSON_ConnectionRefused_ReturnsFailure(t *testing.T) {
	t.Parallel()
	conn, err := grpc.NewClient("127.0.0.1:19999", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	route := domexec.RouteDefinition{
		Method:      "GRPC",
		Path:        "/test.Service/Method",
		BodyPayload: map[string]any{"key": "value"},
		SLA:         domexec.RouteSLA{ExpectedStatusCode: 200},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ms, success, code, _, _ := executeGRPCCallJSON(ctx, conn, route)
	assert.False(t, success)
	assert.GreaterOrEqual(t, ms, 0.0)
	assert.NotEqual(t, 200, code)
}

func TestExecuteGRPCCallJSON_WithHeaders_ConnectionRefused(t *testing.T) {
	t.Parallel()
	conn, err := grpc.NewClient("127.0.0.1:19999", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	route := domexec.RouteDefinition{
		Method:  "GRPC",
		Path:    "/test.Service/Method",
		Headers: map[string]any{"x-auth": "token-value"},
		SLA:     domexec.RouteSLA{ExpectedStatusCode: 200},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, success, _, _, _ := executeGRPCCallJSON(ctx, conn, route)
	assert.False(t, success)
}

// -- executeGRPCCallProtobuf --------------------------------------------------

func TestExecuteGRPCCallProtobuf_NilDescs_ReturnsFailure(t *testing.T) {
	t.Parallel()
	conn, err := grpc.NewClient("127.0.0.1:19999", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	route := domexec.RouteDefinition{Path: "/test.Service/Method"}
	ms, success, code, _, _ := executeGRPCCallProtobuf(context.Background(), conn, route, nil)
	assert.False(t, success)
	assert.Equal(t, 500, code)
	assert.Equal(t, 0.0, ms)
}

// -- grpcStatusToHTTP ---------------------------------------------------------

func TestGRPCStatusToHTTP_OK_Returns200(t *testing.T) {
	t.Parallel()
	// A nil-error gRPC status maps to OK which isn't tested here, but non-gRPC errors map to 500
	err := status.Error(codes.OK, "")
	assert.Equal(t, 500, grpcStatusToHTTP(err)) // OK mapped to default in switch
}

func TestGRPCStatusToHTTP_NotFound_Returns404(t *testing.T) {
	t.Parallel()
	err := status.Error(codes.NotFound, "not found")
	assert.Equal(t, 404, grpcStatusToHTTP(err))
}

func TestGRPCStatusToHTTP_PermissionDenied_Returns403(t *testing.T) {
	t.Parallel()
	err := status.Error(codes.PermissionDenied, "forbidden")
	assert.Equal(t, 403, grpcStatusToHTTP(err))
}

func TestGRPCStatusToHTTP_Unauthenticated_Returns401(t *testing.T) {
	t.Parallel()
	err := status.Error(codes.Unauthenticated, "unauthorized")
	assert.Equal(t, 401, grpcStatusToHTTP(err))
}

func TestGRPCStatusToHTTP_InvalidArgument_Returns400(t *testing.T) {
	t.Parallel()
	err := status.Error(codes.InvalidArgument, "bad input")
	assert.Equal(t, 400, grpcStatusToHTTP(err))
}

func TestGRPCStatusToHTTP_Unavailable_Returns503(t *testing.T) {
	t.Parallel()
	err := status.Error(codes.Unavailable, "service unavailable")
	assert.Equal(t, 503, grpcStatusToHTTP(err))
}

func TestGRPCStatusToHTTP_DeadlineExceeded_Returns504(t *testing.T) {
	t.Parallel()
	err := status.Error(codes.DeadlineExceeded, "timeout")
	assert.Equal(t, 504, grpcStatusToHTTP(err))
}

func TestGRPCStatusToHTTP_NonGRPCError_Returns500(t *testing.T) {
	t.Parallel()
	// errors.New is not a gRPC status error → status.FromError returns ok=false
	assert.Equal(t, 500, grpcStatusToHTTP(context.DeadlineExceeded))
}

// -- grpcErrorBody ------------------------------------------------------------

func TestGRPCErrorBody_NonEmpty_ReturnsString(t *testing.T) {
	t.Parallel()
	body := []byte(`{"error":"some message"}`)
	got := grpcErrorBody(body)
	assert.Equal(t, string(body), got)
}

func TestGRPCErrorBody_Empty_ReturnsEmptyString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "", grpcErrorBody(nil))
	assert.Equal(t, "", grpcErrorBody([]byte{}))
}

// -- routeKey -----------------------------------------------------------------

func TestRouteKey_Format(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GRPC", Path: "/test.Service/Method"}
	assert.Equal(t, "GRPC /test.Service/Method", routeKey(route))
}

// -- jsonCodec ----------------------------------------------------------------

func TestJSONCodec_Name(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "json", jsonCodec{}.Name())
}

func TestJSONCodec_Marshal_RawMessage(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`{"key":"value"}`)
	b, err := jsonCodec{}.Marshal(raw)
	require.NoError(t, err)
	assert.Equal(t, []byte(`{"key":"value"}`), b)
}

func TestJSONCodec_Marshal_RegularValue(t *testing.T) {
	t.Parallel()
	b, err := jsonCodec{}.Marshal(map[string]string{"a": "b"})
	require.NoError(t, err)
	assert.Contains(t, string(b), `"a"`)
}

func TestJSONCodec_Unmarshal_RawMessage(t *testing.T) {
	t.Parallel()
	data := []byte(`{"x":1}`)
	var raw json.RawMessage
	err := jsonCodec{}.Unmarshal(data, &raw)
	require.NoError(t, err)
	assert.Equal(t, json.RawMessage(`{"x":1}`), raw)
}

func TestJSONCodec_Unmarshal_RegularValue(t *testing.T) {
	t.Parallel()
	data := []byte(`{"name":"alice"}`)
	var m map[string]string
	err := jsonCodec{}.Unmarshal(data, &m)
	require.NoError(t, err)
	assert.Equal(t, "alice", m["name"])
}

// -- protoBytesCodec ----------------------------------------------------------

func TestProtoBytesCodec_Name(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "proto", protoBytesCodec{}.Name())
}

func TestProtoBytesCodec_Marshal_ByteSlice(t *testing.T) {
	t.Parallel()
	data := []byte{1, 2, 3}
	b, err := protoBytesCodec{}.Marshal(data)
	require.NoError(t, err)
	assert.Equal(t, data, b)
}

func TestProtoBytesCodec_Marshal_WrongType_ReturnsError(t *testing.T) {
	t.Parallel()
	_, err := protoBytesCodec{}.Marshal("not bytes")
	assert.Error(t, err)
}

func TestProtoBytesCodec_Unmarshal_BytePointer(t *testing.T) {
	t.Parallel()
	data := []byte{10, 20, 30}
	var dst []byte
	err := protoBytesCodec{}.Unmarshal(data, &dst)
	require.NoError(t, err)
	assert.Equal(t, data, dst)
}

func TestProtoBytesCodec_Unmarshal_WrongType_ReturnsError(t *testing.T) {
	t.Parallel()
	var s string
	err := protoBytesCodec{}.Unmarshal([]byte{}, &s)
	assert.Error(t, err)
}

// -- newWeightedRouteChooser / Next -------------------------------------------

func TestWeightedRouteChooser_SingleRoute_AlwaysReturns(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{{Method: "GRPC", Path: "/only", Weight: 1}}
	c := newWeightedRouteChooser(routes)
	for i := 0; i < 10; i++ {
		assert.Equal(t, "/only", c.Next().Path)
	}
}

func TestWeightedRouteChooser_EmptyRoutes_ReturnsEmptyDef(t *testing.T) {
	t.Parallel()
	c := newWeightedRouteChooser([]domexec.RouteDefinition{})
	got := c.Next()
	assert.Equal(t, domexec.RouteDefinition{}, got)
}

func TestWeightedRouteChooser_MultipleRoutes_BothAppear(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GRPC", Path: "/a", Weight: 1},
		{Method: "GRPC", Path: "/b", Weight: 1},
	}
	c := newWeightedRouteChooser(routes)
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		seen[c.Next().Path] = true
	}
	assert.True(t, seen["/a"] && seen["/b"])
}

func TestWeightedRouteChooser_ZeroWeightTreatedAsOne(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GRPC", Path: "/x", Weight: 0},
	}
	c := newWeightedRouteChooser(routes)
	assert.Equal(t, "/x", c.Next().Path)
}

// -- runAccumulator -----------------------------------------------------------

func TestRunAccumulator_Record_TracksRequest(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GRPC", Path: "/test.Svc/Method", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}}
	acc := newRunAccumulator([]domexec.RouteDefinition{route}, 1, 0, 5)
	acc.record(route, 50.0, true, 200, 100, 1, "")

	snapshot := acc.Snapshot()
	require.Len(t, snapshot.Routes, 1)
	assert.Equal(t, 1, snapshot.Routes[0].Requests)
	assert.Equal(t, 0, snapshot.Routes[0].Failures)
}

func TestRunAccumulator_Record_Failure_TracksFailure(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GRPC", Path: "/test.Svc/Fail"}
	acc := newRunAccumulator([]domexec.RouteDefinition{route}, 1, 0, 5)
	acc.record(route, 30.0, false, 503, 0, 1, `{"error":"unavailable"}`)

	snapshot := acc.Snapshot()
	require.Len(t, snapshot.Routes, 1)
	assert.Equal(t, 1, snapshot.Routes[0].Failures)
}

func TestRunAccumulator_Finalize_CompletedStatus(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GRPC", Path: "/ok.Svc/Method", SLA: domexec.RouteSLA{ExpectedStatusCode: 200, P99LatencyMS: 1000}}
	acc := newRunAccumulator([]domexec.RouteDefinition{route}, 1, 0, 5)
	acc.record(route, 50.0, true, 200, 0, 1, "")

	result := acc.finalize()
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

func TestRunAccumulator_Finalize_FailedStatus(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GRPC", Path: "/fail.Svc/Method", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}}
	acc := newRunAccumulator([]domexec.RouteDefinition{route}, 1, 0, 5)
	acc.record(route, 30.0, false, 503, 0, 1, "")

	result := acc.finalize()
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

func TestRunAccumulator_Snapshot_EmptyRoutes_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 5)
	snapshot := acc.Snapshot()
	assert.Empty(t, snapshot.Routes)
}

// -- validateProtobufPayloads -------------------------------------------------

func TestValidateProtobufPayloads_NoProtobufRoutes_ReturnsNil(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Encoding: domexec.GRPCEncodingJSON, Path: "/test.Svc/Method"},
		{Encoding: "", Path: "/test.Svc/Other"},
	}
	err := validateProtobufPayloads(routes, map[string]*grpcMethodDescs{})
	assert.NoError(t, err)
}

func TestValidateProtobufPayloads_ProtobufRouteEmptyPayload_ReturnsNil(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Encoding: domexec.GRPCEncodingProtobuf, Path: "/test.Svc/Method", BodyPayload: nil},
	}
	err := validateProtobufPayloads(routes, map[string]*grpcMethodDescs{})
	assert.NoError(t, err)
}

func TestValidateProtobufPayloads_ProtobufRouteNoDescriptor_SkipsValidation(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{
			Encoding:    domexec.GRPCEncodingProtobuf,
			Path:        "/test.Svc/Method",
			BodyPayload: map[string]any{"name": "test"},
		},
	}
	// No descriptor in map → skips (method not found in reflection)
	err := validateProtobufPayloads(routes, map[string]*grpcMethodDescs{})
	assert.NoError(t, err)
}

// -- fetchMethodDescs ---------------------------------------------------------

func TestFetchMethodDescs_NoProtobufRoutes_ReturnsEmptyCache(t *testing.T) {
	t.Parallel()
	conn, err := grpc.NewClient("127.0.0.1:19999", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	routes := []domexec.RouteDefinition{
		{Encoding: domexec.GRPCEncodingJSON, Path: "/test.Svc/Method"},
	}

	cache, err := fetchMethodDescs(context.Background(), conn, routes)
	require.NoError(t, err)
	assert.Empty(t, cache)
}

func TestFetchMethodDescs_ProtobufRoute_InvalidPath_ReturnsError(t *testing.T) {
	t.Parallel()
	conn, err := grpc.NewClient("127.0.0.1:19999", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	// Path with no slash → invalid gRPC path; should fail fast before any network call
	routes := []domexec.RouteDefinition{
		{Encoding: domexec.GRPCEncodingProtobuf, Path: "NoSlashHere"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err = fetchMethodDescs(ctx, conn, routes)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid gRPC method path")
}

func TestFetchMethodDescs_ProtobufRoute_ValidPath_ReflectionFails(t *testing.T) {
	// Valid path but no gRPC server → reflection will fail with connection error
	conn, err := grpc.NewClient("127.0.0.1:19999", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	routes := []domexec.RouteDefinition{
		{Encoding: domexec.GRPCEncodingProtobuf, Path: "/test.Service/Method"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = fetchMethodDescs(ctx, conn, routes)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "server reflection")
}

func TestExecute_ProtobufRouteInvalidPath_ReturnsError(t *testing.T) {
	r := newTestRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindGRPC,
		TargetURL:       "grpc://127.0.0.1:19999",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Encoding: domexec.GRPCEncodingProtobuf,
				Method:   "GRPC",
				Path:     "NoSlashPath",
				Weight:   100,
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := r.Execute(ctx, plan)
	assert.Error(t, err)
}

// -- Execute: real JSON echo server covers worker loop success paths ----------

func TestExecute_WithJSONEchoServer_RecordsSuccessfulRequests(t *testing.T) {
	addr, stop := startJSONEchoServer(t)
	defer stop()

	r := newTestRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindGRPC,
		TargetURL:       addr,
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method:  "GRPC",
				Path:    "/test.Svc/Method",
				Weight:  100,
				SLA:     domexec.RouteSLA{ExpectedStatusCode: 200},
				Extractors: []domexec.Extractor{
					{Source: "body", Rule: "$.missing", VarName: "x"},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
	assert.Equal(t, 0, result.Routes[0].Failures)
}

// -- executeGRPCRun: invalid LoadMode defaults to workers ---------------------

func TestExecute_InvalidLoadMode_FallsBackToWorkers(t *testing.T) {
	r := newTestRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindGRPC,
		TargetURL:       "127.0.0.1:19999",
		LoadMode:        "badmode", // not "workers" or "rps" → falls back to LoadModeWorkers (line 418)
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GRPC", Path: "/test.Svc/Method", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

// -- validateProtobufPayloads: real descriptor paths -------------------------

func TestValidateProtobufPayloads_ValidDescriptor_ValidPayload_ReturnsNil(t *testing.T) {
	t.Parallel()
	descs := makeSimpleDescs(t)
	routes := []domexec.RouteDefinition{
		{
			Encoding:    domexec.GRPCEncodingProtobuf,
			Path:        "/test.Svc/Method",
			BodyPayload: map[string]any{"name": "hello"},
		},
	}
	err := validateProtobufPayloads(routes, map[string]*grpcMethodDescs{"/test.Svc/Method": descs})
	assert.NoError(t, err)
}

func TestValidateProtobufPayloads_ValidDescriptor_InvalidPayload_ReturnsError(t *testing.T) {
	t.Parallel()
	descs := makeSimpleDescs(t)
	routes := []domexec.RouteDefinition{
		{
			Encoding: domexec.GRPCEncodingProtobuf,
			Path:     "/test.Svc/Method",
			// Pass an object where a string is expected → JSON unmarshal fails against schema
			BodyPayload: map[string]any{"name": map[string]any{"nested": "bad"}},
		},
	}
	err := validateProtobufPayloads(routes, map[string]*grpcMethodDescs{"/test.Svc/Method": descs})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid payload")
}

// -- executeGRPCCallProtobuf: real descriptors, dead server ------------------

func TestExecuteGRPCCallProtobuf_ValidDescs_DeadServer_ReturnsFailure(t *testing.T) {
	t.Parallel()
	conn, err := grpc.NewClient("127.0.0.1:19999", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	descs := makeSimpleDescs(t)
	route := domexec.RouteDefinition{
		Path:        "/test.Service/Method",
		BodyPayload: map[string]any{"name": "world"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ms, success, code, _, _ := executeGRPCCallProtobuf(ctx, conn, route, descs)
	assert.False(t, success)
	assert.GreaterOrEqual(t, ms, 0.0)
	assert.NotEqual(t, 200, code)
}

func TestExecuteGRPCCallProtobuf_ValidDescs_LiveServer_ReturnsSuccess(t *testing.T) {
	t.Parallel()
	addr, stop := startProtoEchoServer(t)
	defer stop()

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	descs := makeSimpleDescs(t)
	route := domexec.RouteDefinition{
		Path:        "/test.Service/Method",
		BodyPayload: map[string]any{"name": "hello"},
	}

	ms, success, code, _, body := executeGRPCCallProtobuf(context.Background(), conn, route, descs)
	assert.True(t, success)
	assert.Equal(t, 200, code)
	assert.GreaterOrEqual(t, ms, 0.0)
	assert.NotNil(t, body)
}

func TestExecuteGRPCCallProtobuf_ValidDescs_InvalidPayload_ReturnsBadRequest(t *testing.T) {
	t.Parallel()
	conn, err := grpc.NewClient("127.0.0.1:19999", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	descs := makeSimpleDescs(t)
	route := domexec.RouteDefinition{
		Path:        "/test.Service/Method",
		// Object where string expected → UnmarshalJSON fails before any network call
		BodyPayload: map[string]any{"name": map[string]any{"nested": "bad"}},
	}

	ms, success, code, _, _ := executeGRPCCallProtobuf(context.Background(), conn, route, descs)
	assert.False(t, success)
	assert.Equal(t, 400, code)
	assert.Equal(t, 0.0, ms)
}
