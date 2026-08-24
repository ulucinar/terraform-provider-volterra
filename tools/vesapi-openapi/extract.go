package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strconv"
	"strings"
)

const outputSchemaVersion = 1

var defaultServiceSlugs = map[string]string{
	"ves.io.schema.ip_prefix_set.API": "config",
	"ves.io.schema.namespace.API":     "web",
}

type output struct {
	SchemaVersion int         `json:"schema_version"`
	Operations    []operation `json:"operations"`
}

type operation struct {
	OperationID        string              `json:"operation_id"`
	HTTPMethod         string              `json:"http_method"`
	InternalPath       string              `json:"internal_path"`
	PublicPath         string              `json:"public_path"`
	RequestSchemaRefs  []string            `json:"request_schema_refs"`
	ResponseSchemaRefs []responseSchemaRef `json:"response_schema_refs"`
}

type responseSchemaRef struct {
	StatusCode string   `json:"status_code"`
	Refs       []string `json:"refs"`
}

type swaggerDocument struct {
	Paths map[string]json.RawMessage `json:"paths"`
}

type swaggerOperation struct {
	OperationID string                     `json:"operationId"`
	Parameters  []swaggerParameter         `json:"parameters"`
	Responses   map[string]swaggerResponse `json:"responses"`
}

type swaggerParameter struct {
	In     string          `json:"in"`
	Schema json.RawMessage `json:"schema"`
}

type swaggerResponse struct {
	Schema json.RawMessage `json:"schema"`
}

type extractOptions struct {
	APIPrefix    string
	ServiceSlugs map[string]string
}

func defaultExtractOptions() extractOptions {
	slugs := make(map[string]string, len(defaultServiceSlugs))
	for service, slug := range defaultServiceSlugs {
		slugs[service] = slug
	}
	return extractOptions{APIPrefix: "/api", ServiceSlugs: slugs}
}

func extractFiles(paths []string, opts extractOptions) (output, error) {
	var operations []operation
	seen := make(map[string]struct{})
	for _, path := range paths {
		contents, err := os.ReadFile(path)
		if err != nil {
			return output{}, fmt.Errorf("read %s: %w", path, err)
		}
		extracted, err := extractSource(path, contents, opts)
		if err != nil {
			return output{}, err
		}
		for _, op := range extracted {
			key := op.HTTPMethod + " " + op.PublicPath
			if _, exists := seen[key]; exists {
				return output{}, fmt.Errorf("duplicate operation %s", key)
			}
			seen[key] = struct{}{}
			operations = append(operations, op)
		}
	}

	sort.Slice(operations, func(i, j int) bool {
		if operations[i].PublicPath != operations[j].PublicPath {
			return operations[i].PublicPath < operations[j].PublicPath
		}
		if operations[i].OperationID != operations[j].OperationID {
			return operations[i].OperationID < operations[j].OperationID
		}
		return operations[i].HTTPMethod < operations[j].HTTPMethod
	})
	return output{SchemaVersion: outputSchemaVersion, Operations: operations}, nil
}

