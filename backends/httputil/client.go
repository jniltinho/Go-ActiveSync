// Package httputil provides a shared HTTP client factory for backend drivers.
package httputil

import (
	"crypto/tls"
	"net/http"
)

// NewBasicAuthClient returns an *http.Client that injects Basic Auth on every request.
func NewBasicAuthClient(username, password string, skipTLSVerify bool) *http.Client {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: skipTLSVerify}, //nolint:gosec
	}
	return &http.Client{
		Transport: &basicAuthTransport{
			username:  username,
			password:  password,
			transport: transport,
		},
	}
}

type basicAuthTransport struct {
	username, password string
	transport          http.RoundTripper
}

func (t *basicAuthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.SetBasicAuth(t.username, t.password)
	return t.transport.RoundTrip(req)
}
