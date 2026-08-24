package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateCollectsAndSortsLiteralSlugs(t *testing.T) {
	root := t.TempDir()
	writeSlugInput(t, filepath.Join(root, "z", "pkg.vespkg.go"), `//go:build f5xc_private

package z

func initializeAPIGwServiceSlugsRegistry(sm map[string]string) {
	sm["ves.io.z.API"] = "web"
}
`)
	writeSlugInput(t, filepath.Join(root, "a", "pkg.vespkg.go"), `//go:build f5xc_private

package a

func initializeAPIGwServiceSlugsRegistry(sm map[string]string) {
	sm["ves.io.a.API"] = "config"
}
`)
	writeSlugInput(t, filepath.Join(root, "ignored.go"), `package ignored
func ignored(sm map[string]string) { sm["ves.io.ignored.API"] = "ignored" }
`)

	output := filepath.Join(t.TempDir(), "generated.go")
	count, err := generate(root, output)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("generated %d service slugs, want 2", count)
	}
	content, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	got := string(content)
	aPosition := strings.Index(got, `"ves.io.a.API": "config"`)
	zPosition := strings.Index(got, `"ves.io.z.API": "web"`)
	if aPosition < 0 || zPosition < 0 || aPosition >= zPosition {
		t.Fatalf("service slugs are missing or not sorted:\n%s", got)
	}
	if strings.Contains(got, "ignored") {
		t.Fatalf("generator read a non-vespkg file:\n%s", got)
	}

	before := got
	if _, err := generate(root, output); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != before {
		t.Fatal("a second generation changed the output")
	}
}

func TestCollectSlugsRejectsConflicts(t *testing.T) {
	root := t.TempDir()
	writeSlugInput(t, filepath.Join(root, "a.vespkg.go"), `package generated
func initializeAPIGwServiceSlugsRegistry(sm map[string]string) { sm["ves.io.example.API"] = "config" }
`)
	writeSlugInput(t, filepath.Join(root, "b.vespkg.go"), `package generated
func initializeAPIGwServiceSlugsRegistry(sm map[string]string) { sm["ves.io.example.API"] = "web" }
`)

	_, err := collectSlugs(root)
	if err == nil || !strings.Contains(err.Error(), "previously") {
		t.Fatalf("collectSlugs error = %v, want conflicting-value error", err)
	}
}

func TestCollectSlugsRejectsNonLiteralAssignments(t *testing.T) {
	root := t.TempDir()
	writeSlugInput(t, filepath.Join(root, "pkg.vespkg.go"), `package generated
func initializeAPIGwServiceSlugsRegistry(sm map[string]string) {
	slug := "config"
	sm["ves.io.example.API"] = slug
}
`)

	_, err := collectSlugs(root)
	if err == nil || !strings.Contains(err.Error(), "not a string literal") {
		t.Fatalf("collectSlugs error = %v, want nonliteral error", err)
	}
}

func writeSlugInput(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
