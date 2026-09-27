package execution

import (
	"fmt"
	"regexp"
)

// MaxExtractorRuleLen is the longest extractor rule accepted at config time.
// Bounded so an accidental or hostile rule cannot make the extractor engine do
// unbounded work (ReDoS).
const MaxExtractorRuleLen = 10000

// CompileExtractorRule validates an extractor rule at config time and returns
// the compiled regex when one is required.
//
//   - "header" and "body" fall back to regex matching, so the rule must compile
//   - "status" needs no rule at all
//
// A (nil, nil) result means "valid, no regex needed".
func CompileExtractorRule(source, rule string) (*regexp.Regexp, error) {
	if len(rule) > MaxExtractorRuleLen {
		return nil, fmt.Errorf("rule too long (max %d chars, got %d)", MaxExtractorRuleLen, len(rule))
	}
	if source == "header" || source == "body" {
		compiled, err := regexp.Compile(rule)
		if err != nil {
			return nil, fmt.Errorf("invalid regex rule: %w", err)
		}
		return compiled, nil
	}
	return nil, nil
}

// ValidateExtractorRule validates a rule without retaining the compiled regex.
// Use this where only the config-time check is wanted — for example when
// rejecting a bad run request before any work is queued.
func ValidateExtractorRule(source, rule string) error {
	_, err := CompileExtractorRule(source, rule)
	return err
}
