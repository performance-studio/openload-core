package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	fiberlog "github.com/gofiber/fiber/v3/log"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	appanalytics "openload-backend/app/analytics"
	appproj "openload-backend/app/project"
	domanalytics "openload-backend/core/analytics"
	domfleet "openload-backend/core/fleet"
	domproj "openload-backend/core/project"
)

type emptyInput struct{}

type projectListOutput struct {
	Projects []domproj.Project `json:"projects"`
}

type listServicesInput struct {
	ProjectIID string `json:"project_iid" jsonschema:"project identifier"`
}

type serviceListOutput struct {
	Services []domproj.Service `json:"services"`
}

type listRunsInput struct {
	Page       int    `json:"page,omitempty"`
	PageSize   int    `json:"page_size,omitempty"`
	ProjectIID string `json:"project_iid,omitempty"`
	ServiceIID string `json:"service_iid,omitempty"`
	Status     string `json:"status,omitempty"`
	Kind       string `json:"kind,omitempty"`
}

type runListOutput struct {
	Runs     []domanalytics.Run `json:"runs"`
	Total    int64              `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"page_size"`
}

type runInput struct {
	RunID string `json:"run_id" jsonschema:"run identifier"`
}

type runOutput struct {
	Run *domanalytics.Run `json:"run"`
}

type startRunInput struct {
	RequestID string                        `json:"request_id" jsonschema:"unique client request identifier"`
	Run       appanalytics.CreateRunRequest `json:"run"`
}

type startRunOutput struct {
	Run     *domanalytics.Run `json:"run"`
	Created bool              `json:"created"`
}

type progressOutput struct {
	Progress *appanalytics.RunProgressResponse `json:"progress"`
}

type statisticsInput struct {
	RunID        string `json:"run_id"`
	ScenarioRole string `json:"scenario_role,omitempty"`
}

type statisticsOutput struct {
	Statistics []domanalytics.RequestStat `json:"statistics"`
}

type shardsOutput struct {
	Distributed bool                   `json:"distributed"`
	Shards      []domfleet.ShardRecord `json:"shards"`
}

type messageOutput struct {
	Message string `json:"message"`
}

