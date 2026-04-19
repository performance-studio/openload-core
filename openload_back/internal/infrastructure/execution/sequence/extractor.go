package sequence

import (
	"encoding/json"
	"regexp"

	"github.com/PaesslerAG/jsonpath"
)

// Extractor extracts values from HTTP responses using JSONPath or regex.
type Extractor struct {
	Source  string // "body" | "header" | "status"
	Rule    string // JSONPath or regex pattern
	VarName string // Variable name to store result
}

// Extract extracts a value from response data based on the extractor rule.
func (e *Extractor) Extract(statusCode int, headers map[string][]string, body []byte) (string, error) {
	switch e.Source {
	case "status":
		// Extract status code as string
		return string(rune(statusCode)), nil

	case "header":
		// Extract from response header using regex
		for _, values := range headers {
			if values != nil && len(values) > 0 {
				for _, val := range values {
					matches := regexp.MustCompile(e.Rule).FindStringSubmatch(val)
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
		matches := regexp.MustCompile(e.Rule).FindStringSubmatch(string(body))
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
		return string(rune(int(val)))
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
