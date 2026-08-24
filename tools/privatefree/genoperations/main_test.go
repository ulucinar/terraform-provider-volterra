package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectOperationsNormalizesMetadataPlaceholders(t *testing.T) {
	repo := fixtureRepo(t, false)
	definitions, err := collectOperations(filepath.Join(repo, "pbgo"))
	if err != nil {
		t.Fatal(err)
	}
	definition := definitions["example.widget.Object"]
	if got, want := definition.collectionPath, "/public/namespaces/{namespace}/widgets"; got != want {
		t.Fatalf("collection path = %q, want %q", got, want)
	}
	if got, want := definition.itemPath, "/public/namespaces/{namespace}/widgets/{name}"; got != want {
		t.Fatalf("item path = %q, want %q", got, want)
	}
}

func TestCollectOperationsRejectsInconsistentItemPaths(t *testing.T) {
	repo := fixtureRepo(t, true)
	_, err := collectOperations(filepath.Join(repo, "pbgo"))
	if err == nil || !strings.Contains(err.Error(), "inconsistent candidates") {
		t.Fatalf("error = %v, want inconsistent candidates", err)
	}
}

func TestCollectOperationsSkipsReadOnlySwagger(t *testing.T) {
	repo := t.TempDir()
	objectDir := filepath.Join(repo, "pbgo", "readonly")
	writeFile(t, filepath.Join(objectDir, "object.vesobj.go"), "package readonly\nconst ObjectType = \"example.readonly.Object\"\n")
	writeFile(t, filepath.Join(objectDir, "public_crudapi.vesapi.go"), `package readonly
var APISwaggerJSON = `+"`"+`{
	"paths": {
		"/public/namespaces/{namespace}/readonly/{name}": {
			"get": {"operationId": "example.readonly.API.Get"}
		}
	}
}`+"`\n")
	definitions, err := collectOperations(filepath.Join(repo, "pbgo"))
	if err != nil {
		t.Fatal(err)
	}
	if len(definitions) != 0 {
		t.Fatalf("definitions = %#v, want read-only Swagger to be skipped", definitions)
	}
}

func TestRenderOperationsIsSorted(t *testing.T) {
	definitions := map[string]operationDefinition{
		"z.Object": {objectType: "z.Object", collectionPath: "/z", itemPath: "/z/{name}"},
		"a.Object": {objectType: "a.Object", collectionPath: "/a", itemPath: "/a/{name}"},
	}
	source, err := renderOperations(definitions)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(string(source), `"a.Object"`) > strings.Index(string(source), `"z.Object"`) {
		t.Fatalf("output is not sorted:\n%s", source)
	}
}

func TestFindMissingProductionOperationsReportsCustomOnlyTypes(t *testing.T) {
	repo := fixtureRepo(t, false)
	customDir := filepath.Join(repo, "pbgo", "custom")
	writeFile(t, filepath.Join(customDir, "object.vesobj.go"), "package custom\nconst ObjectType = \"example.custom.Object\"\n")
	writeFile(t, filepath.Join(repo, "volterra", "resource.go"), `package volterra
import (
	widget "github.com/volterraedge/terraform-provider-volterra/pbgo/widget"
	custom "github.com/volterraedge/terraform-provider-volterra/pbgo/custom"
)
var _ = widget.ObjectType
var _ = custom.ObjectType
`)
	definitions, err := collectOperations(filepath.Join(repo, "pbgo"))
	if err != nil {
		t.Fatal(err)
	}
	missing, err := findMissingProductionOperations(repo, definitions)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0].objectType != "example.custom.Object" {
		t.Fatalf("missing = %#v", missing)
	}
	if len(missing[0].sources) != 1 || !strings.HasPrefix(missing[0].sources[0], "volterra/resource.go:") {
		t.Fatalf("sources = %#v", missing[0].sources)
	}
}

func fixtureRepo(t *testing.T, inconsistent bool) string {
	t.Helper()
	repo := t.TempDir()
	widgetDir := filepath.Join(repo, "pbgo", "widget")
	writeFile(t, filepath.Join(widgetDir, "object.vesobj.go"), "package widget\nconst ObjectType = \"example.widget.Object\"\n")
	getPath := "/public/namespaces/{namespace}/widgets/{name}"
	if inconsistent {
		getPath = "/public/namespaces/{namespace}/different/{name}"
	}
	swagger := `package widget
var APISwaggerJSON = ` + "`" + `{
	"paths": {
		"/public/namespaces/{metadata.namespace}/widgets": {
			"parameters": [{"$ref": "#/parameters/namespace"}],
			"post": {"operationId": "example.widget.API.Create"}
		},
		"/public/namespaces/{metadata.namespace}/widgets/{metadata.name}": {
			"put": {"operationId": "example.widget.API.Replace"}
		},
		"` + getPath + `": {
			"get": {"operationId": "example.widget.API.Get"},
			"delete": {"operationId": "example.widget.API.Delete"}
		}
	}
}` + "`\n"
	writeFile(t, filepath.Join(widgetDir, "public_crudapi.vesapi.go"), swagger)
	if err := os.MkdirAll(filepath.Join(repo, "volterra"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
