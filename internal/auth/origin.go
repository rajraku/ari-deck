// Package auth will hold AriDeck's own users, sessions and roles (viewer,
// operator, supervisor, admin). ARI only knows "full access" and
// "read only", so AriDeck decides who may do what before any request
// reaches Asterisk.
//
// Today it has the same-origin check that guards every change request.
package auth

import (
	"net/http"
	"net/url"
)

// SameOrigin rejects state-changing requests (anything but GET, HEAD and
// OPTIONS) whose Origin header doesn't match the request's own host.
// The UI and API share one origin, so legitimate requests always pass.
func SameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if !originMatches(r) {
			http.Error(w, "cross-origin request refused", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func originMatches(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		// Browsers always send Origin on cross-site POSTs. Non-browser
		// clients (curl, scripts) may omit it; sessions still apply.
		return r.Header.Get("Sec-Fetch-Site") != "cross-site"
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return u.Host == r.Host
}
