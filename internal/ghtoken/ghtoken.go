// Package ghtoken reads the GitHub API token from the environment —
// the one credential the repo's pin tooling may hold. GitHub caps
// unauthenticated api.github.com reads at 60 per hour per IP, a budget
// a hosted runner shares with whatever else its IP runs, so the pin
// checks, the local gate, and the openshift/api pin tool attach the
// token when one is configured. Every other consulted source —
// registries, charts, cincinnati — stays anonymous by design and never
// sees it.
package ghtoken

import "os"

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
