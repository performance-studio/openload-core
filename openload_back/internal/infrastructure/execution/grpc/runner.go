package grpc

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/dynamic"
	"github.com/jhump/protoreflect/grpcreflect"
	"golang.org/x/time/rate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/metadata"
	reflpb "google.golang.org/grpc/reflection/grpc_reflection_v1alpha"
	"google.golang.org/grpc/status"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	seqpkg "openload-backend/internal/infrastructure/execution/sequence"
)

// jsonCodec passes JSON bytes through gRPC without protobuf encoding.
// For servers with JSON transcoding (grpc-gateway, Envoy, custom JSON codec).
func init() {
	encoding.RegisterCodec(jsonCodec{})
}

type jsonCodec struct{}

func (jsonCodec) Name() string { return "json" }

func (jsonCodec) Marshal(v any) ([]byte, error) {
	if b, ok := v.(json.RawMessage); ok {
		return b, nil
	}
	return json.Marshal(v)
}

func (jsonCodec) Unmarshal(data []byte, v any) error {
	if b, ok := v.(*json.RawMessage); ok {
		*b = append(json.RawMessage(nil), data...)
		return nil
	}
	return json.Unmarshal(data, v)
}

// protoBytesCodec passes raw proto-encoded bytes through without re-encoding.
// Used with protobuf reflection mode: we marshal/unmarshal manually via dynamic.Message,
// then hand raw bytes to this codec so gRPC sends them with the correct content-type.
type protoBytesCodec struct{}

func (protoBytesCodec) Name() string { return "proto" }

func (protoBytesCodec) Marshal(v any) ([]byte, error) {
	if b, ok := v.([]byte); ok {
		return b, nil
	}
	return nil, fmt.Errorf("protoBytesCodec: expected []byte, got %T", v)
}

func (protoBytesCodec) Unmarshal(data []byte, v any) error {
	if bp, ok := v.(*[]byte); ok {
		*bp = append((*bp)[:0], data...)
		return nil
	}
	return fmt.Errorf("protoBytesCodec: expected *[]byte, got %T", v)
}

type Runner struct {
	progressRegistry *infraexec.ProgressRegistry
}

func New(reg *infraexec.ProgressRegistry) *Runner {
	return &Runner{progressRegistry: reg}
}

func (r *Runner) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	if plan.Kind != domexec.KindGRPC {
		return domexec.Result{}, fmt.Errorf("protocol %q not supported by gRPC runner", plan.Kind)
	}
	return r.executeGRPCRun(ctx, plan)
}

// Reservoir sizes match the HTTP runner to keep percentile accuracy consistent.
const grpcRouteReservoirSize = 10_000
const grpcHistoryReservoirSize = 500

// ── Accumulator ──────────────────────────────────────────────────────────────

type routeAccumulator struct {
	Method           string
	Path             string
	ScenarioRole     string
	Requests         int
	Failures         int
	ResponseTimes    *infraexec.Reservoir
	PassResponseTimes *infraexec.Reservoir
	FailResponseTimes *infraexec.Reservoir
	ContentSizeTotal int64
	SLA              domexec.RouteSLA
}

func newRouteAccumulator(method, path string, sla domexec.RouteSLA) *routeAccumulator {
	return &routeAccumulator{
		Method:            method,
		Path:              path,
		SLA:               sla,
		ResponseTimes:     infraexec.NewReservoir(grpcRouteReservoirSize),
		PassResponseTimes: infraexec.NewReservoir(grpcRouteReservoirSize),
		FailResponseTimes: infraexec.NewReservoir(grpcRouteReservoirSize),
	}
}

type historyAccumulator struct {
	Timestamp         int
	UserCount         int
	Requests          int
	Failures          int
	ResponseTimes     *infraexec.Reservoir
	PassResponseTimes *infraexec.Reservoir
	FailResponseTimes *infraexec.Reservoir
}

func newHistoryAccumulator(ts int) *historyAccumulator {
	return &historyAccumulator{
		Timestamp:         ts,
		ResponseTimes:     infraexec.NewReservoir(grpcHistoryReservoirSize),
		PassResponseTimes: infraexec.NewReservoir(grpcHistoryReservoirSize),
		FailResponseTimes: infraexec.NewReservoir(grpcHistoryReservoirSize),
	}
}

