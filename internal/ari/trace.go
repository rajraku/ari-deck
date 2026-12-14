package ari

import (
	"context"
	"net/http"
	"time"
)

// Call tracing seam (planned for phase 1).
//
// For each action in the web UI, AriDeck will show three layers:
//   1. the AriDeck API call the browser made,
//   2. the library calls (a wrapper around the ARI client, see TracedClient),
//   3. the raw ARI HTTP calls, captured here by TracingTransport,
// plus the ARI events that followed. A trace ID set on the request context
// ties the layers together.
//
// The ARI password is never recorded: TracingTransport does not read the
// Authorization header or request bodies, only method, URL path, query,
// status and timing.

type traceKey struct{}

// WithTraceID tags ctx so ARI calls made on its behalf can be grouped.
func WithTraceID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, traceKey{}, id)
}

// TraceID returns the trace ID on ctx, or "".
func TraceID(ctx context.Context) string {
	id, _ := ctx.Value(traceKey{}).(string)
	return id
}

// HTTPCall is one ARI HTTP request as recorded for a trace.
type HTTPCall struct {
	TraceID  string        `json:"trace_id,omitempty"`
	Method   string        `json:"method"`
	Path     string        `json:"path"`
	Query    string        `json:"query,omitempty"`
	Status   int           `json:"status,omitempty"`
	Error    string        `json:"error,omitempty"`
	Duration time.Duration `json:"duration_ns"`
	Start    time.Time     `json:"start"`
}

// Recorder receives recorded calls. A nil Recorder records nothing.
type Recorder interface {
	RecordHTTP(HTTPCall)
}

// TracingTransport is an http.RoundTripper that records each ARI request.
// It is passed to the ARI library through native.Options.HTTPClient.
type TracingTransport struct {
	Next     http.RoundTripper // defaults to http.DefaultTransport
	Recorder Recorder
}

// RoundTrip implements http.RoundTripper.
func (t *TracingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	next := t.Next
	if next == nil {
		next = http.DefaultTransport
	}
	start := time.Now()
	res, err := next.RoundTrip(req)
	if t.Recorder != nil {
		c := HTTPCall{
			TraceID:  TraceID(req.Context()),
			Method:   req.Method,
			Path:     req.URL.Path,
			Query:    req.URL.RawQuery,
			Duration: time.Since(start),
			Start:    start.UTC(),
		}
		if err != nil {
			c.Error = err.Error()
		} else {
			c.Status = res.StatusCode
		}
		t.Recorder.RecordHTTP(c)
	}
	return res, err
}

// TracedClient will wrap the ARI library client so each library call
// (for example Bridge().Create) is recorded with its arguments and result
// under the current trace ID. Phase 1 work: implement it by embedding
// lib.Client and overriding the namespaces the service package uses.
