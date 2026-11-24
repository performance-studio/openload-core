package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"gopkg.in/yaml.v3"
	appanalytics "openload-backend/app/analytics"
	domanalytics "openload-backend/core/analytics"
	domexec "openload-backend/core/execution"
)

type thresholdRule struct {
	MaxFailureRatio *float64 `yaml:"max_failure_ratio" json:"max_failure_ratio,omitempty"`
	MaxP95MS        *float64 `yaml:"max_p95_ms" json:"max_p95_ms,omitempty"`
	MinRequests     *int     `yaml:"min_requests" json:"min_requests,omitempty"`
}

type thresholds struct {
	Version       int `yaml:"version"`
	thresholdRule `yaml:",inline"`
	Routes        map[string]thresholdRule `yaml:"routes"`
}

type errorSummary struct {
	Method     string  `json:"method"`
	Path       string  `json:"path"`
	StatusCode int     `json:"status_code"`
	ResponseMS float64 `json:"response_time_ms"`
}

type generatorInfo struct {
	NumCPU      int      `json:"num_cpu"`
	GOMAXPROCS  int      `json:"gomaxprocs"`
	MaxPressure float64  `json:"max_pressure"`
	Warnings    []string `json:"warnings"`
}

type report struct {
	RunID          string                     `json:"run_id"`
	Status         string                     `json:"status"`
	StartedAt      time.Time                  `json:"started_at"`
	EndedAt        time.Time                  `json:"ended_at"`
	Kind           string                     `json:"kind"`
	LoadMode       string                     `json:"load_mode"`
	LoadValue      int                        `json:"load_value"`
	Summary        appanalytics.ResultSummary `json:"summary"`
	Routes         []domanalytics.RequestStat `json:"routes"`
	History        []domanalytics.HistoryData `json:"history"`
	Errors         []errorSummary             `json:"errors"`
	Generator      generatorInfo              `json:"generator"`
	Thresholds     []string                   `json:"threshold_results"`
	ExecutionError string                     `json:"execution_error,omitempty"`
}

func loadThresholds(path string) (thresholds, error) {
	if path == "" {
		return thresholds{}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return thresholds{}, err
	}
	var config thresholds
	if err := yaml.Unmarshal(data, &config); err != nil {
		return thresholds{}, fmt.Errorf("parse thresholds: %w", err)
	}
	if config.Version != 1 {
		return thresholds{}, fmt.Errorf("threshold version must be 1")
	}
	if err := validateThresholdRule(config.thresholdRule); err != nil {
		return thresholds{}, err
	}
	for name, rule := range config.Routes {
		if err := validateThresholdRule(rule); err != nil {
			return thresholds{}, fmt.Errorf("route %s: %w", name, err)
		}
	}
	return config, nil
}

func validateThresholdRule(rule thresholdRule) error {
	if rule.MaxFailureRatio != nil && (*rule.MaxFailureRatio < 0 || *rule.MaxFailureRatio > 1) {
		return fmt.Errorf("max_failure_ratio must be between 0 and 1")
	}
	if rule.MaxP95MS != nil && *rule.MaxP95MS < 0 {
		return fmt.Errorf("max_p95_ms must not be negative")
	}
	if rule.MinRequests != nil && *rule.MinRequests < 0 {
		return fmt.Errorf("min_requests must not be negative")
	}
	return nil
}

func evaluateRule(name string, rule thresholdRule, requests, failures int, p95 float64) []string {
	var results []string
	ratio := 0.0
	if requests > 0 {
		ratio = float64(failures) / float64(requests)
	}
	if rule.MaxFailureRatio != nil {
		if ratio > *rule.MaxFailureRatio {
			results = append(results, fmt.Sprintf("%s: failure ratio %.6f exceeds %.6f", name, ratio, *rule.MaxFailureRatio))
		}
	}
	if rule.MaxP95MS != nil {
		if requests == 0 || p95 > *rule.MaxP95MS {
			results = append(results, fmt.Sprintf("%s: p95 %.2f ms exceeds %.2f ms or has no samples", name, p95, *rule.MaxP95MS))
		}
	}
	if rule.MinRequests != nil && requests < *rule.MinRequests {
		results = append(results, fmt.Sprintf("%s: requests %d below %d", name, requests, *rule.MinRequests))
	}
	return results
}

