package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestExtractFixturesDeterministically(t *testing.T) {
	opts := defaultExtractOptions()
	paths := []string{
		filepath.Join("testdata", "ip_prefix_set.vesapi.go"),
		filepath.Join("testdata", "namespace.vesapi.go"),
	}
	result, err := extractFiles(paths, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Operations) != 4 {
		t.Fatalf("got %d operations, want 4", len(result.Operations))
	}

	got := result.Operations
	if got[0].OperationID != "ves.io.schema.ip_prefix_set.API.Create" || got[0].PublicPath != "/api/config/namespaces/{metadata.namespace}/ip_prefix_sets" {
		t.Fatalf("unexpected first operation: %#v", got[0])
	}
	if want := []string{"#/definitions/ip_prefix_setCreateRequest"}; !reflect.DeepEqual(got[0].RequestSchemaRefs, want) {
		t.Fatalf("request refs = %#v, want %#v", got[0].RequestSchemaRefs, want)
	}
	if len(got[0].ResponseSchemaRefs) != 1 || got[0].ResponseSchemaRefs[0].Refs[0] != "#/definitions/ip_prefix_setCreateResponse" {
		t.Fatalf("unexpected response refs: %#v", got[0].ResponseSchemaRefs)
	}
	if got[2].OperationID != "ves.io.schema.namespace.API.Create" || got[2].PublicPath != "/api/web/namespaces" {
		t.Fatalf("unexpected namespace operation: %#v", got[2])
	}

	reversed, err := extractFiles([]string{paths[1], paths[0]}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result, reversed) {
		t.Fatal("output depends on input file order")
	}
}

func TestRunMatchesGoldenFile(t *testing.T) {
	var stdout bytes.Buffer
	err := run([]string{
		filepath.Join("testdata", "namespace.vesapi.go"),
		filepath.Join("testdata", "ip_prefix_set.vesapi.go"),
	}, &stdout)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "operations.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stdout.Bytes(), want) {
		t.Fatalf("output differs from golden file\n--- got ---\n%s\n--- want ---\n%s", stdout.Bytes(), want)
	}
}

func TestV01149GeneratedSources(t *testing.T) {
	root := filepath.Join("..", "..", "pbgo", "extschema", "schema")
	result, err := extractFiles([]string{
		filepath.Join(root, "namespace", "public_crudapi.vesapi.go"),
		filepath.Join(root, "ip_prefix_set", "public_crudapi.vesapi.go"),
	}, defaultExtractOptions())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(result.Operations), 9; got != want {
		t.Fatalf("got %d operations, want %d", got, want)
	}

	operationsByID := make(map[string]operation, len(result.Operations))
	for _, op := range result.Operations {
		operationsByID[op.OperationID] = op
	}
	checks := map[string]string{
		"ves.io.schema.namespace.API.Get":        "/api/web/namespaces/{name}",
		"ves.io.schema.ip_prefix_set.API.Delete": "/api/config/namespaces/{namespace}/ip_prefix_sets/{name}",
	}
	for operationID, wantPath := range checks {
		op, ok := operationsByID[operationID]
		if !ok {
			t.Fatalf("operation %q was not extracted", operationID)
		}
		if op.PublicPath != wantPath {
			t.Errorf("%s public path = %q, want %q", operationID, op.PublicPath, wantPath)
		}
	}
}

func TestCustomServiceSlug(t *testing.T) {
	source := []byte("package fixture\nvar APISwaggerJSON = `" + `{
  "swagger":"2.0",
  "paths":{"/public/widgets":{"get":{"operationId":"example.WidgetAPI.Get","responses":{"200":{"schema":{"$ref":"#/definitions/Widget"}}}}}}
}` + "`\n")
	opts := defaultExtractOptions()
	opts.ServiceSlugs["example.WidgetAPI"] = "data"
	operations, err := extractSource("fixture.vesapi.go", source, opts)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := operations[0].PublicPath, "/api/data/widgets"; got != want {
		t.Fatalf("public path = %q, want %q", got, want)
	}
}

func TestMissingServiceSlugIsActionable(t *testing.T) {
	source := []byte("package fixture\nvar APISwaggerJSON = `" + `{
  "swagger":"2.0",
  "paths":{"/public/widgets":{"get":{"operationId":"unknown.WidgetAPI.Get","responses":{}}}}
}` + "`\n")
	_, err := extractSource("fixture.vesapi.go", source, defaultExtractOptions())
	if err == nil || !strings.Contains(err.Error(), "-slug") && !strings.Contains(err.Error(), "service slug") {
		t.Fatalf("expected missing slug error, got %v", err)
	}
}
