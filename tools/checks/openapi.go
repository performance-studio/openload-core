package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

func openAPIContractProblems(root string) []string {
	document, err := openapi3.NewLoader().LoadFromFile(filepath.Join(root, specFile))
	if err != nil {
		return []string{fmt.Sprintf("load OpenAPI document: %v", err)}
	}
	if err := document.Validate(context.Background()); err != nil {
		return []string{fmt.Sprintf("validate OpenAPI document: %v", err)}
	}

	var problems []string
	for path, pathItem := range document.Paths.Map() {
		for method, operation := range pathItem.Operations() {
			label := method + " " + path
			security := document.Security
			if operation.Security != nil {
				security = *operation.Security
			}
			if len(security) > 0 && operation.Responses.Value("401") == nil {
				problems = append(problems, label+" requires authentication but does not document a 401 response")
			}
			if operation.RequestBody != nil && operation.RequestBody.Value != nil {
				media := operation.RequestBody.Value.Content.Get("application/json")
				if media == nil || genericOpenAPISchema(media.Schema) {
					problems = append(problems, label+" request body must use a typed JSON schema")
				}
			}
			for status, response := range operation.Responses.Map() {
				if len(status) != 3 || status[0] != '2' || response.Value == nil || response.Value.Content == nil {
					continue
				}
				media := response.Value.Content.Get("application/json")
				if media == nil || genericOpenAPISchema(media.Schema) {
					problems = append(problems, label+" "+status+" response must use a typed JSON schema")
				}
			}
		}
	}
	return problems
}

func genericOpenAPISchema(ref *openapi3.SchemaRef) bool {
	if ref == nil {
		return true
	}
	if ref.Ref != "" {
		return strings.HasSuffix(ref.Ref, "/GenericObject")
	}
	if ref.Value == nil || ref.Value.IsEmpty() {
		return true
	}
	if ref.Value.Type.Is(openapi3.TypeObject) && len(ref.Value.Properties) == 0 &&
		len(ref.Value.AllOf) == 0 && len(ref.Value.OneOf) == 0 && len(ref.Value.AnyOf) == 0 {
		return true
	}
	if ref.Value.Type.Is(openapi3.TypeArray) && ref.Value.Items != nil && ref.Value.Items.Ref == "" {
		item := ref.Value.Items.Value
		return item == nil || item.IsEmpty() ||
			(item.Type.Is(openapi3.TypeObject) && len(item.Properties) == 0)
	}
	return false
}