type runAccumulator struct {
	mu          sync.Mutex
	startedAt   time.Time
	durationSec int
	rampUpSec   int
	workers     int
	routes      map[string]*routeAccumulator
	history     map[int]*historyAccumulator
	errors      []domexec.ErrorEvent
}

func newRunAccumulator(routes []domexec.RouteDefinition, workers, rampUpSec, durationSec int) *runAccumulator {
	result := &runAccumulator{
		startedAt:   time.Now(),
		durationSec: durationSec,
		rampUpSec:   rampUpSec,
		workers:     workers,
		routes:      make(map[string]*routeAccumulator, len(routes)),
		history:     make(map[int]*historyAccumulator, durationSec),
	}
	for _, route := range routes {
		key := routeKey(route)
		result.routes[key] = newRouteAccumulator(route.Method, route.Path, route.SLA)
	}
	return result
}

func (a *runAccumulator) record(route domexec.RouteDefinition, responseTimeMS float64, success bool, statusCode, contentLength, activeUsers int, responseBody string) {
	elapsed := time.Since(a.startedAt).Seconds()
	ts := math.Floor(elapsed) + 1
	if ts < 1 {
		ts = 1
	}
	if ts > float64(a.durationSec) {
		ts = float64(a.durationSec)
	}

	key := routeKey(route)
	a.mu.Lock()
	defer a.mu.Unlock()

	routeMetrics := a.routes[key]
	routeMetrics.Requests++
	routeMetrics.ResponseTimes.Add(responseTimeMS)
	routeMetrics.ContentSizeTotal += int64(contentLength)
	if !success {
		routeMetrics.Failures++
		routeMetrics.FailResponseTimes.Add(responseTimeMS)
		reqBody := ""
		if b, err := json.Marshal(route.BodyPayload); err == nil {
			reqBody = string(b)
		}
		a.errors = append(a.errors, domexec.ErrorEvent{
			Timestamp:      float64(int(ts)),
			Method:         route.Method,
			Path:           route.Path,
			StatusCode:     statusCode,
			ResponseTimeMS: responseTimeMS,
			RequestHeaders: "",
			QueryParams:    "",
			RequestBody:    reqBody,
			ResponseBody:   responseBody,
		})
	} else {
		routeMetrics.PassResponseTimes.Add(responseTimeMS)
	}

	tsInt := int(ts)
	bucket, ok := a.history[tsInt]
	if !ok {
		bucket = newHistoryAccumulator(tsInt)
		a.history[tsInt] = bucket
	}
	bucket.Requests++
	bucket.ResponseTimes.Add(responseTimeMS)
	if !success {
		bucket.Failures++
		bucket.FailResponseTimes.Add(responseTimeMS)
	} else {
		bucket.PassResponseTimes.Add(responseTimeMS)
	}
	if activeUsers > bucket.UserCount {
		bucket.UserCount = activeUsers
	}
}

func (a *runAccumulator) Snapshot() domexec.RunSnapshot {
	a.mu.Lock()
	elapsed := int(time.Since(a.startedAt).Seconds())

	routeInputs := make([]infraexec.RouteSnapshotInput, 0, len(a.routes))
	for _, r := range a.routes {
		routeInputs = append(routeInputs, infraexec.RouteSnapshotInput{
			Method:          r.Method,
			Path:            r.Path,
			Requests:        r.Requests,
			Failures:        r.Failures,
			ResponseTimesMS: append([]float64(nil), r.ResponseTimes.Data()...),
		})
	}
	historyBuckets := make(map[int]*infraexec.HistoryBucketInput, len(a.history))
	for ts, b := range a.history {
		historyBuckets[ts] = &infraexec.HistoryBucketInput{
			UserCount:           b.UserCount,
			Requests:            b.Requests,
			Failures:            b.Failures,
			ResponseTimesMS:     append([]float64(nil), b.ResponseTimes.Data()...),
			PassResponseTimesMS: append([]float64(nil), b.PassResponseTimes.Data()...),
			FailResponseTimesMS: append([]float64(nil), b.FailResponseTimes.Data()...),
		}
	}
	a.mu.Unlock()

	return infraexec.BuildSnapshot(elapsed, a.durationSec, routeInputs, historyBuckets)
}

