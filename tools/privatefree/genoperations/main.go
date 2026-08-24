// Command genoperations preserves public CRUD routing metadata from ignored
// generated Swagger sources without compiling the private generated runtime.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	modulePath    = "github.com/volterraedge/terraform-provider-volterra"
	defaultOutput = "internal/compat/vesapi/zz_generated_object_operations.go"
)

type operationDefinition struct {
	objectType     string
	collectionPath string
	itemPath       string
	source         string
}

type swaggerDocument struct {
	Paths map[string]swaggerPath `json:"paths"`
}

type swaggerPath struct {
	Get    *swaggerOperation `json:"get"`
	Post   *swaggerOperation `json:"post"`
	Put    *swaggerOperation `json:"put"`
	Delete *swaggerOperation `json:"delete"`
}

type swaggerOperation struct {
	OperationID string `json:"operationId"`
}

type objectReference struct {
	objectType string
	sources    []string
}

func main() {
	repoRoot := flag.String("repo", ".", "Terraform provider repository root")
	output := flag.String("output", defaultOutput, "generated Go output, relative to the repository root")
	flag.Parse()

	definitions, err := collectOperations(filepath.Join(*repoRoot, "pbgo"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	source, err := renderOperations(definitions)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	outputPath := *output
	if !filepath.IsAbs(outputPath) {
		outputPath = filepath.Join(*repoRoot, outputPath)
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(outputPath, source, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	missing, err := findMissingProductionOperations(*repoRoot, definitions)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("object operations generated: %d\n", len(definitions))
	if len(missing) != 0 {
		fmt.Fprintln(os.Stderr, "missing/custom-only ObjectType references (no public CRUD Swagger operation):")
		for _, reference := range missing {
			fmt.Fprintf(os.Stderr, "  %s (%s)\n", reference.objectType, strings.Join(reference.sources, ", "))
		}
	}
}

func collectOperations(pbgoRoot string) (map[string]operationDefinition, error) {
	definitions := map[string]operationDefinition{}
	err := filepath.WalkDir(pbgoRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Name() != "public_crudapi.vesapi.go" {
			return nil
		}
		objectPath := filepath.Join(filepath.Dir(path), "object.vesobj.go")
		objectType, err := parseObjectType(objectPath)
		if err != nil {
			return fmt.Errorf("derive operation from %s: %w", path, err)
		}
		document, err := parseSwagger(path)
		if err != nil {
			return err
		}
		definition, complete, err := deriveOperation(objectType, path, document)
		if err != nil {
			return err
		}
		if !complete {
			return nil
		}
		if previous, exists := definitions[objectType]; exists {
			if previous.collectionPath != definition.collectionPath || previous.itemPath != definition.itemPath {
				return fmt.Errorf("%s: operation for %q conflicts with %s", path, objectType, previous.source)
			}
			return nil
		}
		definitions[objectType] = definition
		return nil
	})
	if err != nil {
		return nil, err
	}
	return definitions, nil
}

func parseObjectType(path string) (string, error) {
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return "", fmt.Errorf("parse %s: %w", path, err)
	}
	for _, declaration := range parsed.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for index, name := range valueSpec.Names {
				if name.Name != "ObjectType" || index >= len(valueSpec.Values) {
					continue
				}
				literal, ok := valueSpec.Values[index].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return "", fmt.Errorf("%s: ObjectType is not a string literal", path)
				}
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					return "", fmt.Errorf("%s: decode ObjectType: %w", path, err)
				}
				return value, nil
			}
		}
	}
	return "", fmt.Errorf("%s: ObjectType constant not found", path)
}

func parseSwagger(path string) (swaggerDocument, error) {
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return swaggerDocument{}, fmt.Errorf("parse %s: %w", path, err)
	}
	for _, declaration := range parsed.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok || general.Tok != token.VAR {
			continue
		}
		for _, spec := range general.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for index, name := range valueSpec.Names {
				if name.Name != "APISwaggerJSON" || index >= len(valueSpec.Values) {
					continue
				}
				literal, ok := valueSpec.Values[index].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return swaggerDocument{}, fmt.Errorf("%s: APISwaggerJSON is not a string literal", path)
				}
				encoded, err := strconv.Unquote(literal.Value)
				if err != nil {
					return swaggerDocument{}, fmt.Errorf("%s: decode APISwaggerJSON: %w", path, err)
				}
				var document swaggerDocument
				if err := json.Unmarshal([]byte(encoded), &document); err != nil {
					return swaggerDocument{}, fmt.Errorf("%s: parse APISwaggerJSON: %w", path, err)
				}
				return document, nil
			}
		}
	}
	return swaggerDocument{}, fmt.Errorf("%s: APISwaggerJSON variable not found", path)
}

