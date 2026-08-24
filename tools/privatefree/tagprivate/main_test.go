package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTagTree(t *testing.T) {
	dir := t.TempDir()
	privateFile := filepath.Join(dir, "private.go")
	publicFile := filepath.Join(dir, "public.go")
	writeTestFile(t, privateFile, "package generated\nimport _ \"gopkg.volterra.us/stdlib/db\"\n")
	writeTestFile(t, publicFile, "package generated\n")

	changed, err := tagTree(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("changed %d files, want 1", changed)
	}
	content, err := os.ReadFile(privateFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(content), buildTag) {
		t.Fatalf("private file does not start with build tag: %q", content)
	}

	changed, err = tagTree(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 0 {
		t.Fatalf("second run changed %d files, want 0", changed)
	}
}

func TestTagTreeCheckDoesNotWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "private.go")
	original := "package generated\nimport _ \"gopkg.volterra.us/stdlib/db\"\n"
	writeTestFile(t, path, original)

	changed, err := tagTree(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("changed %d files, want 1", changed)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != original {
		t.Fatal("check mode modified the file")
	}
}

func TestTagTreeMigratesLegacyTag(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "private.go")
	writeTestFile(t, path, legacyTag+"package generated\nimport _ \"gopkg.volterra.us/stdlib/db\"\n")

	changed, err := tagTree(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("changed %d files, want 1", changed)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(content), buildTag) {
		t.Fatalf("legacy tag was not migrated: %q", content)
	}
}

func TestTagTreeTagsGeneratedDBObjectExtension(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "object.veswkt.go")
	writeTestFile(t, path, "package generated\nfunc (*DBObject) MarshalWKT() {}\n")

	changed, err := tagTree(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("changed %d files, want 1", changed)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(content), buildTag) {
		t.Fatalf("generated DBObject extension was not tagged: %q", content)
	}
}

func TestTagTreeTagsLegacyPrivateHarnessTest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "resource_test.go")
	writeTestFile(t, path, "package generated\nfunc TestResource() { createTestCustomAPIServer() }\n")

	changed, err := tagTree(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("changed %d files, want 1", changed)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(content), buildTag) {
		t.Fatalf("legacy private harness test was not tagged: %q", content)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
