package vesapi

import (
	"bytes"
	"strings"
	"testing"
)

func TestWithCfgP12ContentCopiesCredentials(t *testing.T) {
	content := []byte("p12-content")
	configured := configOptions{}

	if err := WithCfgP12Content(content, "password")(&configured); err != nil {
		t.Fatalf("configure P12 content: %v", err)
	}
	content[0] = 'X'

	if got, want := configured.p12Content, []byte("p12-content"); !bytes.Equal(got, want) {
		t.Fatalf("P12 content was not copied: got %q, want %q", got, want)
	}
	if got, want := configured.p12Password, "password"; got != want {
		t.Fatalf("P12 password: got %q, want %q", got, want)
	}
}

func TestNewAPIClientWithCfgP12ContentDoesNotReadFile(t *testing.T) {
	_, err := NewAPIClient("https://example.com", nil, WithCfgP12Content([]byte("invalid-p12"), "password"))
	if err == nil {
		t.Fatal("expected invalid P12 content to fail")
	}
	if !strings.Contains(err.Error(), "parse P12 client certificate") {
		t.Fatalf("expected an in-memory P12 parse error, got: %v", err)
	}
	if strings.Contains(err.Error(), "read P12 client certificate") {
		t.Fatalf("P12 content unexpectedly used the file reader: %v", err)
	}
}
