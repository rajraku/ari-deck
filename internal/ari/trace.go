package ari

import (
	"net/http"

	"github.com/rajraku/ari-deck/internal/trace"
)

// TracingTransport is an http.RoundTripper that shows each ARI request in
// the event feed, if its context has a trace. It does not read the
// Authorization header or bodies, so the ARI password is never shown.
type TracingTransport struct {
	Next http.RoundTripper // defaults to http.DefaultTransport
}

// RoundTrip implements http.RoundTripper.
func (t *TracingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	next := t.Next
	if next == nil {
		next = http.DefaultTransport
	}
	done := trace.Start(req.Context(), trace.HTTP, req.Method+" "+req.URL.RequestURI())
	res, err := next.RoundTrip(req)
	status := 0
	if err == nil {
		status = res.StatusCode
	}
	done(status, err)
	return res, err
}