func newProtocolServer(analytics *appanalytics.Usecase, projects *appproj.Usecase, readOnly bool, version string) *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{Name: "openload", Version: version}, &sdk.ServerOptions{
		Instructions: "Manage OpenLoad performance tests. Use start_run only when the user requests load generation.",
		KeepAlive:    30 * time.Second,
	})
	server.AddReceivingMiddleware(auditMiddleware)

	sdk.AddTool(server, &sdk.Tool{Name: "list_projects", Description: "List OpenLoad projects"}, func(ctx context.Context, req *sdk.CallToolRequest, in emptyInput) (*sdk.CallToolResult, projectListOutput, error) {
		items, err := projects.ListProjects()
		return nil, projectListOutput{Projects: items}, err
	})
	sdk.AddTool(server, &sdk.Tool{Name: "list_services", Description: "List services in an OpenLoad project"}, func(ctx context.Context, req *sdk.CallToolRequest, in listServicesInput) (*sdk.CallToolResult, serviceListOutput, error) {
		items, err := projects.ListServices(in.ProjectIID)
		return nil, serviceListOutput{Services: items}, err
	})
	sdk.AddTool(server, &sdk.Tool{Name: "list_runs", Description: "List performance test runs with pagination and optional filters"}, func(ctx context.Context, req *sdk.CallToolRequest, in listRunsInput) (*sdk.CallToolResult, runListOutput, error) {
		if in.Page <= 0 {
			in.Page = 1
		}
		if in.PageSize <= 0 {
			in.PageSize = 20
		}
		if in.PageSize > 100 {
			return nil, runListOutput{}, fmt.Errorf("page_size must not exceed 100")
		}
		result, err := analytics.ListRunsPaginated(domanalytics.RunFilter{
			Page: in.Page, PageSize: in.PageSize, ProjectIID: in.ProjectIID,
			ServiceIID: in.ServiceIID, Status: in.Status, Kind: in.Kind,
			SortBy: "created_at", SortOrder: "desc",
		})
		if err != nil {
			return nil, runListOutput{}, err
		}
		return nil, runListOutput{Runs: result.Runs, Total: result.Total, Page: result.Page, PageSize: result.PageSize}, nil
	})
	sdk.AddTool(server, &sdk.Tool{Name: "get_run", Description: "Get one performance test run"}, func(ctx context.Context, req *sdk.CallToolRequest, in runInput) (*sdk.CallToolResult, runOutput, error) {
		run, err := analytics.GetRun(in.RunID)
		return nil, runOutput{Run: run}, err
	})
	sdk.AddTool(server, &sdk.Tool{Name: "get_run_progress", Description: "Get live progress for a performance test run"}, func(ctx context.Context, req *sdk.CallToolRequest, in runInput) (*sdk.CallToolResult, progressOutput, error) {
		progress, err := analytics.GetRunProgress(in.RunID)
		return nil, progressOutput{Progress: progress}, err
	})
	sdk.AddTool(server, &sdk.Tool{Name: "get_run_statistics", Description: "Get final request statistics for a performance test run"}, func(ctx context.Context, req *sdk.CallToolRequest, in statisticsInput) (*sdk.CallToolResult, statisticsOutput, error) {
		stats, err := analytics.GetRunRequestStats(in.RunID, in.ScenarioRole)
		return nil, statisticsOutput{Statistics: stats}, err
	})
	sdk.AddTool(server, &sdk.Tool{Name: "get_run_shards", Description: "Get distributed shard results for a performance test run"}, func(ctx context.Context, req *sdk.CallToolRequest, in runInput) (*sdk.CallToolResult, shardsOutput, error) {
		shards, err := analytics.GetRunShards(in.RunID)
		if errors.Is(err, domfleet.ErrRunNotDistributed) {
			return nil, shardsOutput{Shards: []domfleet.ShardRecord{}}, nil
		}
		return nil, shardsOutput{Distributed: true, Shards: shards}, err
	})
	if !readOnly {
		sdk.AddTool(server, &sdk.Tool{Name: "start_run", Description: "Start one OpenLoad performance test. request_id prevents duplicate execution"}, func(ctx context.Context, req *sdk.CallToolRequest, in startRunInput) (*sdk.CallToolResult, startRunOutput, error) {
			request := in.Run
			if request.ProjectIID != "" {
				project, err := projects.GetProject(request.ProjectIID)
				if err != nil {
					return nil, startRunOutput{}, err
				}
				request.ProjectID = &project.ID
				if request.ServiceIID != "" {
					service, err := projects.GetService(request.ProjectIID, request.ServiceIID)
					if err != nil {
						return nil, startRunOutput{}, err
					}
					request.ServiceID = &service.ID
				}
			}
			run, created, err := analytics.CreateRun(request, in.RequestID)
			return nil, startRunOutput{Run: run, Created: created}, err
		})
		sdk.AddTool(server, &sdk.Tool{Name: "cancel_run", Description: "Cancel one running OpenLoad performance test"}, func(ctx context.Context, req *sdk.CallToolRequest, in runInput) (*sdk.CallToolResult, messageOutput, error) {
			if err := analytics.CancelRun(in.RunID); err != nil {
				return nil, messageOutput{}, err
			}
			return nil, messageOutput{Message: "run cancellation requested"}, nil
		})
	}
	return server
}

func auditMiddleware(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		started := time.Now()
		result, err := next(ctx, method, req)
		if method != "tools/call" {
			return result, err
		}
		call, ok := req.(*sdk.CallToolRequest)
		if !ok {
			return result, err
		}
		clientName := ""
		if session, ok := req.GetSession().(*sdk.ServerSession); ok {
			if params := session.InitializeParams(); params != nil && params.ClientInfo != nil {
				clientName = params.ClientInfo.Name
			}
		}
		runID := ""
		var args struct {
			RunID string `json:"run_id"`
		}
		if json.Unmarshal(call.Params.Arguments, &args) == nil {
			runID = args.RunID
		}
		fiberlog.Infow("MCP tool call", "tool", call.Params.Name, "client", clientName,
			"session", req.GetSession().ID(), "run_id", runID, "duration_ms", time.Since(started).Milliseconds(), "error", err)
		return result, err
	}
}
