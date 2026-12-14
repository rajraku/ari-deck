package ari

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type memRecorder struct{ calls []HTTPCall }

func (m *memRecorder) RecordHTTP(c HTTPCall) { m.calls = append(m.calls, c) }

func TestTracingTransportRecordsWithoutSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	rec := &memRecorder{}
	client := &http.Client{Transport: &TracingTransport{Recorder: rec}}

	req, _ := http.NewRequestWithContext(WithTraceID(context.Background(), "t1"),
		http.MethodPost, srv.URL+"/ari/bridges?type=mixing", strings.NewReader(`{}`))
	req.SetBasicAuth("arideck", "s3cret")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	if len(rec.calls) != 1 {
		t.Fatalf("calls = %d", len(rec.calls))
	}
	c := rec.calls[0]
	if c.TraceID != "t1" || c.Method != "POST" || c.Path != "/ari/bridges" || c.Query != "type=mixing" || c.Status != 201 {
		t.Fatalf("call = %+v", c)
	}
	if strings.Contains(c.Path+c.Query+c.Error, "s3cret") {
		t.Fatal("password leaked into the trace")
	}
}
