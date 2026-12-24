// Package proof runs the Infinispan example's readiness gate — the
// recipe's proof layer over the workload layer: the exposure the
// workload's wait proved (the Route's host and the route-shim's
// NodePort) is dialed end to end from outside the cluster, through
// the node's address on the shared kind network, and the response
// must be the Infinispan server's own.
//
// The proof dials https://nodeIP:nodePort — the reachability contract
// the shim provides for an admitted Route — with the Route's host as
// the HTTP Host header, and demands three things of one response: the
// Infinispan REST endpoint answering /rest/v2/server with HTTP 200;
// the server banner naming the pinned server version (the response
// body the pinned image alone produces); and the TLS handshake
// carrying a certificate issued by the cluster's own service CA — the
// real service-ca operator the substrate runs, whose signer the
// operator's OpenShift detection requested the serving cert from,
// carried untouched through the Route's TLS passthrough. TLS
// verification against the node address is skipped on purpose: the
// certificate names the Service (example.default.svc), not the node
// the NodePort is dialed on — the issuer check is the proof, and the
// same certificate reaches a real client through the Route on real
// OpenShift.
//
// Every wait is bounded; a failure names the phase and the cause, and
// leaves the cluster in place for debugging (kind-ocp delete cleans
// up).
package proof

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
	"github.com/stackrox/kind-ocp/examples/infinispan/workload"
	"github.com/stackrox/kind-ocp/internal/kube"
)

// Wait budgets. Fixed constants, not options: bounded waits, the
// recipe's convention.
const (
	// discoveryTimeout bounds the node-address resolution — two API
	// reads against a local API server.
	discoveryTimeout = 30 * time.Second

	// dialTimeout bounds one HTTP attempt: the server answers or the
	// attempt ends, never hangs the wait.
	dialTimeout = 15 * time.Second

	// waitTimeout bounds the whole readiness gate.
	waitTimeout = 5 * time.Minute
)

// serviceCASignerPrefix is the CN prefix the service-ca operator's
// serving-cert signer carries. The pinned server's certificate is
// issued by it exactly because the operator's OpenShift detection
// found the service-ca and requested a serving cert; a certificate
// from any other issuer is not the substrate's service CA signing the
// backend the Route carries.
const serviceCASignerPrefix = "openshift-service-serving-signer"

// Options configures one proof run.
type Options struct {
	// KubeconfigPath is the cluster-admin kubeconfig of the cluster to
	// prove. Required.
	KubeconfigPath string

	// Log receives the proof's progress lines. Nil means slog.Default.
	Log *slog.Logger
}

// Prove dials the workload's exposure end to end and refuses anything
// that is not the pinned Infinispan server answering through the
// Route's NodePort with a service-ca-signed certificate.
func Prove(ctx context.Context, opts Options, exposure workload.Exposure) error {
	if exposure.Host == "" || exposure.NodePort <= 0 {
		return errors.New("infinispan proof: Prove needs the workload layer's Exposure")
	}
	if opts.KubeconfigPath == "" {
		return errors.New("infinispan proof: KubeconfigPath is required")
	}
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}

	addr, err := resolveNodeAddress(ctx, opts.KubeconfigPath)
	if err != nil {
		return err
	}
	target := fmt.Sprintf("https://%s", net.JoinHostPort(addr.String(), fmt.Sprint(exposure.NodePort)))
	log.Info("proving the exposed endpoint through the Route's NodePort", "target", target, "host", exposure.Host)

	// The one client the whole proof dials with: TLS verification
	// skipped on purpose (the certificate names the Service, not the
	// node address — the issuer check below is the proof), redirects
	// refused, every request bounded by its own timeout.
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // the issuer check is the proof; see the package comment
			DisableKeepAlives: true,
		},
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			return fmt.Errorf("the endpoint redirected to %s — the proof dials the server itself, not a redirect chain", via[0].URL)
		},
		Timeout: dialTimeout,
	}
	url := target + "/rest/v2/server"

	var served serverInfo
	err = kube.WaitForCondition(ctx, waitTimeout,
		fmt.Sprintf("the Infinispan REST endpoint answering at %s with the pinned server and the service CA's certificate", target),
		fmt.Sprintf("the Infinispan REST endpoint did not answer at %s — the Route is admitted and the cluster well-formed, so read the server pod's logs and the route-shim controller's logs; the cluster is left in place for debugging (kind-ocp delete cleans up)", target),
		func(ctx context.Context) (bool, string) {
			return attempt(ctx, client, url, exposure.Host, &served)
		})
	if err != nil {
		return err
	}
	log.Info("proved the exposed endpoint", "server", served.Version, "issuer", served.Issuer, "nodePort", exposure.NodePort)
	return nil
}

