package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	appanalytics "openload-backend/app/analytics"
	domanalytics "openload-backend/core/analytics"
)

type authTransport struct {
	token string
}

func (t authTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(clone)
}

func call[Out any](ctx context.Context, session *sdk.ClientSession, name string, arguments any) (Out, error) {
	var output Out
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		return output, err
	}
	if result.IsError {
		return output, fmt.Errorf("%s failed: %v", name, result.Content)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return output, err
	}
	return output, json.Unmarshal(data, &output)
}

func runRequest(projectIID, serviceIID string, duration int) appanalytics.CreateRunRequest {
	return appanalytics.CreateRunRequest{
		Name: "MCP integration", Kind: "http", TargetURL: "http://openload-backend:8182",
		LoadProfile: "constant", LoadMode: "workers", ProjectIID: projectIID, ServiceIID: serviceIID,
		LoadShape: appanalytics.LoadShapeRequest{LoadValue: 2, DurationSeconds: duration},
		Routes: []appanalytics.RouteDefinitionRequest{{
			Method: "GET", Path: "/health", Weight: 1,
			SuccessCriteria: appanalytics.RouteSuccessCriteriaRequest{ExpectedStatusCode: 200, P99LatencyMS: 10000},
		}},
	}
}

func main() {
	if len(os.Args) != 5 {
		panic("usage: go run ./integration/mcp_smoke.go ENDPOINT TOKEN PROJECT SERVICE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	client := sdk.NewClient(&sdk.Implementation{Name: "integration-agent", Version: "v1"}, nil)
	session, err := client.Connect(ctx, &sdk.StreamableClientTransport{
		Endpoint: os.Args[1], HTTPClient: &http.Client{Transport: authTransport{token: os.Args[2]}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		panic(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 9 {
		panic(fmt.Sprintf("tool discovery: count=%d error=%v", len(tools.Tools), err))
	}
	requestID := fmt.Sprintf("mcp-integration-%d", time.Now().UnixNano())
	started, err := call[struct {
		Run     *domanalytics.Run `json:"run"`
		Created bool              `json:"created"`
	}](ctx, session, "start_run", map[string]any{"request_id": requestID, "run": runRequest(os.Args[3], os.Args[4], 2)})
	if err != nil || !started.Created {
		panic(fmt.Sprintf("start_run: %v", err))
	}
	duplicate, err := call[struct {
		Run     *domanalytics.Run `json:"run"`
		Created bool              `json:"created"`
	}](ctx, session, "start_run", map[string]any{"request_id": requestID, "run": runRequest(os.Args[3], os.Args[4], 2)})
	if err != nil || duplicate.Created || duplicate.Run.RunID != started.Run.RunID {
		panic(fmt.Sprintf("duplicate start_run created another run: %v", err))
	}
	for {
		current, err := call[struct {
			Run *domanalytics.Run `json:"run"`
		}](ctx, session, "get_run", map[string]string{"run_id": started.Run.RunID})
		if err != nil {
			panic(err)
		}
		if current.Run.Status == domanalytics.RunStatusCompleted {
			break
		}
		if current.Run.Status != domanalytics.RunStatusQueued && current.Run.Status != domanalytics.RunStatusRunning {
			panic("MCP run failed: " + current.Run.Status)
		}
		time.Sleep(time.Second)
	}
	stats, err := call[struct {
		Statistics []domanalytics.RequestStat `json:"statistics"`
	}](ctx, session, "get_run_statistics", map[string]string{"run_id": started.Run.RunID})
	if err != nil || len(stats.Statistics) == 0 || stats.Statistics[0].Requests == 0 {
		panic(fmt.Sprintf("statistics: %v", err))
	}
	cancelRequest := runRequest(os.Args[3], os.Args[4], 30)
	cancelRequest.LoadShape.LoadValue = 1
	cancelRun, err := call[struct {
		Run     *domanalytics.Run `json:"run"`
		Created bool              `json:"created"`
	}](ctx, session, "start_run", map[string]any{"request_id": requestID + "-cancel", "run": cancelRequest})
	if err != nil {
		panic(err)
	}
	time.Sleep(time.Second)
	_, err = call[struct {
		Message string `json:"message"`
	}](ctx, session, "cancel_run", map[string]string{"run_id": cancelRun.Run.RunID})
	if err != nil {
		panic(err)
	}
	fmt.Printf("MCP integration passed: run=%s requests=%d\n", started.Run.RunID, stats.Statistics[0].Requests)
}
