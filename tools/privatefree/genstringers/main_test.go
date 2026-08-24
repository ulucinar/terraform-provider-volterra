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
func (m *Secret) String() string { return "redacted" }
func (m *Secret) GoString() string { return m.String() }
func (m Value) String() string { return "value" }
`
	if err := os.WriteFile(filepath.Join(pkgDir, "types.vesmsg.go"), []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}

	files, types, err := generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if files != 1 || types != 1 {
		t.Fatalf("generated %d files and %d types, want 1 and 1", files, types)
	}
	content, err := os.ReadFile(filepath.Join(pkgDir, outputName))
	if err != nil {
		t.Fatal(err)
	}
	got := string(content)
	if !strings.Contains(got, "func (m *Secret) String() string") {
		t.Fatalf("missing stringer:\n%s", got)
	}
	if strings.Contains(got, "GoString") || strings.Contains(got, "Value") {
		t.Fatalf("copied an unrelated method:\n%s", got)
	}
}
