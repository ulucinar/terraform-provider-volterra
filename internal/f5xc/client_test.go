// Copyright (c) 2026 F5 Inc. All rights reserved.
package f5xc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

func TestDoJSON(t *testing.T) {
	t.Parallel()

	type requestBody struct {
		Name string `json:"name"`
	}
	type responseBody struct {
		Accepted string `json:"accepted"`
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/config/namespaces/default"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("response_format"), "full"; got != want {
			t.Errorf("response_format = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Authorization"), "APIToken secret-token"; got != want {
			t.Errorf("Authorization = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Accept"), "application/json"; got != want {
			t.Errorf("Accept = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Content-Type"), "application/json"; got != want {
			t.Errorf("Content-Type = %q, want %q", got, want)
		}

		var body requestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		if got, want := body.Name, "example"; got != want {
			t.Errorf("name = %q, want %q", got, want)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"accepted":"example"}`)
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(Config{
		BaseURL:  server.URL + "/api/",
		APIToken: " secret-token ",
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	var result responseBody
	resp, err := client.DoJSON(
		context.Background(),
		http.MethodPost,
		"/config/namespaces/default?response_format=full",
		requestBody{Name: "example"},
		&result,
	)
	if err != nil {
		t.Fatalf("DoJSON() error = %v", err)
	}
	if got, want := resp.StatusCode, http.StatusOK; got != want {
		t.Errorf("status code = %d, want %d", got, want)
	}
	if got, want := result.Accepted, "example"; got != want {
		t.Errorf("accepted = %q, want %q", got, want)
	}
}

func TestHTTPError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Request-ID", "request-123")
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	resp, err := client.DoJSON(context.Background(), http.MethodGet, "missing", nil, nil)
	if err == nil {
		t.Fatal("DoJSON() error = nil, want HTTP error")
	}
	if got, want := resp.StatusCode, http.StatusNotFound; got != want {
		t.Errorf("response status code = %d, want %d", got, want)
	}
	if !strings.Contains(err.Error(), "status code 404") {
		t.Errorf("error %q does not contain status code", err)
	}

	var httpErr *HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error type = %T, want *HTTPError", err)
	}
	if got, want := httpErr.StatusCode, http.StatusNotFound; got != want {
		t.Errorf("HTTPError.StatusCode = %d, want %d", got, want)
	}
	if got, want := httpErr.Header.Get("X-Request-ID"), "request-123"; got != want {
		t.Errorf("HTTPError request ID = %q, want %q", got, want)
	}
	if !strings.Contains(string(httpErr.Body), "not found") {
		t.Errorf("HTTPError.Body = %q, want response body", httpErr.Body)
	}
}

func TestTimeout(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(Config{BaseURL: server.URL, Timeout: 20 * time.Millisecond})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	_, err = client.DoJSON(context.Background(), http.MethodGet, "slow", nil, nil)
	if err == nil {
		t.Fatal("DoJSON() error = nil, want timeout")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("DoJSON() error = %v, want deadline exceeded", err)
	}
}

func TestInjectedHTTPClient(t *testing.T) {
	t.Parallel()

	called := false
	injected := &http.Client{
		Timeout: 7 * time.Second,
		Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			called = true
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				Request:    req,
			}, nil
		}),
	}
	client, err := NewClient(Config{BaseURL: "https://tenant.example/api", HTTPClient: injected})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	var result struct {
		OK bool `json:"ok"`
	}
	_, err = client.DoJSON(context.Background(), http.MethodGet, "health", nil, &result)
	if err != nil {
		t.Fatalf("DoJSON() error = %v", err)
	}
	if !called {
		t.Error("injected RoundTripper was not called")
	}
	if !result.OK {
		t.Error("decoded response OK = false, want true")
	}
	if got, want := client.httpClient.Timeout, injected.Timeout; got != want {
		t.Errorf("timeout = %v, want injected timeout %v", got, want)
	}
}

func TestWrapTransport(t *testing.T) {
	t.Parallel()

	wrapped := false
	client, err := NewClient(Config{
		BaseURL: "https://tenant.example/api",
		HTTPClient: &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusNoContent,
				Status:     "204 No Content",
				Header:     make(http.Header),
				Body:       http.NoBody,
				Request:    req,
			}, nil
		})},
		WrapTransport: func(base http.RoundTripper) http.RoundTripper {
			return roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				wrapped = true
				return base.RoundTrip(req)
			})
		},
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	if _, err := client.DoJSON(context.Background(), http.MethodGet, "health", nil, nil); err != nil {
		t.Fatalf("DoJSON() error = %v", err)
	}
	if !wrapped {
		t.Fatal("transport wrapper was not called")
	}
}

func TestTLSCredentials(t *testing.T) {
	t.Parallel()

	credentials := newClientCredentials(t, "p12-password")
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
			t.Error("request does not contain a verified client certificate")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"authenticated":true}`)
	}))
	server.TLS = &tls.Config{
		MinVersion: tls.VersionTLS12,
		ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs:  credentials.clientCAPool,
	}
	server.StartTLS()
	t.Cleanup(server.Close)
	serverCAPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})

	tests := map[string]Config{
		"PEM": {
			CertPEM: credentials.certPEM,
			KeyPEM:  credentials.keyPEM,
		},
		"P12": {
			P12:         credentials.p12,
			P12Password: "p12-password",
		},
	}
	for name, cfg := range tests {
		name, cfg := name, cfg
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg.BaseURL = server.URL
			cfg.CAPEM = serverCAPEM
			client, err := NewClient(cfg)
			if err != nil {
				t.Fatalf("NewClient() error = %v", err)
			}

			var result struct {
				Authenticated bool `json:"authenticated"`
			}
			_, err = client.DoJSON(context.Background(), http.MethodGet, "authentication-test", nil, &result)
			if err != nil {
				t.Fatalf("DoJSON() error = %v", err)
			}
			if !result.Authenticated {
				t.Error("authenticated = false, want true")
			}
		})
	}
}

