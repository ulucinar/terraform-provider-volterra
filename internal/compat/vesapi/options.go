package vesapi

import (
	"bytes"
	"crypto/tls"
	"time"

	compatclient "github.com/volterraedge/terraform-provider-volterra/internal/compat/client"
	"github.com/volterraedge/terraform-provider-volterra/internal/compat/server"
)

// ServerCN is retained for compatibility with the legacy test configuration.
var ServerCN string

type configOptions struct {
	timeout          time.Duration
	certPath         string
	keyPath          string
	caPath           string
	p12Path          string
	p12Content       []byte
	p12Password      string
	tlsConfig        *tls.Config
	roundTripperFunc compatclient.RoundTripperFunc
}

// ConfigOpt configures APIClient.
type ConfigOpt func(*configOptions) error

func WithCfgRPCTimeout(timeout time.Duration) ConfigOpt {
	return func(options *configOptions) error {
		options.timeout = timeout
		return nil
	}
}

func WithCfgCert(path string) ConfigOpt {
	return func(options *configOptions) error {
		options.certPath = path
		return nil
	}
}

func WithCfgKey(path string) ConfigOpt {
	return func(options *configOptions) error {
		options.keyPath = path
		return nil
	}
}

func WithCfgCACert(path string) ConfigOpt {
	return func(options *configOptions) error {
		options.caPath = path
		return nil
	}
}

func WithCfgP12(path, password string) ConfigOpt {
	return func(options *configOptions) error {
		options.p12Path = path
		options.p12Password = password
		return nil
	}
}

// WithCfgP12Content configures PKCS#12 client credentials from memory.
func WithCfgP12Content(content []byte, password string) ConfigOpt {
	return func(options *configOptions) error {
		options.p12Content = bytes.Clone(content)
		options.p12Password = password
		return nil
	}
}

func WithTLSCfg(config *tls.Config) ConfigOpt {
	return func(options *configOptions) error {
		options.tlsConfig = config
		return nil
	}
}

func WithCfgRoundTripperFn(fn compatclient.RoundTripperFunc) ConfigOpt {
	return func(options *configOptions) error {
		options.roundTripperFunc = fn
		return nil
	}
}

type callOptions struct {
	failIfReferred  bool
	responseFormat  server.ObjectFormat
	outCallResponse *server.CallResponse
}

// CallOpt configures a CRUD or custom API call.
type CallOpt func(*callOptions)

func WithFailIfReferred() CallOpt {
	return func(options *callOptions) { options.failIfReferred = true }
}

func WithResponseFormat(format server.ObjectFormat) CallOpt {
	return func(options *callOptions) { options.responseFormat = format }
}

func WithOutCallResponse(response *server.CallResponse) CallOpt {
	return func(options *callOptions) { options.outCallResponse = response }
}

func applyCallOptions(options []CallOpt) callOptions {
	result := callOptions{responseFormat: server.DefaultForm}
	for _, option := range options {
		option(&result)
	}
	return result
}