func (a *runAccumulator) finalize() domexec.Result {
	a.mu.Lock()
	defer a.mu.Unlock()

	failed := false
	slaPassed := 0
	slaFailed := 0

	routeKeys := make([]string, 0, len(a.routes))
	for key := range a.routes {
		routeKeys = append(routeKeys, key)
	}
	slices.Sort(routeKeys)

	routes := make([]domexec.RouteResult, 0, len(a.routes))
	for _, key := range routeKeys {
		metrics := a.routes[key]

		respData := metrics.ResponseTimes.Data()
		p99 := infraexec.Percentile(respData, 99)
		routes = append(routes, domexec.RouteResult{
			Method:              metrics.Method,
			Path:                metrics.Path,
			ScenarioRole:        metrics.ScenarioRole,
			Requests:            metrics.Requests,
			Failures:            metrics.Failures,
			ResponseTimesMS:     respData,
			PassResponseTimesMS: metrics.PassResponseTimes.Data(),
			FailResponseTimesMS: metrics.FailResponseTimes.Data(),
			ContentSizeBytes:    metrics.ContentSizeTotal,
			SLA:                 metrics.SLA,
		})

		// P99LatencyMS==0 means no latency SLA is set; skip the latency check (only failures matter).
		latencyOK := metrics.SLA.P99LatencyMS == 0 || p99 <= float64(metrics.SLA.P99LatencyMS)
		ok := metrics.Requests > 0 && metrics.Failures == 0 && latencyOK
		if ok {
			slaPassed++
		} else {
			slaFailed++
			failed = true
		}
	}

	historyKeys := make([]int, 0, len(a.history))
	for ts := range a.history {
		historyKeys = append(historyKeys, ts)
	}
	slices.Sort(historyKeys)

	history := make([]domexec.HistoryPoint, 0, len(historyKeys))
	for _, ts := range historyKeys {
		b := a.history[ts]
		history = append(history, domexec.HistoryPoint{
			Timestamp:           ts,
			UserCount:           b.UserCount,
			Requests:            b.Requests,
			Failures:            b.Failures,
			ResponseTimesMS:     b.ResponseTimes.Data(),
			PassResponseTimesMS: b.PassResponseTimes.Data(),
			FailResponseTimesMS: b.FailResponseTimes.Data(),
		})
	}

	statusStr := domanalytics.RunStatusCompleted
	if failed {
		statusStr = domanalytics.RunStatusFailed
	}
	return domexec.Result{
		Status:      statusStr,
		Routes:      routes,
		History:     history,
		ErrorEvents: a.errors,
		SLAPassed:   slaPassed,
		SLAFailed:   slaFailed,
	}
}

// ── Protobuf reflection ───────────────────────────────────────────────────────

type grpcMethodDescs struct {
	input  *desc.MessageDescriptor
	output *desc.MessageDescriptor
}

// fetchMethodDescs connects to the gRPC server reflection service and pre-fetches
// protobuf message descriptors for every route with Encoding=="protobuf".
// Called once before workers start; workers then use the cached descriptors.
func fetchMethodDescs(ctx context.Context, conn *grpc.ClientConn, routes []domexec.RouteDefinition) (map[string]*grpcMethodDescs, error) {
	cache := make(map[string]*grpcMethodDescs)

	needsReflection := false
	for _, r := range routes {
		if r.Encoding == domexec.GRPCEncodingProtobuf {
			needsReflection = true
			break
		}
	}
	if !needsReflection {
		return cache, nil
	}

	refCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	refCli := grpcreflect.NewClientV1Alpha(refCtx, reflpb.NewServerReflectionClient(conn))
	defer refCli.Reset()

	for _, route := range routes {
		if route.Encoding != domexec.GRPCEncodingProtobuf || cache[route.Path] != nil {
			continue
		}

		fullPath := strings.TrimPrefix(route.Path, "/")
		slashIdx := strings.LastIndex(fullPath, "/")
		if slashIdx < 0 {
			return nil, fmt.Errorf("invalid gRPC method path %q — expected /Service/Method", route.Path)
		}
		serviceName := fullPath[:slashIdx]
		methodName := fullPath[slashIdx+1:]

		fd, err := refCli.FileContainingSymbol(serviceName)
		if err != nil {
			return nil, fmt.Errorf("server reflection for %q failed: %w (is reflection enabled on the server?)", serviceName, err)
		}

		var svcDesc *desc.ServiceDescriptor
		for _, svc := range fd.GetServices() {
			if svc.GetFullyQualifiedName() == serviceName {
				svcDesc = svc
				break
			}
		}
		if svcDesc == nil {
			return nil, fmt.Errorf("service %q not found in reflection response", serviceName)
		}

		mDesc := svcDesc.FindMethodByName(methodName)
		if mDesc == nil {
			return nil, fmt.Errorf("method %q not found in service %q", methodName, serviceName)
		}

		cache[route.Path] = &grpcMethodDescs{
			input:  mDesc.GetInputType(),
			output: mDesc.GetOutputType(),
		}
	}

	return cache, nil
}