func TestNewClientValidation(t *testing.T) {
	t.Parallel()

	tests := map[string]Config{
		"missing URL":      {},
		"invalid scheme":   {BaseURL: "ftp://tenant.example"},
		"missing PEM key":  {BaseURL: "https://tenant.example", CertPEM: []byte("certificate")},
		"PEM and P12":      {BaseURL: "https://tenant.example", CertPEM: []byte("certificate"), KeyPEM: []byte("key"), P12: []byte("p12")},
		"invalid CA":       {BaseURL: "https://tenant.example", CAPEM: []byte("not PEM")},
		"custom transport": {BaseURL: "https://tenant.example", CAPEM: []byte("not PEM"), HTTPClient: &http.Client{Transport: roundTripperFunc(nil)}},
	}
	for name, cfg := range tests {
		name, cfg := name, cfg
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := NewClient(cfg); err == nil {
				t.Fatal("NewClient() error = nil, want validation error")
			}
		})
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type clientCredentials struct {
	certPEM      []byte
	keyPEM       []byte
	p12          []byte
	clientCAPool *x509.CertPool
}

func newClientCredentials(t *testing.T, password string) clientCredentials {
	t.Helper()

	now := time.Now()
	caKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "F5XC test client CA"},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create CA certificate: %v", err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatalf("parse CA certificate: %v", err)
	}

	clientKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate client key: %v", err)
	}
	clientTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "F5XC test client"},
		NotBefore:    now.Add(-time.Minute),
		NotAfter:     now.Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	clientDER, err := x509.CreateCertificate(rand.Reader, clientTemplate, caCert, &clientKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create client certificate: %v", err)
	}
	clientCert, err := x509.ParseCertificate(clientDER)
	if err != nil {
		t.Fatalf("parse client certificate: %v", err)
	}

	p12, err := pkcs12.Encode(rand.Reader, clientKey, clientCert, []*x509.Certificate{caCert}, password)
	if err != nil {
		t.Fatalf("encode P12 credentials: %v", err)
	}
	clientCAPool := x509.NewCertPool()
	clientCAPool.AddCert(caCert)

	return clientCredentials{
		certPEM:      pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: clientDER}),
		keyPEM:       pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(clientKey)}),
		p12:          p12,
		clientCAPool: clientCAPool,
	}
}
