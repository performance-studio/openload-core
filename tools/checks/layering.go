package main

import (
	"fmt"
	"strings"
)

// Enforces the dependency rules that make the parts swappable. The rules, and why
// each one exists:
//
//	core/      entities + ports   must not import any other package of this module.
//	                              core is the vocabulary. A port that imports an
//	                              implementation is not a port.
//
//	app/       use cases          must not import adapters/. This is the seam that
//	                              makes a run engine, a repository or a coordinator
//	                              replaceable without touching a use case. It was
//	                              made true by hand; this keeps it true.
//
//	platform/  shared kit         must not import app/ or adapters/. Everything may
//	                              depend on the kit; the kit may not depend on the
//	                              things that depend on it.
//
// Deliberately allowed: adapters may import each other and may import app (a driver
// calling a use case is normal - adapters/scheduler does exactly that), and cmd/ may
// import anything, because it is the composition root.
type layeringRule struct {
	bucket    string
	forbidden []string // prefixes relative to the module; "*" means anything in it
	why       string
}

var layeringRules = []layeringRule{
	{"core", []string{"*"}, "core holds entities and ports only"},
	{"app", []string{"adapters/"}, "a use case must not know how anything is implemented"},
	{"platform", []string{"app/", "adapters/"}, "the shared kit must not depend on what depends on it"},
}

func layering(root string) result {
	res := result{
		problem: "layering violation(s)",
		ok:      "layering OK  (core -> nothing, app -> core, platform -> core)",
	}

	module, err := modulePath(root)
	if err != nil {
		return res.failed(err)
	}

	for _, rule := range layeringRules {
		pkgs, err := goList(root, "./"+rule.bucket+"/...")
		if err != nil {
			return res.failed(err)
		}
		if len(pkgs) == 0 {
			// A bucket that lists no packages means the pattern or the checkout is
			// wrong, and an empty rule set would otherwise report a pass.
			return res.failed(fmt.Errorf("no packages under ./%s/... - refusing to report a pass", rule.bucket))
		}
		res.findings = append(res.findings, layeringViolations(pkgs, module, rule)...)
	}
	return res
}

// layeringViolations is pure, so the rule can be tested without a checkout.
func layeringViolations(pkgs []pkgImports, module string, rule layeringRule) []finding {
	var out []finding

	for _, pkg := range pkgs {
		subject := strings.TrimPrefix(pkg.path, module+"/")
		for _, imp := range pkg.imports {
			if !strings.HasPrefix(imp, module+"/") {
				continue // stdlib and third-party are not this rule's business
			}
			rel := strings.TrimPrefix(imp, module+"/")
			if rel == subject || strings.HasPrefix(rel, rule.bucket+"/") {
				continue // itself, or the same bucket, which is always fine
			}
			for _, forbidden := range rule.forbidden {
				if forbidden == "*" || strings.HasPrefix(rel, forbidden) {
					out = append(out, finding{
						subject: "VIOLATION  " + subject + "  imports  " + rel,
						why:     rule.why,
					})
					break
				}
			}
		}
	}
	return out
}