// ── Execution ────────────────────────────────────────────────────────────────

func (r *Runner) executeGRPCRun(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	durationSec := infraexec.MaxInt(plan.DurationSeconds, 1)
	rampUpSec := infraexec.MaxInt(plan.RampUpSeconds, 1)
	numWorkers := infraexec.MaxInt(plan.LoadValue, 1)

	if plan.LoadMode != domexec.LoadModeWorkers && plan.LoadMode != domexec.LoadModeRPS {
		plan.LoadMode = domexec.LoadModeWorkers
	}

	accumulator := newRunAccumulator(plan.Routes, numWorkers, rampUpSec, durationSec)
	r.progressRegistry.Register(plan.RunID, accumulator)
	defer r.progressRegistry.Deregister(plan.RunID)

	// Extend context beyond nominal end so in-flight calls can complete. Only record
	// results that finish before testEndTime to keep metrics within the test window.
	testEndTime := time.Now().Add(time.Duration(durationSec+rampUpSec) * time.Second)
	maxRouteTimeoutSec := infraexec.CalculateMaxRouteTimeoutSec(plan)
	ctx, cancel := context.WithTimeout(ctx, time.Duration(durationSec+rampUpSec+maxRouteTimeoutSec)*time.Second)
	defer cancel()

	target := plan.TargetURL
	var creds credentials.TransportCredentials

	parsedURL, err := url.Parse(target)
	if err == nil && parsedURL.Scheme != "" {
		target = parsedURL.Host
		if parsedURL.Scheme == "grpcs" {
			creds = credentials.NewTLS(nil)
		}
	} else {
		target = strings.TrimPrefix(target, "grpc://")
		target = strings.TrimPrefix(target, "grpcs://")
		if strings.HasSuffix(target, ":443") {
			creds = credentials.NewTLS(nil)
		}
	}
	if creds == nil {
		creds = insecure.NewCredentials()
	}

	// Single shared connection — codec is chosen per-call based on route.Encoding
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return domexec.Result{}, fmt.Errorf("failed to dial gRPC server: %w", err)
	}
	defer conn.Close()

	// Pre-fetch protobuf descriptors for routes that need reflection
	methodDescs, err := fetchMethodDescs(ctx, conn, plan.Routes)
	if err != nil {
		return domexec.Result{}, err
	}

	// Validate protobuf payloads against message schemas (fail-fast)
	if err := validateProtobufPayloads(plan.Routes, methodDescs); err != nil {
		return domexec.Result{}, err
	}

	var limiter *rate.Limiter
	if plan.LoadMode == domexec.LoadModeRPS {
		limiter = rate.NewLimiter(rate.Limit(plan.LoadValue), 1)
	}

	activeUsers := atomic.Int32{}
	var wg sync.WaitGroup
	rand.Seed(time.Now().UnixNano()) //nolint:staticcheck

	for workerIndex := 0; workerIndex < numWorkers; workerIndex++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()

			if rampUpSec > 0 {
				delay := time.Duration(rand.Intn(rampUpSec*1000)) * time.Millisecond
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
			}

			activeUsers.Add(1)
			defer activeUsers.Add(-1)

			vars := make(map[string]string)
			chooser := newWeightedRouteChooser(plan.Routes)

			for {
				select {
				case <-ctx.Done():
					return
				default:
				}

				if plan.LoadMode == domexec.LoadModeRPS && limiter != nil {
					if err := limiter.Wait(ctx); err != nil {
						return
					}
				}

				route := chooser.Next()
				route = domexec.ResolveRouteTemplates(route, vars)
				route = domexec.ApplyInjections(route, vars)

				var responseTimeMS float64
				var success bool
				var statusCode, contentLength int
				var respBody []byte

				if route.Encoding == domexec.GRPCEncodingProtobuf {
					descs := methodDescs[route.Path]
					responseTimeMS, success, statusCode, contentLength, respBody = executeGRPCCallProtobuf(ctx, conn, route, descs)
				} else {
					responseTimeMS, success, statusCode, contentLength, respBody = executeGRPCCallJSON(ctx, conn, route)
				}

				responseBody := ""
				if !success {
					responseBody = grpcErrorBody(respBody)
				}
				if time.Now().Before(testEndTime) {
					accumulator.record(route, responseTimeMS, success, statusCode, contentLength, int(activeUsers.Load()), responseBody)
				}

				if success && len(route.Extractors) > 0 && len(respBody) > 0 {
					for _, ext := range route.Extractors {
						extractor := seqpkg.Extractor{Source: ext.Source, Rule: ext.Rule, VarName: ext.VarName}
						if extracted, err := extractor.Extract(statusCode, nil, respBody); err == nil && extracted != "" {
							vars[ext.VarName] = extracted
						}
					}
				}
			}
		}(workerIndex)
	}

	wg.Wait()
	return accumulator.finalize(), nil
}

