package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeOpenAPISpec(t *testing.T, responseSchema string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "adapters", "http", "openapi", "spec")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	spec := `openapi: 3.0.3
info:
  title: Test
  version: 1.0.0
paths:
  /test:
    get:
      operationId: getTest
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
` + responseSchema
	if err := os.WriteFile(filepath.Join(dir, "openapi.yaml"), []byte(spec), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestOpenAPIContractProblemsAcceptsTypedResponse(t *testing.T) {
	root := writeOpenAPISpec(t, "                type: object\n                properties:\n                  ok:\n                    type: boolean\n")
	if problems := openAPIContractProblems(root); len(problems) != 0 {
		t.Fatalf("expected typed response to pass, got %v", problems)
	}
}

func TestOpenAPIContractProblemsRejectsGenericResponse(t *testing.T) {
	root := writeOpenAPISpec(t, "                type: object\n                additionalProperties: true\n")
	problems := openAPIContractProblems(root)
	if len(problems) != 1 {
		t.Fatalf("expected one generic response problem, got %v", problems)
	}
}

func TestOpenAPIContractProblemsRejectsUnresolvedReference(t *testing.T) {
	root := writeOpenAPISpec(t, "                $ref: '#/components/schemas/Missing'\n")
	if problems := openAPIContractProblems(root); len(problems) == 0 {
		t.Fatal("expected unresolved schema reference to fail")
	}
}

func TestOpenAPIContractProblemsRequiresUnauthorizedResponse(t *testing.T) {
	root := writeOpenAPISpec(t, "                type: object\n                properties:\n                  ok:\n                    type: boolean\n")
	path := filepath.Join(root, "adapters", "http", "openapi", "spec", "openapi.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	secured := strings.Replace(string(data), "paths:\n", "security:\n  - BearerAuth: []\npaths:\n", 1) +
		"components:\n  securitySchemes:\n    BearerAuth:\n      type: http\n      scheme: bearer\n"
	if err := os.WriteFile(path, []byte(secured), 0o600); err != nil {
		t.Fatal(err)
	}
	problems := openAPIContractProblems(root)
	if len(problems) != 1 || !strings.Contains(problems[0], "401") {
		t.Fatalf("expected one missing 401 problem, got %v", problems)
	}
}
