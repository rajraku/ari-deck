package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/events"
	"github.com/rajraku/ari-deck/internal/service"
)

// fakeCalls fails every conference action with err; phones always work.
type fakeCalls struct {
	Calls
	err error
}

func (f *fakeCalls) Phones(context.Context) ([]service.Phone, error) {
	return []service.Phone{{Number: "2001", State: "online"}}, nil
}

func (f *fakeCalls) CreateConference(_ context.Context, name string) (string, error) {
	return name, f.err
}

func (f *fakeCalls) EndConference(context.Context, string) error { return f.err }

func TestCallRoutes(t *testing.T) {
	f := &fakeCalls{}
	s := &Server{Hub: events.NewHub(1, 1), ARI: fakeARI{ari.Status{}}, Calls: f}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	do := func(method, path, body, origin string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+"/api/v1"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}

	if code, b := do("GET", "/phones", "", ""); code != 200 || !strings.Contains(b, `"number":"2001"`) {
		t.Fatalf("phones = %d %s", code, b)
	}
	if code, b := do("POST", "/conferences", `{"name":"sales"}`, ""); code != 201 || !strings.Contains(b, "sales") {
		t.Fatalf("create = %d %s", code, b)
	}
	if code, _ := do("DELETE", "/conferences/sales", "", ""); code != 204 {
		t.Fatalf("end = %d", code)
	}
	if code, _ := do("DELETE", "/conferences/sales", "", "https://evil.example"); code != 403 {
		t.Fatalf("cross-origin end = %d", code)
	}
	for _, tc := range []struct {
		err  error
		want int
	}{
		{ari.ErrNotConnected, 503},
		{service.ErrNotFound, 404},
		{service.InputError{}, 422},
		{service.ConflictError{}, 409},
		{&ari.RESTError{Status: 500}, 502},
	} {
		f.err = tc.err
		if code, _ := do("DELETE", "/conferences/sales", "", ""); code != tc.want {
			t.Errorf("%v = %d, want %d", tc.err, code, tc.want)
		}
	}
}
