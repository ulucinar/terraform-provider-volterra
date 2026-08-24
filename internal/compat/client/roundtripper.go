// Package client contains the small transport hook used by the provider.
package client

import "net/http"

// RoundTripperFunc decorates an HTTP request before delegating to rt.
type RoundTripperFunc func(req *http.Request, rt http.RoundTripper) (*http.Response, error)

// Wrap adapts a RoundTripperFunc to http.RoundTripper.
func Wrap(fn RoundTripperFunc, rt http.RoundTripper) http.RoundTripper {
	if fn == nil {
		return rt
	}
	return roundTripper{fn: fn, rt: rt}
}

type roundTripper struct {
	fn RoundTripperFunc
	rt http.RoundTripper
}

func (r roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return r.fn(req, r.rt)
}
