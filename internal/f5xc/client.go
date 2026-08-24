// Copyright (c) 2026 F5 Inc. All rights reserved.
package f5xc

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

const (
	DefaultTimeout = 30 * time.Second
	maxErrorBody   = 1 << 20
)

// Config configures an F5 Distributed Cloud API client.
type Config struct {
	BaseURL string
	Timeout time.Duration

	// HTTPClient is cloned before it is configured, so callers retain ownership.
	HTTPClient *http.Client
	// WrapTransport decorates the configured transport after TLS setup.
	WrapTransport func(http.RoundTripper) http.RoundTripper

	CAPEM   []byte
	CertPEM []byte
	KeyPEM  []byte

	P12         []byte
	P12Password string

	APIToken string
}

// Client executes requests against an F5 Distributed Cloud tenant API.
type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
	apiToken   string
}

// HTTPError describes a non-2xx response from the F5XC API.
type HTTPError struct {
	StatusCode int
	Status     string
	Method     string
	URL        string
	Header     http.Header
	Body       []byte
}

func (e *HTTPError) Error() string {
	message := fmt.Sprintf("F5XC API request failed with status code %d", e.StatusCode)
	if e.Status != "" {
		message += " (" + e.Status + ")"
	}
	if body := strings.TrimSpace(string(e.Body)); body != "" {
		message += ": " + body
	}
	return message
}

// NewClient constructs a client without performing any network requests.
func NewClient(cfg Config) (*Client, error) {
	baseURL, err := parseBaseURL(cfg.BaseURL)
	if err != nil {
		return nil, err
	}

	httpClient := &http.Client{}
	if cfg.HTTPClient != nil {
		clone := *cfg.HTTPClient
		httpClient = &clone
	}
	if cfg.Timeout > 0 {
		httpClient.Timeout = cfg.Timeout
	} else if httpClient.Timeout == 0 {
		httpClient.Timeout = DefaultTimeout
	}

	if err := configureTLS(httpClient, cfg); err != nil {
		return nil, err
	}
	if cfg.WrapTransport != nil {
		base := httpClient.Transport
		if base == nil {
			base = http.DefaultTransport
		}
		httpClient.Transport = cfg.WrapTransport(base)
		if httpClient.Transport == nil {
			return nil, errors.New("F5XC transport wrapper returned nil")
		}
	}

	return &Client{
		baseURL:    baseURL,
		httpClient: httpClient,
		apiToken:   strings.TrimSpace(cfg.APIToken),
	}, nil
}

// NewRequest creates an API request. Non-reader bodies are JSON encoded.
func (c *Client) NewRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	requestURL, err := c.resolve(path)
	if err != nil {
		return nil, err
	}

	bodyReader, err := encodeBody(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, requestURL.String(), bodyReader)
	if err != nil {
		return nil, fmt.Errorf("create F5XC API request: %w", err)
	}
	c.setHeaders(req)
	return req, nil
}

// Do executes a request and optionally decodes its JSON response into result.
// The response body is consumed and closed before Do returns.
func (c *Client) Do(req *http.Request, result any) (*http.Response, error) {
	if req == nil {
		return nil, errors.New("F5XC API request is nil")
	}
	c.setHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute F5XC API request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		if readErr != nil {
			return resp, fmt.Errorf("read F5XC API error response: %w", readErr)
		}
		return resp, &HTTPError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Method:     req.Method,
			URL:        req.URL.String(),
			Header:     resp.Header.Clone(),
			Body:       body,
		}
	}

	if result == nil || resp.StatusCode == http.StatusNoContent {
		_, err = io.Copy(io.Discard, resp.Body)
		return resp, err
	}
	if writer, ok := result.(io.Writer); ok {
		_, err = io.Copy(writer, resp.Body)
		return resp, err
	}
	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		return resp, fmt.Errorf("decode F5XC API response: %w", err)
	}
	return resp, nil
}

