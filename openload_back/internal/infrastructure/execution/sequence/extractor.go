package sequence

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"

	"github.com/PaesslerAG/jsonpath"
)

// Extractor extracts values from HTTP responses using JSONPath or regex.
type Extractor struct {
	Source  string // "body" | "header" | "status"
	Rule    string // JSONPath or regex pattern
	VarName string // Variable name to store result
	// Cached compiled regex (if Rule is a regex)
	compiledRegex *regexp.Regexp
}

// ValidateRule validates the extractor rule (must be valid regex or JSONPath).
// Call this at config time to catch errors early and prevent ReDoS at runtime.
func (e *Extractor) ValidateRule() error {
	if len(e.Rule) > 10000 {
		return fmt.Errorf("rule too long (max 10000 chars, got %d)", len(e.Rule))
	}
	// Attempt to compile as regex to catch syntax errors early
	if e.Source == "header" || e.Source == "body" {
		compiled, err := regexp.Compile(e.Rule)
		if err != nil {
			return fmt.Errorf("invalid regex rule: %w", err)
		}
		e.compiledRegex = compiled
	}
	return nil
}

// Extract extracts a value from response data based on the extractor rule.
func (e *Extractor) Extract(statusCode int, headers map[string][]string, body []byte) (string, error) {
	switch e.Source {
	case "status":
		return strconv.Itoa(statusCode), nil

	case "header":
		// Extract from response header using regex
		if e.compiledRegex == nil {
			return "", fmt.Errorf("regex not validated: call ValidateRule first")
		}
		for _, values := range headers {
			if values != nil && len(values) > 0 {
				for _, val := range values {
					matches := e.compiledRegex.FindStringSubmatch(val)
					if len(matches) > 1 {
						return matches[1], nil
					}
				}
			}
		}
		return "", nil

	case "body":
		// Try JSONPath first, fall back to regex
		var data interface{}
		if err := json.Unmarshal(body, &data); err == nil {
			// JSONPath extraction
			result, err := jsonpath.Get(e.Rule, data)
			if err == nil && result != nil {
				return stringify(result), nil
			}
		}

		// Fall back to regex
		if e.compiledRegex == nil {
			return "", fmt.Errorf("regex not validated: call ValidateRule first")
		}
		matches := e.compiledRegex.FindStringSubmatch(string(body))
		if len(matches) > 1 {
			return matches[1], nil
		}
		return "", nil

	default:
		return "", nil
	}
}

func stringify(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case bool:
		if val {
			return "true"
		}
		return "false"
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}
