package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	dir := t.TempDir()
	pkgDir := filepath.Join(dir, "widget")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	input := `package widget
const (
	ObjectDefTblName = "example.Widget.default"
	ObjectType = "example.Widget"
	Ignored = "not copied"
)
`
	if err := os.WriteFile(filepath.Join(pkgDir, "object.vesobj.go"), []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}

	count, err := generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("generated %d files, want 1", count)
	}
	content, err := os.ReadFile(filepath.Join(pkgDir, outputName))
	if err != nil {
		t.Fatal(err)
	}
	got := string(content)
	for _, want := range []string{"ObjectDefTblName", "ObjectType", "example.Widget"} {
		if !strings.Contains(got, want) {
			t.Fatalf("output does not contain %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Ignored") {
		t.Fatalf("output copied unrelated constant:\n%s", got)
	}
}
