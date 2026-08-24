package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadProviderSchema(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.json")
	const document = `{"provider_schemas":{"registry.example/test/provider":{"provider":{"version":0}}}}`
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadProviderSchema(path, "registry.example/test/provider")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("loaded schema is nil")
	}
}

func TestLoadProviderSchemaRejectsMissingProvider(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schema.json")
	if err := os.WriteFile(path, []byte(`{"provider_schemas":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := loadProviderSchema(path, "registry.example/test/provider"); err == nil {
		t.Fatal("expected an error")
	}
}