func evaluateThresholds(config thresholds, summary appanalytics.ResultSummary, stats []domanalytics.RequestStat) []string {
	results := evaluateRule("aggregate", config.thresholdRule, summary.Requests, summary.Failures, summary.P95)
	byName := make(map[string]domanalytics.RequestStat)
	for _, stat := range stats {
		byName[stat.Name] = stat
	}
	for name, rule := range config.Routes {
		stat, ok := byName[name]
		if !ok {
			results = append(results, fmt.Sprintf("%s: route has no final statistics", name))
			continue
		}
		results = append(results, evaluateRule(name, rule, stat.Requests, stat.Failures, stat.P95)...)
	}
	return results
}

func buildReport(runID string, plan domexec.Plan, result domexec.Result, started, ended time.Time, config thresholds, pressure float64, executionErr error) report {
	summary := appanalytics.SummarizeResult(result, plan.DurationSeconds)
	stats := appanalytics.BuildRequestStats(result, plan.DurationSeconds)
	status := result.Status
	if status == "" {
		status = domanalytics.RunStatusCompleted
	}
	if executionErr != nil {
		status = domanalytics.RunStatusFailed
	}
	errors := make([]errorSummary, 0, min(len(result.ErrorEvents), 100))
	for _, event := range result.ErrorEvents {
		if len(errors) == 100 {
			break
		}
		errors = append(errors, errorSummary{Method: event.Method, Path: event.Path, StatusCode: event.StatusCode, ResponseMS: event.ResponseTimeMS})
	}
	warnings := []string{}
	if pressure >= 0.9 {
		warnings = append(warnings, fmt.Sprintf("load generator resource pressure reached %.2f; results may be distorted", pressure))
	}
	if plan.LoadMode == domexec.LoadModeRPS && plan.LoadValue > 0 && summary.ReqPerSec < float64(plan.LoadValue)*0.9 {
		warnings = append(warnings, "achieved request rate was below 90 percent of target")
	}
	report := report{
		RunID: runID, Status: status, StartedAt: started, EndedAt: ended, Kind: plan.Kind,
		LoadMode: plan.LoadMode, LoadValue: plan.LoadValue, Summary: summary, Routes: stats,
		History: appanalytics.BuildHistoryData(result, nil), Errors: errors,
		Generator:  generatorInfo{NumCPU: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0), MaxPressure: pressure, Warnings: warnings},
		Thresholds: evaluateThresholds(config, summary, stats),
	}
	if executionErr != nil {
		report.ExecutionError = executionErr.Error()
	}
	return report
}

func writeReports(directory string, result report) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(directory, "openload-report.json"), append(data, '\n'), 0o600); err != nil {
		return err
	}
	passed := result.ExecutionError == "" && len(result.Thresholds) == 0 &&
		(result.Status == domanalytics.RunStatusCompleted)
	message := "passed"
	if !passed {
		message = "performance test failed"
		if len(result.Thresholds) > 0 {
			message = result.Thresholds[0]
		} else if result.ExecutionError != "" {
			message = result.ExecutionError
		}
	}
	junit := struct {
		XMLName  xml.Name `xml:"testsuite"`
		Name     string   `xml:"name,attr"`
		Tests    int      `xml:"tests,attr"`
		Failures int      `xml:"failures,attr"`
		Time     string   `xml:"time,attr"`
		Case     struct {
			Name    string `xml:"name,attr"`
			Time    string `xml:"time,attr"`
			Failure *struct {
				Message string `xml:"message,attr"`
			} `xml:"failure,omitempty"`
		} `xml:"testcase"`
	}{Name: "OpenLoad", Tests: 1, Time: fmt.Sprintf("%.3f", result.EndedAt.Sub(result.StartedAt).Seconds())}
	junit.Case.Name = result.RunID
	junit.Case.Time = junit.Time
	if !passed {
		junit.Failures = 1
		junit.Case.Failure = &struct {
			Message string `xml:"message,attr"`
		}{Message: message}
	}
	data, err = xml.MarshalIndent(junit, "", "  ")
	if err != nil {
		return err
	}
	data = append([]byte(xml.Header), append(data, '\n')...)
	if err := os.WriteFile(filepath.Join(directory, "openload-junit.xml"), data, 0o600); err != nil {
		return err
	}
	outcome := "PASS"
	if !passed {
		outcome = "FAIL"
	}
	dotenv := fmt.Sprintf("OPENLOAD_RUN_ID=%s\nOPENLOAD_RESULT=%s\n", result.RunID, outcome)
	return os.WriteFile(filepath.Join(directory, "openload.env"), []byte(dotenv), 0o600)
}
