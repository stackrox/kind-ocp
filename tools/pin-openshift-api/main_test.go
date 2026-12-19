package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// fakeTransport answers the one GitHub API request without dialing,
// recording the URL and the Authorization header it was called with.
type fakeTransport struct {
	status  int
	body    string
	err     error
	gotURL  string
	gotAuth string
}

func (f *fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	f.gotURL = req.URL.String()
	f.gotAuth = req.Header.Get("Authorization")
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{
		StatusCode: f.status,
		Status:     fmt.Sprintf("%d %s", f.status, http.StatusText(f.status)),
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(f.body)),
		Request:    req,
	}, nil
}

// TestResolveCommitGitHubToken pins the commit lookup's token contract:
// a token in the environment (GITHUB_TOKEN, else GH_TOKEN; a
// set-but-empty value reads as absent) is attached as the request's
// Bearer header, and no failure path ever echoes it.
func TestResolveCommitGitHubToken(t *testing.T) {
	const marker = "ghp-RESOLVE-TEST-MARKER-7c1e44"
	// A pseudo-version: the lookup resolves its 12-hex suffix, and the
	// served SHA must extend it.
	const version = "v0.0.0-20240101000000-abcdef123456"
	servedSHA := "abcdef123456" + strings.Repeat("0", 28)

	client := func(rt *fakeTransport) *http.Client {
		return &http.Client{Transport: rt, Timeout: apiTimeout}
	}

	t.Run("header present with a token", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", marker)
		rt := &fakeTransport{status: http.StatusOK, body: `{"sha":"` + servedSHA + `"}`}
		commit, err := resolveCommit(version, client(rt))
		if err != nil {
			t.Fatalf("resolveCommit: %v", err)
		}
		if commit != servedSHA {
			t.Errorf("commit = %s, want %s", commit, servedSHA)
		}
		if rt.gotURL != "https://api.github.com/repos/openshift/api/commits/abcdef123456" {
			t.Errorf("the request addressed %s, want the pseudo-version's commit prefix on the commits API", rt.gotURL)
		}
		if rt.gotAuth != "Bearer "+marker {
			t.Errorf("Authorization header = %q, want the planted token", rt.gotAuth)
		}
	})

	t.Run("header absent without a token", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("GH_TOKEN", "")
		rt := &fakeTransport{status: http.StatusOK, body: `{"sha":"` + servedSHA + `"}`}
		if _, err := resolveCommit(version, client(rt)); err != nil {
			t.Fatalf("resolveCommit: %v", err)
		}
		if rt.gotAuth != "" {
			t.Errorf("Authorization header = %q, want none without a token", rt.gotAuth)
		}
	})

	t.Run("never in any diagnostic", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", marker)
		cases := []struct {
			name    string
			rt      *fakeTransport
			wantErr string
		}{
			{"a non-200 status", &fakeTransport{status: http.StatusNotFound, body: "Not Found"}, "unexpected status 404"},
			{"a transport failure", &fakeTransport{err: fmt.Errorf("connection reset by peer")}, "resolving v0.0.0"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := resolveCommit(version, client(tc.rt))
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("resolveCommit returned %v, want an error naming %q", err, tc.wantErr)
				}
				if strings.Contains(err.Error(), marker) {
					t.Errorf("the failure leaked the planted token: %v", err)
				}
				if tc.rt.gotAuth != "Bearer "+marker {
					t.Errorf("the failing exchange never carried the token, so nothing proved the no-leak rule: %q", tc.rt.gotAuth)
				}
			})
		}
	})
}