// DoJSON creates and executes a JSON API request.
func (c *Client) DoJSON(ctx context.Context, method, path string, body, result any) (*http.Response, error) {
	req, err := c.NewRequest(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	return c.Do(req, result)
}

func parseBaseURL(raw string) (*url.URL, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("F5XC API base URL is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse F5XC API base URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("F5XC API base URL must use http or https: %q", raw)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("F5XC API base URL must include a host: %q", raw)
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/"
	return parsed, nil
}

func (c *Client) resolve(path string) (*url.URL, error) {
	relative, err := url.Parse(strings.TrimLeft(path, "/"))
	if err != nil {
		return nil, fmt.Errorf("parse F5XC API request path: %w", err)
	}
	if relative.IsAbs() || relative.Host != "" {
		return nil, fmt.Errorf("F5XC API request path must be relative: %q", path)
	}
	return c.baseURL.ResolveReference(relative), nil
}

func (c *Client) setHeaders(req *http.Request) {
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiToken != "" && req.Header.Get("Authorization") == "" {
		req.Header.Set("Authorization", "APIToken "+c.apiToken)
	}
}

func encodeBody(body any) (io.Reader, error) {
	switch value := body.(type) {
	case nil:
		return nil, nil
	case io.Reader:
		return value, nil
	case []byte:
		return bytes.NewReader(value), nil
	case json.RawMessage:
		return bytes.NewReader(value), nil
	default:
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("encode F5XC API request: %w", err)
		}
		return bytes.NewReader(encoded), nil
	}
}

func configureTLS(httpClient *http.Client, cfg Config) error {
	hasPEM := len(cfg.CertPEM) > 0 || len(cfg.KeyPEM) > 0
	hasP12 := len(cfg.P12) > 0
	hasTLSConfig := hasPEM || hasP12 || len(cfg.CAPEM) > 0
	if !hasTLSConfig {
		return nil
	}
	if hasPEM && hasP12 {
		return errors.New("configure either PEM or P12 client credentials, not both")
	}
	if (len(cfg.CertPEM) == 0) != (len(cfg.KeyPEM) == 0) {
		return errors.New("both PEM certificate and key are required")
	}

	transport, err := cloneHTTPTransport(httpClient.Transport)
	if err != nil {
		return err
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if transport.TLSClientConfig != nil {
		tlsConfig = transport.TLSClientConfig.Clone()
		if tlsConfig.MinVersion == 0 {
			tlsConfig.MinVersion = tls.VersionTLS12
		}
	}

	if len(cfg.CAPEM) > 0 {
		roots := tlsConfig.RootCAs
		if roots != nil {
			roots = roots.Clone()
		} else {
			roots, err = x509.SystemCertPool()
			if err != nil {
				roots = x509.NewCertPool()
			}
		}
		if !roots.AppendCertsFromPEM(cfg.CAPEM) {
			return errors.New("CA certificate does not contain a valid PEM certificate")
		}
		tlsConfig.RootCAs = roots
	}

	if hasPEM {
		certificate, err := tls.X509KeyPair(cfg.CertPEM, cfg.KeyPEM)
		if err != nil {
			return fmt.Errorf("parse PEM client certificate and key: %w", err)
		}
		tlsConfig.Certificates = append(tlsConfig.Certificates, certificate)
	}
	if hasP12 {
		certificate, err := decodeP12(cfg.P12, cfg.P12Password)
		if err != nil {
			return err
		}
		tlsConfig.Certificates = append(tlsConfig.Certificates, certificate)
	}

	transport.TLSClientConfig = tlsConfig
	httpClient.Transport = transport
	return nil
}

func cloneHTTPTransport(roundTripper http.RoundTripper) (*http.Transport, error) {
	if roundTripper == nil {
		return http.DefaultTransport.(*http.Transport).Clone(), nil
	}
	transport, ok := roundTripper.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("TLS configuration requires an *http.Transport, got %T", roundTripper)
	}
	return transport.Clone(), nil
}

func decodeP12(data []byte, password string) (tls.Certificate, error) {
	privateKey, leaf, chain, err := pkcs12.DecodeChain(data, password)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("parse P12 client certificate: %w", err)
	}
	if leaf == nil || privateKey == nil {
		return tls.Certificate{}, errors.New("P12 client certificate has no certificate or private key")
	}

	certificate := tls.Certificate{
		Certificate: make([][]byte, 0, len(chain)+1),
		PrivateKey:  privateKey,
		Leaf:        leaf,
	}
	certificate.Certificate = append(certificate.Certificate, leaf.Raw)
	for _, cert := range chain {
		certificate.Certificate = append(certificate.Certificate, cert.Raw)
	}
	return certificate, nil
}
