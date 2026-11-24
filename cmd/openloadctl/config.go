package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"

	appanalytics "openload-backend/app/analytics"
	domexec "openload-backend/core/execution"
)

type runFile struct {
	Version int `json:"version"`
	appanalytics.CreateRunRequest
}

var environmentPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

func loadRunFile(path string) (runFile, domexec.Plan, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return runFile{}, domexec.Plan{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var raw any
	if err := decoder.Decode(&raw); err != nil {
		return runFile{}, domexec.Plan{}, fmt.Errorf("parse run file: %w", err)
	}
	expanded, err := expandEnvironment(raw)
	if err != nil {
		return runFile{}, domexec.Plan{}, err
	}
	data, err = json.Marshal(expanded)
	if err != nil {
		return runFile{}, domexec.Plan{}, err
	}
	var file runFile
	if err := json.Unmarshal(data, &file); err != nil {
		return runFile{}, domexec.Plan{}, fmt.Errorf("decode run file: %w", err)
	}
	if file.Version != 1 {
		return runFile{}, domexec.Plan{}, fmt.Errorf("version must be 1")
	}
	if file.DatasetID != "" {
		return runFile{}, domexec.Plan{}, fmt.Errorf("database-backed datasets are not supported in standalone mode")
	}
	if file.Kind == "sequence" {
		return runFile{}, domexec.Plan{}, fmt.Errorf("sequence plans are not supported in standalone mode")
	}
	if err := appanalytics.ValidateCreateRunRequest(file.CreateRunRequest); err != nil {
		return runFile{}, domexec.Plan{}, err
	}
	plan, err := appanalytics.BuildExecutionPlan(file.CreateRunRequest)
	if err != nil {
		return runFile{}, domexec.Plan{}, err
	}
	return file, plan, nil
}

func expandEnvironment(value any) (any, error) {
	switch typed := value.(type) {
	case string:
		var missing string
		result := environmentPattern.ReplaceAllStringFunc(typed, func(match string) string {
			name := environmentPattern.FindStringSubmatch(match)[1]
			replacement, ok := os.LookupEnv(name)
			if !ok {
				missing = name
				return ""
			}
			return replacement
		})
		if missing != "" {
			return nil, fmt.Errorf("required environment variable %s is not set", missing)
		}
		return result, nil
	case []any:
		for index := range typed {
			expanded, err := expandEnvironment(typed[index])
			if err != nil {
				return nil, err
			}
			typed[index] = expanded
		}
	case map[string]any:
		for key := range typed {
			expanded, err := expandEnvironment(typed[key])
			if err != nil {
				return nil, err
			}
			typed[key] = expanded
		}
	}
	return value, nil
}
