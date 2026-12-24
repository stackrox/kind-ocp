package proof

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
	"github.com/stackrox/kind-ocp/examples/infinispan/workload"
)

// tlsServer serves the proof's fixture endpoint over TLS with a
// self-signed certificate whose issuer CN the case chooses — the
// certificate the passthrough Route would carry.
func tlsServer(t *testing.T, issuerCN string, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating the fixture key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: issuerCN},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		DNSNames:     []string{"example.default.svc"},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("signing the fixture certificate: %v", err)
	}
	cert := tls.Certificate{Certificate: [][]byte{certDER}, PrivateKey: key}

	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

// proofClient is the HTTP client Prove dials with — the same
// transport shape (TLS verification skipped; the issuer check is the
// proof).
func proofClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // the issuer check is the proof; see the package comment
			DisableKeepAlives: true,
		},
		Timeout: dialTimeout,
	}
}

// TestAttemptDemandsThePinnedServerAndTheServiceCA pins the gate's
// every demand: HTTP 200, the pinned server version in the banner,
// and the service CA as the certificate's issuer — each refusal names
// the demand it failed, and only a response passing all of them is a
// pass.
func TestAttemptDemandsThePinnedServerAndTheServiceCA(t *testing.T) {
	serverBody := func(version string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]string{
				"version":            version,
				"cache-manager-name": "default",
			})
		}
	}
	for _, tc := range []struct {
		name   string
		issuer string
		body   string
		why    string
	}{
		{
			name:   "the pinned server behind a service-ca-signed certificate",
			issuer: serviceCASignerPrefix + "@1798125471",
			body:   "Infinispan 'Tripel Karmeliet' " + infinispanpins.ServerVersion,
		},
		{
			name:   "a foreign certificate issuer",
			issuer: "someone-elses-signer",
			body:   "Infinispan 'Tripel Karmeliet' " + infinispanpins.ServerVersion,
			why:    "want the cluster's",
		},
		{
			name:   "a drifted server version",
			issuer: serviceCASignerPrefix + "@1798125471",
			body:   "Infinispan 'Some Other' 0.0.0",
			why:    "want the pinned",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := tlsServer(t, tc.issuer, serverBody(tc.body))
			var served serverInfo
			ok, why := attempt(context.Background(), proofClient(), server.URL+"/rest/v2/server", workload.RouteHost(), &served)
			if tc.why == "" {
				if !ok {
					t.Fatalf("attempt refused the passing endpoint: %s", why)
				}
				if !strings.Contains(served.Version, infinispanpins.ServerVersion) {
					t.Errorf("the pass did not record the server banner: %+v", served)
				}
				if !strings.HasPrefix(served.Issuer, serviceCASignerPrefix) {
					t.Errorf("the pass did not record the issuer: %+v", served)
				}
				return
			}
			if ok {
				t.Fatalf("attempt accepted the endpoint, want the hold naming %q", tc.why)
			}
			if !strings.Contains(why, tc.why) {
				t.Errorf("attempt's why = %q, want it to carry %q", why, tc.why)
			}
		})
	}
}

// TestAttemptRefusesEveryOtherAnswer pins the gate's shape refusals:
// a non-200 answer, a plain-HTTP answer (no TLS state), and a body
// that is not the server info JSON.
func TestAttemptRefusesEveryOtherAnswer(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		plain   bool
		why     string
	}{
		{
			name: "a 401 answer",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			},
			why: "answered HTTP 401",
		},
		{
			name: "a body that is not the server info JSON",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("<html>console</html>"))
			},
			why: "not the server info JSON",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := tlsServer(t, serviceCASignerPrefix+"@1798125471", tc.handler)
			var served serverInfo
			ok, why := attempt(context.Background(), proofClient(), server.URL+"/rest/v2/server", workload.RouteHost(), &served)
			if ok {
				t.Fatalf("attempt accepted the endpoint, want the hold naming %q", tc.why)
			}
			if !strings.Contains(why, tc.why) {
				t.Errorf("attempt's why = %q, want it to carry %q", why, tc.why)
			}
		})
	}

	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"version":"x"}`))
	}))
	t.Cleanup(plain.Close)
	var served serverInfo
	ok, why := attempt(context.Background(), proofClient(), plain.URL+"/rest/v2/server", workload.RouteHost(), &served)
	if ok {
		t.Fatal("attempt accepted a plain-HTTP answer, want the hold naming the missing TLS")
	}
	if !strings.Contains(why, "plain HTTP") {
		t.Errorf("attempt's why = %q, want it to name the plain-HTTP answer", why)
	}
}

// TestProveRefusesAnIncompleteExposure pins the guard: the proof runs
// only on the workload layer's own Exposure.
func TestProveRefusesAnIncompleteExposure(t *testing.T) {
	for _, tc := range []struct {
		name     string
		exposure workload.Exposure
	}{
		{name: "no exposure at all"},
		{name: "a NodePort without a host", exposure: workload.Exposure{NodePort: 32355}},
		{name: "a host without a NodePort", exposure: workload.Exposure{Host: workload.RouteHost()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Prove(context.Background(), Options{}, tc.exposure)
			if err == nil || !strings.Contains(err.Error(), "Exposure") {
				t.Errorf("Prove = %v, want the refusal naming the missing Exposure", err)
			}
		})
	}
}
