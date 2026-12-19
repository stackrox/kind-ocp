package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeTransport answers the GitHub API request without dialing,
// recording each request's URL and Authorization header. redirect,
// when set, is served once as the first response's Location.
type fakeTransport struct {
	status   int
	body     string
	err      error
	redirect string
	gotURLs  []string
	gotAuths []string
}

func (f *fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	f.gotURLs = append(f.gotURLs, req.URL.String())
	f.gotAuths = append(f.gotAuths, req.Header.Get("Authorization"))
	if f.err != nil {
		return nil, f.err
	}
	if f.redirect != "" {
		location := f.redirect
		f.redirect = ""
		return &http.Response{
			StatusCode: http.StatusFound,
			Status:     fmt.Sprintf("%d %s", http.StatusFound, http.StatusText(http.StatusFound)),
			Header:     http.Header{"Location": {location}},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	}
	return &http.Response{
		StatusCode: f.status,
		Status:     fmt.Sprintf("%d %s", f.status, http.StatusText(f.status)),
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(f.body)),
		Request:    req,
	}, nil
}

// TestResolveCommitGitHubToken pins the commit lookup's token
// contract: a token from the environment is attached as the
// request's Bearer header, forwarded only to the exact https API
// origin, and no failure path ever echoes it.
func TestResolveCommitGitHubToken(t *testing.T) {
	const marker = "ghp-RESOLVE-TEST-MARKER-7c1e44"
	// A pseudo-version: the lookup resolves its 12-hex suffix, and the
	// served SHA must extend it.
	const version = "v0.0.0-20240101000000-abcdef123456"
	servedSHA := "abcdef123456" + strings.Repeat("0", 28)

	t.Run("header present with a token", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", marker)
		rt := &fakeTransport{status: http.StatusOK, body: `{"sha":"` + servedSHA + `"}`}
		commit, err := resolveCommit(version, rt)
		if err != nil {
			t.Fatalf("resolveCommit: %v", err)
		}
		if commit != servedSHA {
			t.Errorf("commit = %s, want %s", commit, servedSHA)
		}
		if len(rt.gotURLs) != 1 || rt.gotURLs[0] != "https://api.github.com/repos/openshift/api/commits/abcdef123456" {
			t.Errorf("the request addressed %q, want the pseudo-version's commit prefix on the commits API", rt.gotURLs)
		}
		if len(rt.gotAuths) != 1 || rt.gotAuths[0] != "Bearer "+marker {
			t.Errorf("Authorization header = %q, want the planted token", rt.gotAuths)
		}
	})

	t.Run("header absent without a token", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("GH_TOKEN", "")
		rt := &fakeTransport{status: http.StatusOK, body: `{"sha":"` + servedSHA + `"}`}
		if _, err := resolveCommit(version, rt); err != nil {
			t.Fatalf("resolveCommit: %v", err)
		}
		if len(rt.gotAuths) != 1 || rt.gotAuths[0] != "" {
			t.Errorf("Authorization header = %q, want none without a token", rt.gotAuths)
		}
	})

	t.Run("never in any diagnostic", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", marker)
		// Each response echoes the token back — the shape a hostile
		// or broken endpoint produces. An authenticated failure must
		// answer with the fixed reason alone.
		cases := []struct {
			name    string
			rt      *fakeTransport
			wantErr string
		}{
			{"a non-200 body echoing the token", &fakeTransport{status: http.StatusUnauthorized, body: "bad credentials: " + marker + " rejected"}, "unexpected status 401"},
			{"a served sha echoing the token", &fakeTransport{status: http.StatusOK, body: `{"sha":"Bearer ` + marker + `"}`}, "did not return a full SHA"},
			{"a redirect Location echoing the token", &fakeTransport{status: http.StatusFound, redirect: "https://api.github.com/leak\x07" + marker}, "the request failed"},
			{"a transport failure", &fakeTransport{err: fmt.Errorf("connection reset by peer")}, "resolving v0.0.0"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := resolveCommit(version, tc.rt)
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("resolveCommit returned %v, want an error naming %q", err, tc.wantErr)
				}
				if strings.Contains(err.Error(), marker) {
					t.Errorf("the failure leaked the planted token: %v", err)
				}
				if len(tc.rt.gotAuths) != 1 || tc.rt.gotAuths[0] != "Bearer "+marker {
					t.Errorf("the failing exchange never carried the token, so nothing proved the no-leak rule: %q", tc.rt.gotAuths)
				}
			})
		}
	})

	t.Run("redirects keep the token on the exact API origin", func(t *testing.T) {
		// net/http's own copying rule forwards Authorization to a
		// subdomain of the original host and across a same-host
		// scheme change — both hops must arrive without the header.
		t.Setenv("GITHUB_TOKEN", marker)
		for _, target := range []string{
			"https://hop.api.github.com/repos/openshift/api/commits/abcdef123456",
			"http://api.github.com/repos/openshift/api/commits/abcdef123456",
		} {
			rt := &fakeTransport{status: http.StatusOK, body: `{"sha":"` + servedSHA + `"}`, redirect: target}
			if _, err := resolveCommit(version, rt); err != nil {
				t.Fatalf("resolveCommit through %s: %v", target, err)
			}
			if len(rt.gotAuths) != 2 || rt.gotAuths[0] != "Bearer "+marker || rt.gotAuths[1] != "" {
				t.Errorf("Authorization headers after the redirect to %s = %q, want the token on the origin request and none on the hop", target, rt.gotAuths)
			}
		}
	})

	t.Run("a hop back to the API origin keeps the token", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", marker)
		rt := &fakeTransport{status: http.StatusOK, body: `{"sha":"` + servedSHA + `"}`,
			redirect: "https://api.github.com/repos/openshift/api/commits/abcdef123456"}
		if _, err := resolveCommit(version, rt); err != nil {
			t.Fatalf("resolveCommit: %v", err)
		}
		if len(rt.gotAuths) != 2 || rt.gotAuths[0] != "Bearer "+marker || rt.gotAuths[1] != "Bearer "+marker {
			t.Errorf("Authorization headers = %q, want the token on both api.github.com requests", rt.gotAuths)
		}
	})

	t.Run("anonymous redirects keep the client's default following", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("GH_TOKEN", "")
		rt := &fakeTransport{status: http.StatusOK, body: `{"sha":"` + servedSHA + `"}`,
			redirect: "https://hop.api.github.com/repos/openshift/api/commits/abcdef123456"}
		if _, err := resolveCommit(version, rt); err != nil {
			t.Fatalf("resolveCommit: %v", err)
		}
		if len(rt.gotURLs) != 2 {
			t.Fatalf("the anonymous request made %d requests, want the redirect followed under the default policy", len(rt.gotURLs))
		}
		for i, auth := range rt.gotAuths {
			if auth != "" {
				t.Errorf("request %d carried Authorization %q, want none without a token", i, auth)
			}
		}
	})
}

