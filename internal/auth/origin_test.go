package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSameOrigin(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := SameOrigin(ok)

	cases := []struct {
		name, method, origin string
		want                 int
	}{
		{"get from anywhere", http.MethodGet, "https://evil.example", http.StatusNoContent},
		{"post same origin", http.MethodPost, "http://arideck.local", http.StatusNoContent},
		{"post no origin", http.MethodPost, "", http.StatusNoContent},
		{"post other origin", http.MethodPost, "https://evil.example", http.StatusForbidden},
		{"delete other origin", http.MethodDelete, "http://arideck.local:9999", http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, "http://arideck.local/api/v1/conferences", nil)
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("got %d, want %d", w.Code, c.want)
			}
		})
	}
}
