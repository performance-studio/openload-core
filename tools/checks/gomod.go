package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// repoRoot walks up from the working directory to the module root, so the checks
// work from a subdirectory as well as from the top of the checkout.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above " + dir + " - run this from the repository")
		}
		dir = parent
	}
}

// modulePath reads the module path out of go.mod rather than hardcoding it, so
// these checks keep working if the module is ever renamed.
func modulePath(root string) (string, error) {
	f, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "module "); ok {
			return strings.TrimSpace(rest), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", errors.New("no module directive in go.mod")
}

// pkgImports is one package and what it imports, as reported by go list.
type pkgImports struct {
	path    string
	imports []string
}

// goList asks the toolchain what is really imported instead of grepping for
// import lines: build tags, platform-specific files and test imports would all
// make a grep lie.
func goList(root, pattern string) ([]pkgImports, error) {
	cmd := exec.Command("go", "list", "-f", "{{.ImportPath}}|{{range .Imports}}{{.}} {{end}}", pattern)
	cmd.Dir = root

	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, fmt.Errorf("go list %s: %s", pattern, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("go list %s: %w", pattern, err)
	}
	return parseGoList(string(out)), nil
}

// parseGoList reads the "importpath|import import import" template output.
func parseGoList(out string) []pkgImports {
	var pkgs []pkgImports
	for _, line := range strings.Split(out, "\n") {
		path, imports, ok := strings.Cut(strings.TrimSpace(line), "|")
		if !ok || path == "" {
			continue
		}
		pkgs = append(pkgs, pkgImports{path: path, imports: strings.Fields(imports)})
	}
	return pkgs
}

// readLines returns a file's lines without their terminators. Everything in this
// repository is CRLF in the working tree, so callers never see a trailing \r.
func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var lines []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		lines = append(lines, strings.TrimSuffix(scanner.Text(), "\r"))
	}
	return lines, scanner.Err()
}

func readFileString(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func sortedUnique(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}

// runGo runs a go subcommand with its output left where the user can see it.
func runGo(root string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
