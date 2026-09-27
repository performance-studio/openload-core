package main

import (
	"reflect"
	"strings"
	"testing"
)

const testModule = "openload-backend"

func TestLayeringViolations(t *testing.T) {
	coreRule, appRule, kitRule := layeringRules[0], layeringRules[1], layeringRules[2]

	tests := []struct {
		name string
		rule layeringRule
		pkgs []pkgImports
		want int
	}{
		{
			name: "core importing an adapter is a violation",
			rule: coreRule,
			pkgs: []pkgImports{{testModule + "/core/fleet", []string{testModule + "/adapters/fleet"}}},
			want: 1,
		},
		{
			name: "core importing core is fine",
			rule: coreRule,
			pkgs: []pkgImports{{testModule + "/core/fleet", []string{testModule + "/core/execution"}}},
			want: 0,
		},
		{
			name: "core importing itself is fine",
			rule: coreRule,
			pkgs: []pkgImports{{testModule + "/core/execution", []string{testModule + "/core/execution"}}},
			want: 0,
		},
		{
			name: "core importing stdlib and third-party is not this rule's business",
			rule: coreRule,
			pkgs: []pkgImports{{testModule + "/core/execution", []string{"context", "time", "github.com/gofiber/fiber/v3"}}},
			want: 0,
		},
		{
			name: "a use case importing a repository adapter is a violation",
			rule: appRule,
			pkgs: []pkgImports{{testModule + "/app/analytics", []string{testModule + "/adapters/persistence/postgres"}}},
			want: 1,
		},
		{
			name: "a use case importing core and platform is fine",
			rule: appRule,
			pkgs: []pkgImports{{testModule + "/app/analytics", []string{testModule + "/core/analytics", testModule + "/platform/randutil"}}},
			want: 0,
		},
		{
			name: "the kit importing app or adapters is a violation, and both are reported",
			rule: kitRule,
			pkgs: []pkgImports{{testModule + "/platform/config", []string{testModule + "/app/analytics", testModule + "/adapters/fleet"}}},
			want: 2,
		},
		{
			name: "the kit importing another kit package is fine",
			rule: kitRule,
			pkgs: []pkgImports{{testModule + "/platform/database", []string{testModule + "/platform/config"}}},
			want: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := layeringViolations(tc.pkgs, testModule, tc.rule)
			if len(got) != tc.want {
				t.Fatalf("got %d violation(s), want %d: %+v", len(got), tc.want, got)
			}
			for _, f := range got {
				if f.why == "" {
					t.Errorf("a finding without a reason is a rule nobody can follow: %+v", f)
				}
			}
		})
	}
}

func TestCoreFrameworkViolations(t *testing.T) {
	tests := []struct {
		name string
		pkgs []pkgImports
		want int
	}{
		{"net/http has no place in core", []pkgImports{{testModule + "/core/execution", []string{"net/http"}}}, 1},
		{"nor does a database driver", []pkgImports{{testModule + "/core/analytics", []string{"database/sql"}}}, 1},
		{"nor an ORM", []pkgImports{{testModule + "/core/project", []string{"gorm.io/gorm"}}}, 1},
		{"nor a websocket library", []pkgImports{{testModule + "/core/execution", []string{"github.com/coder/websocket"}}}, 1},
		{"the standard library is fine", []pkgImports{{testModule + "/core/scheduled", []string{"context", "time", "encoding/json"}}}, 0},
		{"one violation per import, not per package", []pkgImports{{testModule + "/core/execution", []string{"net/http", "database/sql"}}}, 2},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := coreFrameworkViolations(tc.pkgs, testModule); len(got) != tc.want {
				t.Fatalf("got %d violation(s), want %d: %+v", len(got), tc.want, got)
			}
		})
	}
}

func TestParseRegistered(t *testing.T) {
	// Shaped like the real router, including the group construction line, which
	// declares the /api/v1 prefix without registering anything.
	src := `
	app.Get("/health", analytics.Health)
	app.Get("/api/v1/app-info", appInfo.GetAppInfo)

	v1 := app.Group("/api/v1")
	v1.Get("/runs/:run_id", analytics.GetRun)
	v1.Delete("/runs/:run_id", analytics.DeleteRun)
	v1.Get("/runs/:run_id/progress", analytics.GetRunProgress)
	v1.Post("/projects/:project_iid/services/:service_iid/runs/archive", analytics.ArchiveServiceRuns)
`

	want := []string{
		"GET /health",
		"GET /api/v1/app-info",
		"GET /api/v1/runs/{run_id}",
		"DELETE /api/v1/runs/{run_id}",
		"GET /api/v1/runs/{run_id}/progress",
		"POST /api/v1/projects/{project_iid}/services/{service_iid}/runs/archive",
	}

	got := sortedUnique(parseRegistered(src))
	if !reflect.DeepEqual(got, sortedUnique(want)) {
		t.Errorf("parseRegistered =\n%v\nwant\n%v", got, sortedUnique(want))
	}
}

func TestParseRegisteredKeepsMethodsApart(t *testing.T) {
	// GET and DELETE on one path are two operations. Collapsing them to a single
	// path is what once hid 17 routes from this check.
	src := `v1.Get("/runs/:run_id", a.GetRun)
v1.Delete("/runs/:run_id", a.DeleteRun)`

	if got := sortedUnique(parseRegistered(src)); len(got) != 2 {
		t.Fatalf("got %d operation(s), want 2: %v", len(got), got)
	}
}

func TestParseDocumented(t *testing.T) {
	spec := []string{
		"paths:",
		"  /health:",
		"    get:",
		"      tags: [Ops]",
		"  /api/v1/runs/{run_id}:",
		"    get:",
		"      operationId: getRun",
		"    delete:",
		"      operationId: deleteRun",
		"components:",
		"  schemas:",
		"    Run:",
		"      type: object",
		"      properties:",
		"        id:",
		"          type: string",
	}

	want := []string{
		"GET /health",
		"GET /api/v1/runs/{run_id}",
		"DELETE /api/v1/runs/{run_id}",
	}

	got := sortedUnique(parseDocumented(spec))
	if !reflect.DeepEqual(got, sortedUnique(want)) {
		t.Errorf("parseDocumented =\n%v\nwant\n%v", got, sortedUnique(want))
	}
}

func TestInitDecl(t *testing.T) {
	tests := []struct {
		name string
		line string
		want bool
	}{
		{"a plain init function", "func init() {", true},
		{"without a body brace", "func init()", true},
		{"with a space before the parens", "func init () {", true},
		{"indented, which is still top level enough to see", "\tfunc init() {", true},
		{"a method called init is not an init function", "func (r *Registry) init() {", false},
		{"a longer name is a different function", "func initialize() {", false},
		{"a comment about it is not one", "// func init() is banned outside cmd/", false},
		{"the pattern that finds them does not match itself", "var initDecl = regexp.MustCompile(`^func init\\s*\\(\\s*\\)`)", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := initDecl.MatchString(strings.TrimLeft(tc.line, " \t"))
			if got != tc.want {
				t.Errorf("initDecl.MatchString(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}