// validateProtobufPayloads checks that each route's body_payload can be unmarshaled
// against its protobuf message schema. Returns error if validation fails (fail-fast).
// This prevents runaway error recording loops when payload schemas don't match.
func validateProtobufPayloads(routes []domexec.RouteDefinition, methodDescs map[string]*grpcMethodDescs) error {
	for _, route := range routes {
		// Only validate protobuf routes with explicit payloads
		if route.Encoding != domexec.GRPCEncodingProtobuf {
			continue
		}
		if len(route.BodyPayload) == 0 {
			// Empty payload is always valid for empty message types
			continue
		}

		descs, ok := methodDescs[route.Path]
		if !ok || descs == nil {
			// Method not found in reflection; will be caught during execution
			continue
		}

		// Try to unmarshal the payload against the input message descriptor
		reqJSON, _ := json.Marshal(route.BodyPayload)
		inputMsg := dynamic.NewMessage(descs.input)
		if err := inputMsg.UnmarshalJSON(reqJSON); err != nil {
			return fmt.Errorf("invalid payload for route %s: %w", route.Path, err)
		}
	}
	return nil
}

// executeGRPCCallJSON sends a JSON-encoded gRPC request.
// Used for servers with JSON transcoding (grpc-gateway, Envoy, custom JSON codec).
func executeGRPCCallJSON(ctx context.Context, conn *grpc.ClientConn, route domexec.RouteDefinition) (responseTimeMS float64, success bool, statusCode, contentLength int, respBody []byte) {
	reqData := route.BodyPayload
	reqBytes, _ := json.Marshal(reqData)

	md := metadata.New(nil)
	for k, v := range route.Headers {
		if sv, ok := v.(string); ok {
			md.Append(k, sv)
		}
	}
	// Use context.WithoutCancel to decouple from parent deadline,
	// preventing edge-case 504 errors when requests overlap test duration end.
	// Preserve cancellation signals for graceful shutdown.
	callCtx := context.WithoutCancel(ctx)
	callCtx = metadata.NewOutgoingContext(callCtx, md)
	callCtx, callCancel := context.WithTimeout(callCtx, infraexec.CalculateRequestTimeout(ctx, route.TimeoutMS))
	defer callCancel()

	var respMsg json.RawMessage
	start := time.Now()
	err := conn.Invoke(callCtx, route.Path, json.RawMessage(reqBytes), &respMsg, grpc.ForceCodec(jsonCodec{}))
	responseTimeMS = float64(time.Since(start).Microseconds()) / 1000.0

	if err != nil {
		return responseTimeMS, false, grpcStatusToHTTP(err), 0, nil
	}
	return responseTimeMS, true, 200, len(respMsg), respMsg
}