func extractSource(filename string, source []byte, opts extractOptions) ([]operation, error) {
	swaggerJSON, err := embeddedSwaggerJSON(filename, source)
	if err != nil {
		return nil, err
	}

	var swagger swaggerDocument
	if err := json.Unmarshal([]byte(swaggerJSON), &swagger); err != nil {
		return nil, fmt.Errorf("decode APISwaggerJSON in %s: %w", filename, err)
	}

	var operations []operation
	for path, rawPathItem := range swagger.Paths {
		var pathItem map[string]json.RawMessage
		if err := json.Unmarshal(rawPathItem, &pathItem); err != nil {
			return nil, fmt.Errorf("decode path %q in %s: %w", path, filename, err)
		}
		for method, rawOperation := range pathItem {
			method = strings.ToUpper(method)
			if !isHTTPMethod(method) {
				continue
			}
			var swaggerOp swaggerOperation
			if err := json.Unmarshal(rawOperation, &swaggerOp); err != nil {
				return nil, fmt.Errorf("decode %s %s in %s: %w", method, path, filename, err)
			}
			if swaggerOp.OperationID == "" {
				return nil, fmt.Errorf("%s %s in %s has no operationId", method, path, filename)
			}

			service := serviceFromOperationID(swaggerOp.OperationID)
			slug, ok := opts.ServiceSlugs[service]
			if !ok {
				return nil, fmt.Errorf("no API gateway service slug for %q (operation %q)", service, swaggerOp.OperationID)
			}

			op := operation{
				OperationID:        swaggerOp.OperationID,
				HTTPMethod:         method,
				InternalPath:       path,
				PublicPath:         publicPath(opts.APIPrefix, slug, path),
				RequestSchemaRefs:  requestRefs(swaggerOp.Parameters),
				ResponseSchemaRefs: responseRefs(swaggerOp.Responses),
			}
			operations = append(operations, op)
		}
	}
	return operations, nil
}

func embeddedSwaggerJSON(filename string, source []byte) (string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), filename, source, 0)
	if err != nil {
		return "", fmt.Errorf("parse %s: %w", filename, err)
	}

	var values []string
	ast.Inspect(file, func(node ast.Node) bool {
		decl, ok := node.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range decl.Names {
			if name.Name != "APISwaggerJSON" || i >= len(decl.Values) {
				continue
			}
			literal, ok := decl.Values[i].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				continue
			}
			value, unquoteErr := strconv.Unquote(literal.Value)
			if unquoteErr == nil {
				values = append(values, value)
			}
		}
		return true
	})

	switch len(values) {
	case 0:
		return "", fmt.Errorf("%s does not contain a string variable named APISwaggerJSON", filename)
	case 1:
		return values[0], nil
	default:
		return "", fmt.Errorf("%s contains more than one APISwaggerJSON variable", filename)
	}
}

func serviceFromOperationID(operationID string) string {
	if dot := strings.LastIndexByte(operationID, '.'); dot >= 0 {
		return operationID[:dot]
	}
	return operationID
}

func publicPath(apiPrefix, slug, internalPath string) string {
	remainder := strings.TrimPrefix(internalPath, "/public")
	return strings.TrimRight(apiPrefix, "/") + "/" + strings.Trim(slug, "/") + "/" + strings.TrimLeft(remainder, "/")
}

func requestRefs(parameters []swaggerParameter) []string {
	refs := make(map[string]struct{})
	for _, parameter := range parameters {
		if parameter.In == "body" {
			collectRefs(parameter.Schema, refs)
		}
	}
	return sortedKeys(refs)
}

func responseRefs(responses map[string]swaggerResponse) []responseSchemaRef {
	statusCodes := make([]string, 0, len(responses))
	for statusCode := range responses {
		statusCodes = append(statusCodes, statusCode)
	}
	sort.Strings(statusCodes)

	result := make([]responseSchemaRef, 0, len(statusCodes))
	for _, statusCode := range statusCodes {
		refs := make(map[string]struct{})
		collectRefs(responses[statusCode].Schema, refs)
		if len(refs) > 0 {
			result = append(result, responseSchemaRef{StatusCode: statusCode, Refs: sortedKeys(refs)})
		}
	}
	return result
}

func collectRefs(raw json.RawMessage, refs map[string]struct{}) {
	if len(raw) == 0 {
		return
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return
	}
	var visit func(any)
	visit = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			if ref, ok := typed["$ref"].(string); ok {
				refs[ref] = struct{}{}
			}
			for _, child := range typed {
				visit(child)
			}
		case []any:
			for _, child := range typed {
				visit(child)
			}
		}
	}
	visit(value)
}

func sortedKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func isHTTPMethod(method string) bool {
	switch method {
	case "DELETE", "GET", "HEAD", "OPTIONS", "PATCH", "POST", "PUT", "TRACE":
		return true
	default:
		return false
	}
}
