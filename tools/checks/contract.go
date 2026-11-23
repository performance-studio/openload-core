package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// The UI is a separate repository and a separate checkout, so the OpenAPI spec is
// the only part of this one it can read. That makes the spec part of the contract
// rather than documentation of it, and this check is what keeps the two sides
// agreeing:
//
//	registered in code but not documented  -> the spec is incomplete, and a UI
//	                                          author has to read Go instead
//	documented but not registered          -> the spec promises something absent
//
// Path parameters are normalised, because Go's :run_id and OpenAPI's {run_id} are
// the same route. Methods are not collapsed: the unit compared is METHOD + path,
// so a route registered with a verb the spec does not document is caught too.
const (
	routerFile = "adapters/http/router/router.go"
	specFile   = "adapters/http/openapi/spec/openapi.yaml"
)

// contractExempt are routes that are registered on purpose but kept out of the
// public contract. Each one needs a reason.
var contractExempt = map[string]string{
	"GET /monitor": "ops dashboard, opt-in behind ENABLE_MONITOR; not part of the public API",
}

var (
	routeCall   = regexp.MustCompile(`(app|v1)\.(Get|Post|Put|Delete|Patch)\("([^"]+)"`)
	pathParam   = regexp.MustCompile(`:(\w+)`)
	specPathKey = regexp.MustCompile(`^ {2}(/\S+):\s*$`)
	specMethod  = regexp.MustCompile(`^ {4}(get|post|put|delete|patch):\s*$`)
)

func contract(root string) result {
	res := result{
		problem: "contract drift(s)",
		ok:      "contract OK  (every registered route is documented, and nothing documented is missing)",
	}

	router, err := readFileString(filepath.Join(root, routerFile))
	if err != nil {
		return res.failed(err)
	}
	specLines, err := readLines(filepath.Join(root, specFile))
	if err != nil {
		return res.failed(err)
	}

	registered := sortedUnique(parseRegistered(router))
	documented := sortedUnique(parseDocumented(specLines))
	if len(registered) == 0 || len(documented) == 0 {
		// Both sides are parsed by pattern. If either one stops matching - the
		// router is restructured, the spec is reformatted - the two empty sets
		// would agree with each other and the check would pass on nothing.
		return res.failed(errors.New("parsed no routes or no operations - refusing to report a pass"))
	}

	res.summary = fmt.Sprintf("routes registered: %d   operations documented: %d   exempt: %d",
		len(registered), len(documented), len(contractExempt))

	for _, route := range registered {
		if _, exempt := contractExempt[route]; exempt {
			continue
		}
		if !contains(documented, route) {
			res.findings = append(res.findings, finding{
				section: "REGISTERED BUT NOT DOCUMENTED - the spec is incomplete:",
				subject: route,
			})
		}
	}
	for _, operation := range documented {
		if !contains(registered, operation) {
			res.findings = append(res.findings, finding{
				section: "DOCUMENTED BUT NOT REGISTERED - the spec promises something absent:",
				subject: operation,
			})
		}
	}
	for _, problem := range openAPIContractProblems(root) {
		res.findings = append(res.findings, finding{
			section: "OPENAPI SCHEMA DRIFT - request and success response bodies must be typed:",
			subject: problem,
		})
	}
	return res
}

// parseRegistered turns a router file into "METHOD /path" pairs, in the form the
// spec writes them.
func parseRegistered(src string) []string {
	var out []string

	for _, m := range routeCall.FindAllStringSubmatch(src, -1) {
		prefix := ""
		if m[1] == "v1" {
			prefix = "/api/v1"
		}
		out = append(out, strings.ToUpper(m[2])+" "+prefix+pathParam.ReplaceAllString(m[3], "{$1}"))
	}
	return out
}

// parseDocumented walks the spec as a state machine - a two-space path key,
// followed by its four-space method keys - so a method can never be attributed to
// the wrong path.
func parseDocumented(lines []string) []string {
	var out []string

	current := ""
	for _, line := range lines {
		if m := specPathKey.FindStringSubmatch(line); m != nil {
			current = m[1]
			continue
		}
		if current == "" {
			continue
		}
		if m := specMethod.FindStringSubmatch(line); m != nil {
			out = append(out, strings.ToUpper(m[1])+" "+current)
		}
	}
	return out
}
