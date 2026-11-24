package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func writeRunConfig(t *testing.T, target string) string {
	t.Helper()
	config := fmt.Sprintf(`{
		"version": 1,
		"name": "CLI integration",
		"kind": "http",
		"target_url": %q,
		"load_profile": "ci",
		"load_mode": "workers",
		"load_shape": {"load_value": 2, "ramp_up_seconds": 0, "duration_seconds": 1},
		"routes": [{
			"method": "GET", "path": "/health", "weight": 100,
			"headers": {"Authorization": "Bearer ${CLI_TEST_TOKEN}"},
			"success_criteria": {"expected_status_code": 200, "p99_latency_ms": 1000}
		}]
	}`, target)
	path := filepath.Join(t.TempDir(), "run.json")
	require.NoError(t, os.WriteFile(path, []byte(config), 0o600))
	return path
}

func TestStandaloneExecutionAndReports(t *testing.T) {
	t.Setenv("CLI_TEST_TOKEN", "secret-value")
	var requests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer secret-value", r.Header.Get("Authorization"))
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	output := t.TempDir()
	thresholds := filepath.Join(t.TempDir(), "thresholds.yaml")
	require.NoError(t, os.WriteFile(thresholds, []byte("version: 1\nmin_requests: 1\nmax_failure_ratio: 0.1\nmax_p95_ms: 10000\n"), 0o600))

	code := runCLI([]string{"run", "--config", writeRunConfig(t, target.URL), "--thresholds", thresholds, "--output-dir", output})
	require.Equal(t, 0, code)
	require.Positive(t, requests.Load())
	for _, name := range []string{"openload-report.json", "openload-junit.xml", "openload.env"} {
		_, err := os.Stat(filepath.Join(output, name))
		require.NoError(t, err)
	}
	data, err := os.ReadFile(filepath.Join(output, "openload-report.json"))
	require.NoError(t, err)
	require.NotContains(t, string(data), "secret-value")
	var result report
	require.NoError(t, json.Unmarshal(data, &result))
	require.Equal(t, "COMPLETED", result.Status)
	require.Positive(t, result.Summary.Requests)
}

func TestThresholdFailureStillWritesReports(t *testing.T) {
	t.Setenv("CLI_TEST_TOKEN", "secret-value")
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	output := t.TempDir()
	thresholds := filepath.Join(t.TempDir(), "thresholds.yaml")
	require.NoError(t, os.WriteFile(thresholds, []byte("version: 1\nmin_requests: 1000000\n"), 0o600))

	code := runCLI([]string{"run", "--config", writeRunConfig(t, target.URL), "--thresholds", thresholds, "--output-dir", output})
	require.Equal(t, 1, code)
	data, err := os.ReadFile(filepath.Join(output, "openload-report.json"))
	require.NoError(t, err)
	require.Contains(t, string(data), "requests")
}

func TestValidateRequiresEnvironment(t *testing.T) {
	config := writeRunConfig(t, "http://localhost:8080")
	code := runCLI([]string{"validate", "--config", config})
	require.Equal(t, 2, code)
}
