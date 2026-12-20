package ghtoken

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain runs the package's tests, or the transport probe when the
// environment asks for it: arming the bundled HTTP/2 tracer takes a
// GODEBUG setting that net/http/internal/http2 reads at package init,
// so the probe must run in a fresh process.
func TestMain(m *testing.M) {
	if mode := os.Getenv("GHTOKEN_PROBE"); mode != "" {
		probe(mode)
		return
	}
	os.Exit(m.Run())
}

// probe makes one authenticated request from inside the child process
// the test spawns: mode "h1" rides ghtoken.Transport, mode "default"
// rides a default-shaped clone — the default shape, which the tracer
// leaks — so the tracer's behavior is observed for both.
func probe(mode string) {
	url := os.Getenv("GHTOKEN_PROBE_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "GHTOKEN_PROBE_URL is not set")
		os.Exit(1)
	}
	var tr *http.Transport
	switch mode {
	case "h1":
		tr = Transport(nil).(*http.Transport)
	case "default":
		tr = http.DefaultTransport.(*http.Transport).Clone()
	default:
		fmt.Fprintf(os.Stderr, "unknown probe mode %q\n", mode)
		os.Exit(1)
	}
	// The test server's throwaway CA is not in the system pool; the
	// TLS layer is not what this probe exercises.
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	req.Header.Set("Authorization", Authorization())
	resp, err := (&http.Client{Transport: tr, Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	fmt.Println("probe:", resp.Status)
}

// TestTransportKeepsTheCredentialOffTheHTTP2Tracer pins the one leak
// the fixed-reason diagnostics cannot reach: under GODEBUG=http2debug
// the bundled HTTP/2 client prints every header value, the
// Authorization header included, before any application error
// filtering runs. Each leg is a fresh process against a real TLS
// server that offers h2, so real ALPN and the real tracer run: over
// ghtoken.Transport the request arrives HTTP/1.1 and the planted
// marker never appears in the process output, while a default-shaped
// transport's request arrives HTTP/2.0 with the marker in the trace —
// the control proving the tracer is armed, so the first leg's
// silence is meaningful, not vacuous.
func TestTransportKeepsTheCredentialOffTheHTTP2Tracer(t *testing.T) {
	const marker = "ghp_H2-TRACER-PROBE-8e2c41"
	observations := make(chan string, 2)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case observations <- r.Proto + "|" + r.Header.Get("Authorization"):
		default:
		}
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	for _, leg := range []struct {
		name       string
		mode       string
		wantProto  string
		wantMarker bool
	}{
		{name: "ghtoken.Transport", mode: "h1", wantProto: "HTTP/1.1"},
		{name: "a default-shaped transport", mode: "default", wantProto: "HTTP/2.0", wantMarker: true},
	} {
		t.Run(leg.name, func(t *testing.T) {
			// The planted values must win over an inherited real
			// token or GODEBUG: exec passes duplicates through, and
			// the child reads the first match.
			var env []string
			for _, kv := range os.Environ() {
				switch {
				case strings.HasPrefix(kv, "GITHUB_TOKEN="),
					strings.HasPrefix(kv, "GH_TOKEN="),
					strings.HasPrefix(kv, "GODEBUG="):
				default:
					env = append(env, kv)
				}
			}
			cmd := exec.Command(os.Args[0])
			cmd.Env = append(env,
				"GHTOKEN_PROBE="+leg.mode,
				"GHTOKEN_PROBE_URL="+srv.URL,
				"GITHUB_TOKEN="+marker,
				"GH_TOKEN=",
				"GODEBUG=http2debug=2",
			)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("the probe child failed (%v): %s", err, out)
			}
			select {
			case got := <-observations:
				if want := leg.wantProto + "|Bearer " + marker; got != want {
					t.Fatalf("the server saw %q, want the token over %s", got, leg.wantProto)
				}
			default:
				t.Fatal("the probe never reached the server, so nothing proved the transport")
			}
			if leaked := strings.Contains(string(out), marker); leaked != leg.wantMarker {
				t.Errorf("the probe output contains the marker = %v, want %v — output: %s",
					leaked, leg.wantMarker, out)
			}
		})
	}
}

// TestTransportLeavesNoIdlePooledConnections pins the keep-alive half
// of Transport's contract: net/http prints bytes an idle pooled
// connection receives ("Unsolicited response received on idle HTTP
// channel", log.Printf, before any caller error filtering), so the
// authenticated ride must pool nothing — every request on its own
// connection, closed after the response. The base transport stays
// untouched: its two requests reuse one pooled connection.
func TestTransportLeavesNoIdlePooledConnections(t *testing.T) {
	var mu sync.Mutex
	remotes := make(map[string]bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		remotes[r.RemoteAddr] = true
		mu.Unlock()
	}))
	defer srv.Close()

	twoGets := func(rt http.RoundTripper) {
		client := &http.Client{Transport: rt, Timeout: 10 * time.Second}
		for i := 0; i < 2; i++ {
			resp, err := client.Get(srv.URL)
			if err != nil {
				t.Fatalf("request %d failed: %v", i, err)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
	}

	twoGets(Transport(nil))
	mu.Lock()
	authConns := len(remotes)
	mu.Unlock()
	if authConns != 2 {
		t.Errorf("the authenticated ride used %d connections for 2 requests, want 2 — nothing may be pooled", authConns)
	}

	twoGets(nil) // http.DefaultTransport: the anonymous ride
	mu.Lock()
	total := len(remotes)
	mu.Unlock()
	if got := total - authConns; got != 1 {
		t.Errorf("the base transport opened %d connections for 2 requests, want 1 — its keep-alives must stay", got)
	}
}
