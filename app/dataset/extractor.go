package dataset

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"time"

	"openload-backend/platform/randutil"
)

// getCompiledRegex returns a cached *regexp.Regexp for the given pattern.
// Uses a bounded cache (max 1000 entries); patterns that overflow the cache
// are compiled on demand each call.
func (uc *UseCase) getCompiledRegex(pattern string) (*regexp.Regexp, error) {
	if re, ok := uc.regexCache.load(pattern); ok {
		return re, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	uc.regexCache.store(pattern, re)
	return re, nil
}

// resolveTemplates replaces {{variable}} placeholders with RNG values or user-defined vars.
// Supported: {{uuid}}, {{timestamp}}, {{iso_date}}, {{random_int:min:max}}, {{random_string:n}},
// {{random_email}}, {{varname}} (user var lookup).
// NOTE: math/rand is used intentionally — values are synthetic test data, not security tokens.
func (uc *UseCase) resolveTemplates(s string, vars map[string]string) string {
	return templateRegex.ReplaceAllStringFunc(s, func(match string) string {
		inner := strings.TrimSpace(templateRegex.FindStringSubmatch(match)[1])
		parts := strings.Split(inner, ":")
		switch parts[0] {
		case "uuid":
			return randutil.GenerateUUID()
		case "timestamp":
			return strconv.FormatInt(time.Now().Unix(), 10)
		case "iso_date":
			return time.Now().Format("2006-01-02")
		case "random_int":
			minVal, maxVal := 0, 100
			if len(parts) >= 3 {
				fmt.Sscanf(parts[1], "%d", &minVal)
				fmt.Sscanf(parts[2], "%d", &maxVal)
			}
			if maxVal < minVal {
				maxVal = minVal
			}
			return strconv.Itoa(minVal + rand.Intn(maxVal-minVal+1))
		case "random_string":
			n := 8
			if len(parts) >= 2 {
				fmt.Sscanf(parts[1], "%d", &n)
				if n < 1 || n > 256 {
					n = 8
				}
			}
			return randutil.RandomAlphaString(n)
		case "random_email":
			return randutil.RandomAlphaString(8) + "@example.com"
		default:
			if v, ok := vars[parts[0]]; ok {
				return v
			}
			return match
		}
	})
}

func (uc *UseCase) extract(body string, ext DatasetExtractorRequest) any {
	if ext.ExtractorType == "regex" {
		re, err := uc.getCompiledRegex(ext.Path)
		if err != nil {
			return nil
		}
		matches := re.FindStringSubmatch(body)
		if len(matches) > 1 {
			return matches[1]
		}
		return nil
	}

	var data interface{}
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		return nil
	}

	return uc.getJSONPath(data, ext.Path)
}

func (uc *UseCase) getJSONPath(data interface{}, path string) interface{} {
	path = strings.TrimPrefix(path, "$.")
	path = strings.TrimPrefix(path, "$")
	if path == "" {
		return data
	}
	current := data
	for _, part := range strings.Split(path, ".") {
		current = uc.traverseJSONPart(current, part)
		if current == nil {
			return nil
		}
	}
	return current
}

func (uc *UseCase) getJSONPathArray(data interface{}, path string) []interface{} {
	result := uc.getJSONPath(data, path)
	if result == nil {
		return []interface{}{}
	}
	if arr, ok := result.([]interface{}); ok {
		return arr
	}
	return []interface{}{}
}

// traverseJSONPart handles a single path segment which may contain an array index.
// Supported: "field", "[N]", "field[N]".
func (uc *UseCase) traverseJSONPart(current interface{}, part string) interface{} {
	bracketIdx := strings.Index(part, "[")
	if bracketIdx < 0 {
		if m, ok := current.(map[string]interface{}); ok {
			return m[part]
		}
		return nil
	}

	if bracketIdx > 0 {
		key := part[:bracketIdx]
		m, ok := current.(map[string]interface{})
		if !ok {
			return nil
		}
		current = m[key]
	}

	// Apply each "[N]" accessor in sequence (handles "field[0][1]")
	remaining := part[bracketIdx:]
	for len(remaining) > 0 && remaining[0] == '[' {
		end := strings.Index(remaining, "]")
		if end < 0 {
			return nil
		}
		n, err := strconv.Atoi(remaining[1:end])
		if err != nil {
			return nil
		}
		arr, ok := current.([]interface{})
		if !ok || n < 0 || n >= len(arr) {
			return nil
		}
		current = arr[n]
		remaining = remaining[end+1:]
	}
	return current
}