// executeGRPCCallProtobuf sends a native protobuf-encoded gRPC request.
// Uses pre-fetched message descriptors (from server reflection) to marshal/unmarshal
// the JSON request body to/from protobuf binary format.
func executeGRPCCallProtobuf(ctx context.Context, conn *grpc.ClientConn, route domexec.RouteDefinition, descs *grpcMethodDescs) (responseTimeMS float64, success bool, statusCode, contentLength int, respBody []byte) {
	if descs == nil {
		return 0, false, 500, 0, nil
	}

	reqJSON, _ := json.Marshal(route.BodyPayload)

	inputMsg := dynamic.NewMessage(descs.input)
	if err := inputMsg.UnmarshalJSON(reqJSON); err != nil {
		return 0, false, 400, 0, nil
	}

	protoBytes, err := inputMsg.Marshal()
	if err != nil {
		return 0, false, 500, 0, nil
	}

	md := metadata.New(nil)
	for k, v := range route.Headers {
		if sv, ok := v.(string); ok {
			md.Append(k, sv)
		}
	}
	// Use context.WithoutCancel to decouple from parent deadline,
	// preventing edge-case 504 errors when requests overlap test duration end.
	// Preserve cancellation signals for graceful shutdown.
	callCtx := context.WithoutCancel(ctx)
	callCtx = metadata.NewOutgoingContext(callCtx, md)
	callCtx, callCancel := context.WithTimeout(callCtx, infraexec.CalculateRequestTimeout(ctx, route.TimeoutMS))
	defer callCancel()

	var rawResp []byte
	start := time.Now()
	err = conn.Invoke(callCtx, route.Path, protoBytes, &rawResp, grpc.ForceCodec(protoBytesCodec{}))
	responseTimeMS = float64(time.Since(start).Microseconds()) / 1000.0

	if err != nil {
		return responseTimeMS, false, grpcStatusToHTTP(err), 0, nil
	}

	outputMsg := dynamic.NewMessage(descs.output)
	if unmarshalErr := outputMsg.Unmarshal(rawResp); unmarshalErr != nil {
		// Response received but couldn't parse — still count as success
		return responseTimeMS, true, 200, len(rawResp), rawResp
	}

	respJSON, _ := outputMsg.MarshalJSON()
	return responseTimeMS, true, 200, len(respJSON), respJSON
}

func grpcStatusToHTTP(err error) int {
	st, ok := status.FromError(err)
	if !ok {
		return 500
	}
	switch st.Code() {
	case codes.NotFound:
		return 404
	case codes.PermissionDenied:
		return 403
	case codes.Unauthenticated:
		return 401
	case codes.InvalidArgument:
		return 400
	case codes.Unavailable:
		return 503
	case codes.DeadlineExceeded:
		return 504
	default:
		return 500
	}
}

// grpcErrorBody returns the gRPC response body for error logging.
// For failed calls, respBody may be nil; returns empty string when there is no body.
func grpcErrorBody(respBody []byte) string {
	if len(respBody) > 0 {
		return string(respBody)
	}
	return ""
}

func routeKey(route domexec.RouteDefinition) string {
	return route.Method + " " + route.Path
}

// ── Weighted route chooser ────────────────────────────────────────────────────

type weightedRouteChooser struct {
	routes       []domexec.RouteDefinition
	cumulWeights []int
	totalWeight  int
}

func newWeightedRouteChooser(routes []domexec.RouteDefinition) *weightedRouteChooser {
	sum := 0
	cumul := make([]int, len(routes))
	for i, r := range routes {
		sum += infraexec.MaxInt(r.Weight, 1)
		cumul[i] = sum
	}
	if sum == 0 {
		sum = 1
	}
	return &weightedRouteChooser{routes: routes, cumulWeights: cumul, totalWeight: sum}
}

func (c *weightedRouteChooser) Next() domexec.RouteDefinition {
	if len(c.routes) == 0 {
		return domexec.RouteDefinition{}
	}
	if len(c.routes) == 1 {
		return c.routes[0]
	}
	r := rand.Intn(c.totalWeight)
	for i, cumul := range c.cumulWeights {
		if r < cumul {
			return c.routes[i]
		}
	}
	return c.routes[len(c.routes)-1]
}
