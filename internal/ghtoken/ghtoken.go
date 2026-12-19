// Package ghtoken reads the GitHub API token from the environment —
// the one credential the repo's pin tooling may hold. GitHub caps
// unauthenticated api.github.com reads at 60 per hour per IP, a budget
// a hosted runner shares with whatever else its IP runs, so the pin
// checks, the local gate, and the openshift/api pin tool attach the
// token when one is configured. Every other consulted source —
// registries, charts, cincinnati — stays anonymous by design and never
// sees it. Authenticated requests ride Transport, which keeps them off
// HTTP/2: Go's bundled HTTP/2 client prints every header value under
// GODEBUG=http2debug, before any application filtering runs.
package ghtoken

import (
	"crypto/tls"
	"net/http"
	"os"
)

// Authorization returns the Authorization header value a GitHub API
// request carries ("Bearer <token>"), or "" when no token is
// configured — the caller then sends none, byte-identical to a run
// without one. The token is read from GITHUB_TOKEN, else GH_TOKEN
// (the name the gh CLI exports); a set-but-empty value reads as
// absent. The returned value crosses into the request header only:
// no caller may quote it in a diagnostic.
func Authorization() string {
	for _, name := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if token := os.Getenv(name); token != "" {
			return "Bearer " + token
		}
	}
	return ""
}

// Transport returns the transport an authenticated GitHub API request
// rides: base with HTTP/2 disabled. Go's bundled HTTP/2 client prints
// every header value when GODEBUG names http2debug, before any
// application error filtering runs, so a credential must never reach
// an h2-capable transport. Anonymous requests keep base untouched
// (nil means http.DefaultTransport); a base that is not an
// *http.Transport — a test double — is returned as is, with no
// HTTP/2 machinery to disable.
func Transport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	t, ok := base.(*http.Transport)
	if !ok {
		return base
	}
	h1 := t.Clone()
	h1.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	// Clone copies a configured base's ALPN offer; without this the
	// server upgrades a connection the stripped transport can no
	// longer speak.
	if h1.TLSClientConfig != nil {
		h1.TLSClientConfig.NextProtos = nil
	}
	return h1
}