// serverInfo is what one passing attempt observed: the server banner
// and the TLS certificate's issuer.
type serverInfo struct {
	Version string
	Issuer  string
}

// attempt is one end-to-end observation: dial the NodePort with the
// Route's host, demand HTTP 200, the pinned version in the server
// banner, and the service CA as the certificate's issuer. A response
// that fails any demand is a hold naming the demand; only a response
// that passes all of them fills served.
func attempt(ctx context.Context, client *http.Client, url, host string, served *serverInfo) (bool, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, fmt.Sprintf("building the request: %v", err)
	}
	req.Host = host
	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Sprintf("the endpoint did not answer: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Sprintf("the endpoint answered HTTP %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if resp.TLS == nil || len(resp.TLS.PeerCertificates) == 0 {
		return false, "the endpoint answered over plain HTTP — the Route carries TLS passthrough, so the proof must see the backend's own certificate"
	}
	issuer := resp.TLS.PeerCertificates[0].Issuer.CommonName
	if !strings.HasPrefix(issuer, serviceCASignerPrefix) {
		return false, fmt.Sprintf("the endpoint's certificate was issued by %q, want the cluster's %q signer — the service-ca operator must be the certificate's issuer", issuer, serviceCASignerPrefix)
	}
	var info struct {
		Version          string `json:"version"`
		CacheManagerName string `json:"cache-manager-name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&info); err != nil {
		return false, fmt.Sprintf("the endpoint's response is not the server info JSON: %v", err)
	}
	if !strings.Contains(info.Version, infinispanpins.ServerVersion) {
		return false, fmt.Sprintf("the endpoint reports server %q, want the pinned %q", info.Version, infinispanpins.ServerVersion)
	}
	served.Version = info.Version
	served.Issuer = issuer
	return true, ""
}

// resolveNodeAddress returns the cluster's control-plane node internal
// address on the kind network — the address the proof dials the
// NodePort on. kind-ocp clusters are single-node, so exactly one is
// expected. IPv4 is preferred so the dialed URL needs no bracket
// formatting.
func resolveNodeAddress(ctx context.Context, kubeconfigPath string) (netip.Addr, error) {
	cfg, err := kube.RESTConfig(kubeconfigPath)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("loading the kubeconfig: %w", err)
	}
	client, err := kube.NewNoRedirectClientFromConfig(cfg)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("building Kubernetes clients: %w", err)
	}
	discoverCtx, cancel := context.WithTimeout(ctx, discoveryTimeout)
	defer cancel()
	nodes, err := client.Clientset.CoreV1().Nodes().List(discoverCtx, metav1.ListOptions{
		LabelSelector: "node-role.kubernetes.io/control-plane",
	})
	if err != nil {
		return netip.Addr{}, fmt.Errorf("listing control-plane nodes: %w", err)
	}
	var v6 netip.Addr
	for _, node := range nodes.Items {
		for _, addr := range node.Status.Addresses {
			if addr.Type != corev1.NodeInternalIP || addr.Address == "" {
				continue
			}
			parsed, err := netip.ParseAddr(addr.Address)
			if err != nil {
				continue
			}
			if parsed.Is4() {
				return parsed, nil
			}
			v6 = parsed
		}
	}
	if v6.IsValid() {
		return v6, nil
	}
	return netip.Addr{}, errors.New("no control-plane node reports an internal address")
}
