// Package workload deploys the Infinispan example's workload: one
// Infinispan CR on the single cluster, in the default namespace — the
// one the route-shim layer watches — with the server version pinned,
// storage ephemeral, and the exposure set to the Route type the
// operator's own CI cannot test on plain kind. The operator, which
// the olm package installed with an AllNamespaces OperatorGroup,
// watches every namespace and reconciles the CR wherever it lands.
//
// The operator detects the OpenShift surface itself: the Route API
// being served selects the Route implementation of
// spec.expose.type=Route (on plain kind the operator falls back to an
// Infinispan CR that exposes nothing but an Ingress shim), and the
// service-ca CRD being served makes the operator's admission webhook
// default spec.security.endpointEncryption to the
// service.beta.openshift.io serving certs — the real service-ca
// operator then signs the server's certificate, and the Route is
// created with TLS passthrough carrying that certificate. The recipe
// sets spec.expose.host because the operator's pinned
// github.com/openshift/api dependency predates the field's omitempty
// tag: a hostless Route is serialized with an empty spec.host, which
// the real Route CRD's pattern refuses. The host this recipe renders
// uses the platform-objects layer's domain; the shim's NodePort
// reachability enforces no host rule, so the host's DNS resolving
// nowhere changes nothing on this substrate.
//
// A reused cluster passes an adoption gate before any apply: a live
// Infinispan CR carrying spec.image — the one image override the CRD
// carries, which takes precedence over the version→digest map the
// committed CSV pins — would keep the field through the apply and run
// an image the committed catalog never vouched for, so it is refused
// rather than reported as converged.
//
// Re-running converges: the apply is a server-side apply of the same
// content under the same field manager, and the bounded wait is
// already satisfied. Failures name the phase and the cause, and leave
// the cluster exactly as it is (kind-ocp delete cleans up).
package workload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/stackrox/kind-ocp/examples/infinispan/olm"
	"github.com/stackrox/kind-ocp/internal/kube"
)

// infinispanAPIVersion is the API the workload lives in. The
// preflight asks for it, so a cluster without the operator's CRDs
// fails in seconds instead of at a wait's timeout.
const infinispanAPIVersion = "infinispan.org/v1"

// Wait budgets. Fixed constants, not options: bounded waits, with
// headroom for the cold image pull of the pinned server image on slow
// links.
const (
	// preflightTimeout bounds the pre-apply cluster reads — the
	// discovery check and the adoption gate's read.
	preflightTimeout = 2 * time.Minute

	// waitTimeout bounds the workload's readiness wait.
	waitTimeout = 15 * time.Minute
)

// Options configures one workload deployment.
type Options struct {
	// KubeconfigPath is the cluster-admin kubeconfig of the cluster to
	// deploy on. Required.
	KubeconfigPath string

	// Log receives the deployment's progress lines. Nil means
	// slog.Default.
	Log *slog.Logger
}

// Exposure is the workload's served surface once the wait passed: the
// Route's host, and the NodePort the route-shim allocated for it —
// the reachability contract the readiness proof dials (nodeIP:nodePort
// with any Host header, the backend's own TLS carried through).
type Exposure struct {
	// Host is the Route's spec.host, the operator's console URL
	// derives from.
	Host string
	// NodePort is the port the shim's NodePort Service exposes the
	// Route's backend on.
	NodePort int32
}

// Deploy applies the Infinispan CR on the cluster behind
// opts.KubeconfigPath and waits, bounded, until the cluster reports
// itself well-formed across every object that carries its state: the
// Infinispan CR's WellFormed condition, the ready pods the CR's own
// status names (each running the pinned server image's exact digest),
// the operator's Route with the shim's Admitted ingress, and the
// shim's NodePort Service. It returns the exposure the readiness
// proof dials.
func Deploy(ctx context.Context, opts Options) (Exposure, error) {
	if opts.KubeconfigPath == "" {
		return Exposure{}, errors.New("infinispan workload: KubeconfigPath is required")
	}
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}

	client, err := openClient(opts.KubeconfigPath)
	if err != nil {
		return Exposure{}, err
	}
	if err := preflight(ctx, client); err != nil {
		return Exposure{}, err
	}

	objects := Objects()
	if err := refuseRetainedSpecFields(ctx, client, objects); err != nil {
		return Exposure{}, err
	}
	log.Info("deploying the Infinispan cluster", "infinispan", ClusterName, "namespace", WorkloadNamespace, "expose", "Route", "host", routeHost)
	if err := client.Apply(ctx, olm.FieldManager, objects); err != nil {
		return Exposure{}, fmt.Errorf("applying the Infinispan cluster: %w", err)
	}
	exposure, err := waitForCluster(ctx, client, waitTimeout)
	if err != nil {
		return Exposure{}, err
	}
	log.Info("the Infinispan cluster is well-formed and exposed", "host", exposure.Host, "nodePort", exposure.NodePort)
	return exposure, nil
}

// openClient loads one kubeconfig and builds the one client set the
// whole deployment uses: every request resolves exactly the cluster
// that load resolved, and the shared transport refuses redirects.
func openClient(kubeconfigPath string) (*kube.Client, error) {
	cfg, err := kube.RESTConfig(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("loading the kubeconfig: %w", err)
	}
	client, err := kube.NewNoRedirectClientFromConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("building Kubernetes clients: %w", err)
	}
	return client, nil
}

// preflight refuses a cluster the workload cannot land on, in seconds
// with the reason: the Infinispan CRDs come with the operator layer
// this example runs first.
func preflight(ctx context.Context, client *kube.Client) error {
	preflightCtx, cancel := context.WithTimeout(ctx, preflightTimeout)
	defer cancel()
	served, err := kube.GroupVersionServed(preflightCtx, client.Discovery, infinispanAPIVersion)
	if err != nil {
		return fmt.Errorf("checking for the Infinispan CRDs: %w", err)
	}
	if !served {
		return fmt.Errorf("API %s is not served: the Infinispan operator installs the CRDs — run the example's operator layer on this cluster first", infinispanAPIVersion)
	}
	return nil
}

// Objects renders the workload: the single Infinispan CR. The render
// is a pure function — no run-time inputs.
func Objects() []*unstructured.Unstructured {
	return []*unstructured.Unstructured{infinispanCR()}
}