func deriveOperation(objectType, source string, document swaggerDocument) (operationDefinition, bool, error) {
	collectionCandidates := map[string]struct{}{}
	itemCandidates := map[string]struct{}{}
	for path, operations := range document.Paths {
		methods := map[string]*swaggerOperation{
			"get": operations.Get, "post": operations.Post,
			"put": operations.Put, "delete": operations.Delete,
		}
		for method, operation := range methods {
			if operation == nil {
				continue
			}
			suffix := operationSuffix(operation.OperationID)
			switch {
			case method == "post" && suffix == "Create":
				collectionCandidates[normalizePath(path)] = struct{}{}
			case method == "get" && suffix == "Get",
				method == "put" && suffix == "Replace",
				method == "delete" && suffix == "Delete":
				itemCandidates[normalizePath(path)] = struct{}{}
			}
		}
	}
	if len(collectionCandidates) == 0 || len(itemCandidates) == 0 {
		return operationDefinition{}, false, nil
	}
	collectionPath, err := onlyPath(collectionCandidates)
	if err != nil {
		return operationDefinition{}, false, fmt.Errorf("%s: %s collection path: %w", source, objectType, err)
	}
	itemPath, err := onlyPath(itemCandidates)
	if err != nil {
		return operationDefinition{}, false, fmt.Errorf("%s: %s item path: %w", source, objectType, err)
	}
	return operationDefinition{
		objectType:     objectType,
		collectionPath: collectionPath,
		itemPath:       itemPath,
		source:         source,
	}, true, nil
}

func operationSuffix(operationID string) string {
	separator := strings.LastIndexByte(operationID, '.')
	if separator == -1 {
		return operationID
	}
	return operationID[separator+1:]
}

func normalizePath(path string) string {
	return strings.NewReplacer(
		"{metadata.namespace}", "{namespace}",
		"{metadata.name}", "{name}",
	).Replace(path)
}

func onlyPath(candidates map[string]struct{}) (string, error) {
	if len(candidates) == 0 {
		return "", fmt.Errorf("not found")
	}
	paths := make([]string, 0, len(candidates))
	for path := range candidates {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if len(paths) != 1 {
		return "", fmt.Errorf("inconsistent candidates: %s", strings.Join(paths, ", "))
	}
	return paths[0], nil
}

func renderOperations(definitions map[string]operationDefinition) ([]byte, error) {
	objectTypes := make([]string, 0, len(definitions))
	for objectType := range definitions {
		objectTypes = append(objectTypes, objectType)
	}
	sort.Strings(objectTypes)

	var source bytes.Buffer
	source.WriteString("// Code generated by genoperations. DO NOT EDIT.\n\n")
	source.WriteString("package vesapi\n\n")
	source.WriteString("var generatedObjectOperations = map[string]objectOperation{\n")
	for _, objectType := range objectTypes {
		definition := definitions[objectType]
		fmt.Fprintf(&source, "\t%q: {collectionPath: %q, itemPath: %q},\n", objectType, definition.collectionPath, definition.itemPath)
	}
	source.WriteString("}\n")
	formatted, err := format.Source(source.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated object operations: %w", err)
	}
	return formatted, nil
}

func findMissingProductionOperations(repoRoot string, definitions map[string]operationDefinition) ([]objectReference, error) {
	objectTypesByImport, err := indexObjectTypes(repoRoot)
	if err != nil {
		return nil, err
	}
	references := map[string]map[string]struct{}{}
	volterraRoot := filepath.Join(repoRoot, "volterra")
	entries, err := os.ReadDir(volterraRoot)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", volterraRoot, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(volterraRoot, entry.Name())
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		aliases := map[string]string{}
		for _, imported := range parsed.Imports {
			importPath, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				return nil, fmt.Errorf("%s: decode import: %w", path, err)
			}
			alias := filepath.Base(importPath)
			if imported.Name != nil {
				alias = imported.Name.Name
			}
			if objectType, ok := objectTypesByImport[importPath]; ok {
				aliases[alias] = objectType
			}
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "ObjectType" {
				return true
			}
			identifier, ok := selector.X.(*ast.Ident)
			if !ok {
				return true
			}
			objectType, ok := aliases[identifier.Name]
			if !ok {
				return true
			}
			if references[objectType] == nil {
				references[objectType] = map[string]struct{}{}
			}
			relative, relErr := filepath.Rel(repoRoot, path)
			if relErr != nil {
				relative = path
			}
			references[objectType][fmt.Sprintf("%s:%d", filepath.ToSlash(relative), fset.Position(selector.Pos()).Line)] = struct{}{}
			return true
		})
	}

	var missing []objectReference
	for objectType, sources := range references {
		if _, exists := definitions[objectType]; exists {
			continue
		}
		sortedSources := make([]string, 0, len(sources))
		for source := range sources {
			sortedSources = append(sortedSources, source)
		}
		sort.Strings(sortedSources)
		missing = append(missing, objectReference{objectType: objectType, sources: sortedSources})
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i].objectType < missing[j].objectType })
	return missing, nil
}

func indexObjectTypes(repoRoot string) (map[string]string, error) {
	result := map[string]string{}
	pbgoRoot := filepath.Join(repoRoot, "pbgo")
	err := filepath.WalkDir(pbgoRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Name() != "object.vesobj.go" {
			return nil
		}
		objectType, err := parseObjectType(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(repoRoot, filepath.Dir(path))
		if err != nil {
			return err
		}
		result[modulePath+"/"+filepath.ToSlash(relative)] = objectType
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
