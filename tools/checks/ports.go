package main

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

// Enforces that nothing is wired behind the composition root's back. Two checks:
//
//  1. No func init() outside cmd/.
//     A package-level side effect is wiring you cannot see, and wiring belongs in
//     cmd/openload/main.go where it can be read. The single exception below is
//     listed with its reason, so adding another is a deliberate, reviewable act
//     rather than a quiet one.
//
//  2. core/ must not import a framework.
//     core holds entities and ports. A port that depends on a web framework, a
//     database driver or a gRPC stack is not a port, and importing one there would
//     make the vocabulary untestable and unswappable.
//
// initAllowed maps a file (relative, forward slashes) to why an init() is
// acceptable in it.
var initAllowed = map[string]string{
	"adapters/execution/grpc/runner.go": "gRPC codec registration: encoding.RegisterCodec writes to a global registry with no injection point",
}

// initDecl matches a top-level init declaration. A method named init is not an
// init function and does not match, because the receiver sits between func and
// the name.
var initDecl = regexp.MustCompile(`^func init\s*\(\s*\)`)

// coreForbiddenImports are the libraries that would turn core into an
// infrastructure layer.
var coreForbiddenImports = []string{
	"github.com/gofiber",
	"gorm.io/",
	"github.com/aws/",
	"github.com/ClickHouse",
	"github.com/coder/websocket",
	"google.golang.org/grpc",
	"github.com/jhump/",
	"github.com/robfig/cron",
	"database/sql",
	"net/http",
	"os/exec",
}

func ports(root string) result {
	res := result{
		problem: "port violation(s)",
		ok:      "ports OK  (no init() outside cmd, core is free of frameworks)",
	}

	initFindings, err := initOutsideCmd(root)
	if err != nil {
		return res.failed(err)
	}
	res.findings = append(res.findings, initFindings...)

	module, err := modulePath(root)
	if err != nil {
		return res.failed(err)
	}
	pkgs, err := goList(root, "./core/...")
	if err != nil {
		return res.failed(err)
	}
	if len(pkgs) == 0 {
		// Reporting OK for a core that could not be listed would be the worst
		// possible failure mode for a check like this one.
		return res.failed(fmt.Errorf("no packages under ./core/... - refusing to report a pass"))
	}
	res.findings = append(res.findings, coreFrameworkViolations(pkgs, module)...)

	return res
}

// initOutsideCmd walks the tree looking for a package-level init. cmd/ is skipped
// wholesale: that directory is the composition root, which is where wiring is
// allowed to live.
func initOutsideCmd(root string) ([]finding, error) {
	var out []finding

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "bin", "node_modules", "cmd":
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if _, ok := initAllowed[rel]; ok {
			return nil
		}

		lines, err := readLines(path)
		if err != nil {
			return err
		}
		for i, line := range lines {
			if initDecl.MatchString(strings.TrimLeft(line, " \t")) {
				out = append(out, finding{
					subject: fmt.Sprintf("VIOLATION  %s:%d  defines func init() outside cmd/", rel, i+1),
					why:     "wiring belongs in cmd/openload/main.go, where it can be read",
				})
			}
		}
		return nil
	})
	return out, err
}

// coreFrameworkViolations is pure, so the rule can be tested without a checkout.
func coreFrameworkViolations(pkgs []pkgImports, module string) []finding {
	var out []finding

	for _, pkg := range pkgs {
		subject := strings.TrimPrefix(pkg.path, module+"/")
		for _, imp := range pkg.imports {
			for _, bad := range coreForbiddenImports {
				if strings.HasPrefix(imp, bad) {
					out = append(out, finding{
						subject: "VIOLATION  " + subject + "  imports  " + imp,
						why:     "core holds entities and ports; move this into an adapter",
					})
				}
			}
		}
	}
	return out
}