// The transport the token rides, over a real TLS exchange:
// ghtoken.Transport strips the HTTP/2 machinery whose debug tracer
// prints header values, so the lookup must arrive on HTTP/1.1, never
// on a negotiable h2 connection. The URL keeps api.github.com so the
// token branch itself runs; the dial override lands the request on
// the local h2-capable server instead of GitHub.
func TestResolveCommitRidesAnHTTP1Transport(t *testing.T) {
	const marker = "ghp_H1-WIRING-PROBE-3b9d77"
	t.Setenv("GITHUB_TOKEN", marker)
	servedSHA := "abcdef123456" + strings.Repeat("0", 28)
	observations := make(chan string, 1)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case observations <- r.Proto + "|" + r.Header.Get("Authorization"):
		default:
		}
		_, _ = w.Write([]byte(`{"sha":"` + servedSHA + `"}`))
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	tr := http.DefaultTransport.(*http.Transport).Clone()
	// The throwaway test CA is not in the system pool; the TLS layer
	// is not what this test exercises.
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, srv.Listener.Addr().String())
	}
	commit, err := resolveCommit("v0.0.0-20240101000000-abcdef123456", tr)
	if err != nil {
		t.Fatalf("resolveCommit through the local server: %v", err)
	}
	if commit != servedSHA {
		t.Errorf("commit = %s, want the served SHA %s", commit, servedSHA)
	}
	select {
	case got := <-observations:
		if want := "HTTP/1.1|Bearer " + marker; got != want {
			t.Errorf("the server saw %q, want %q — the request left the HTTP/1-only transport or lost its header", got, want)
		}
	default:
		t.Fatal("the local server was never reached, so nothing proved the transport ride")
	}
}
