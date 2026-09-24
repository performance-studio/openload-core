package composite

import (
	"context"
	nethttp "net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	httprunner "openload-backend/internal/infrastructure/execution/http"
)

// A distributed shard arrives with GlobalPreHook stripped and PreHookVars
// already filled in by the master, which ran the hook once for the whole run.
// The composite runner used to reset them to an empty map, so every
// `from: pre_hook` reference in the shard resolved to nothing.
//
// On the first real fleet run that meant http-history failed 100% and every
// typing sub-run failed 50%, while the endpoint and the seeded data were both
// verifiably fine.
func TestCompositeRunner_InjectedPreHookVarsReachSubRunRoutes(t *testing.T) {
	var (
		mu    sync.Mutex
		paths []string
	)
	srv := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.WriteHeader(nethttp.StatusOK)
	}))
	defer srv.Close()

	progress := infraexec.NewProgressRegistry()
	runners := infraexec.NewRegistry()
	runners.Register(domexec.KindHTTP, httprunner.New(progress))
	runner := New(runners, progress)

	plan := domexec.Plan{
		RunID: "shard-run",
		Kind:  domexec.KindComposite,
		// Stripped by the coordinator; the variables came over the wire.
		GlobalPreHook: nil,
		PreHookVars:   domexec.PreHookResult{"chat_ids_g0": []any{"chat-from-master"}},
		SubRuns: []domexec.SubRun{{
			Name:            "history",
			Kind:            domexec.KindHTTP,
			TargetURL:       srv.URL,
			LoadMode:        domexec.LoadModeWorkers,
			LoadValue:       1,
			DurationSeconds: 1,
			Routes: []domexec.RouteDefinition{{
				Method: "GET",
				Path:   "/api/1.0/chats/{chat_id}/messages/history",
				PathParams: map[string]any{
					"{chat_id}": map[string]any{
						"from":     "pre_hook",
						"var_name": "chat_ids_g0",
						"strategy": "round-robin",
					},
				},
				Weight:    10,
				TimeoutMS: 5000,
				SLA:       domexec.RouteSLA{ExpectedStatusCode: 200},
			}},
		}},
	}

	_, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, paths, "the sub-run should have issued requests")
	for _, p := range paths {
		assert.Contains(t, p, "chat-from-master",
			"the master's variable must reach the shard's routes")
		assert.NotContains(t, p, "{chat_id}",
			"an unresolved placeholder is what produced the 100% failure")
	}
}

// The non-distributed path must keep working: with a hook present, its own
// extracted variables win over anything already on the plan.
func TestCompositeRunner_OwnHookStillOverridesInjectedVars(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/seed" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"chat_ids":["chat-from-hook"]}`))
			return
		}
		w.WriteHeader(nethttp.StatusOK)
	}))
	defer srv.Close()

	progress := infraexec.NewProgressRegistry()
	runners := infraexec.NewRegistry()
	runners.Register(domexec.KindHTTP, httprunner.New(progress))
	runner := New(runners, progress)

	plan := domexec.Plan{
		RunID:       "local-run",
		Kind:        domexec.KindComposite,
		PreHookVars: domexec.PreHookResult{"chat_ids_g0": []any{"stale-value"}},
		GlobalPreHook: &domexec.GlobalHook{
			Kind:           domexec.KindHTTP,
			TargetURL:      srv.URL,
			TimeoutSeconds: 5,
			Routes: []domexec.RouteDefinition{{
				Method: "POST", Path: "/seed",
				Extractors: []domexec.Extractor{{
					Source: domexec.ExtractorSourceBody, Rule: "$.chat_ids", VarName: "chat_ids_g0",
				}},
			}},
		},
		SubRuns: []domexec.SubRun{{
			Name: "reader", Kind: domexec.KindHTTP, TargetURL: srv.URL,
			LoadMode: domexec.LoadModeWorkers, LoadValue: 1, DurationSeconds: 1,
			Routes: []domexec.RouteDefinition{{
				Method: "GET", Path: "/chats/{chat_id}",
				PathParams: map[string]any{
					"{chat_id}": map[string]any{
						"from": "pre_hook", "var_name": "chat_ids_g0", "strategy": "round-robin",
					},
				},
				Weight: 10, TimeoutMS: 5000,
				SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
			}},
		}},
	}

	_, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	var sawRead bool
	for _, p := range paths {
		if p == "/seed" {
			continue
		}
		sawRead = true
		assert.Contains(t, p, "chat-from-hook", "the hook's own extraction wins")
		assert.NotContains(t, p, "stale-value")
	}
	assert.True(t, sawRead, "the sub-run should have issued a request")
}
