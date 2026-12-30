// Command infinispan installs the Infinispan operator on a kind-ocp
// cluster, through OLM, from the example's own pinned OperatorHub
// community catalog, then forms one Infinispan cluster whose
// spec.expose.type=Route path their own CI cannot test on plain kind:
// the operator detects the real Route API and creates a Route with TLS
// passthrough, the route-shim admits it and programs its NodePort,
// and the real service-ca signs the server certificate the passthrough
// carries. Deliberately not product functionality: kind-ocp creates
// clusters, this deploys third-party software on top, driving kind-ocp
// through its public surface exactly as an outside consumer would (a
// package main, so nothing can import it).
//
// The catalog is this repo's committed content: the digest-pinned
// OperatorHub community-operators bundle's manifests with the floating
// image references the pin table records closed to immutable digests,
// served by a digest-pinned opm image the run stages in the olm
// namespace, so OLM resolves the Subscription against exactly the
// bytes committed here. A reused catalog server is bound to those
// bytes before anything is applied — an immutable ConfigMap plus the
// stream's SHA-256 in the pod's immutable spec — so a cluster staged
// from different bytes is refused with the delete-and-recreate remedy
// instead of reported as converged. The run waits until the
// Subscription resolves exactly the CSV those bytes publish, that
// ClusterServiceVersion Succeeded, and its Deployment rolled out
// running exactly the committed CSV's runtime inputs, then deploys
// the workload: one Infinispan cluster in the default namespace —
// the one the route-shim layer watches — with the server version
// pinned and storage ephemeral. A reused cluster passes adoption
// gates before any apply: a live CatalogSource carrying a spec.image,
// a live Subscription carrying a spec.config, or a live Infinispan CR
// carrying a spec.image the recipe never renders — fields another
// manager owns, which the apply would keep — are refused rather than
// reported as converged. The run then proves itself — the readiness
// gate: the exposure the workload's wait established is dialed
// end-to-end from outside the cluster, and the response must be the
// pinned Infinispan server's own, over a certificate issued by the
// cluster's service CA. It prints what it proved and the exact
// cleanup command.
//
// Beyond Docker it needs network access to the image registries the
// pins name. The example creates no credentials at all. Failures exit
// non-zero naming the cluster, the phase, and the cause; the clusters
// are left in place for debugging (kind-ocp delete cleans up).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"

	"github.com/stackrox/kind-ocp/config"
	"github.com/stackrox/kind-ocp/examples/infinispan/olm"
	"github.com/stackrox/kind-ocp/examples/infinispan/proof"
	"github.com/stackrox/kind-ocp/examples/infinispan/workload"
	"github.com/stackrox/kind-ocp/internal/shell"
)

func main() {
	cfg, err := parseFlags(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			// A help request is a successful exit that prints
			// nothing but the usage: the usage is the answer, and
			// nothing deploys.
			return
		}
		fail(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := deploy(ctx, cfg, log); err != nil {
		fail(err)
	}
}

// parseFlags parses the command line into the run's configuration,
// through the single-cluster guard: one parse-to-validation path, so
// an explicit --count 2 cannot hide behind the unset default. A help
// request writes the usage to helpOutput and returns flag.ErrHelp,
// which main turns into a successful exit — the flag set's own error
// output is discarded so failures report through one path.
func parseFlags(args []string, helpOutput io.Writer) (*config.Config, error) {
	flags := flag.NewFlagSet("infinispan-example", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	prefix := flags.String("prefix", "", "cluster name prefix (default kind-ocp)")
	count := flags.Int("count", 1, "number of clusters; the recipe proves exactly one")
	stateRoot := flags.String("state-root", "", "kind-ocp state root (default $XDG_STATE_HOME/kind-ocp)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			flags.SetOutput(helpOutput)
			flags.Usage()
		}
		return nil, err
	}
	cfg, err := resolveConfig(*prefix, *stateRoot, *count)
	if err != nil {
		return nil, err
	}
	if err := requireSingleCluster(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "infinispan example: %v\n", err)
	os.Exit(1)
}

// requireSingleCluster refuses a count other than one: the recipe
// proves one operator install, one exposed cluster, and one
// end-to-end dial, so extra clusters would carry nothing the proof
// reads.
func requireSingleCluster(cfg *config.Config) error {
	if cfg.Count != 1 {
		return fmt.Errorf("--count must be 1: the example proves one exposed Infinispan cluster (got %d)", cfg.Count)
	}
	return nil
}

// deploy runs the whole recipe. Each phase's errors name the phase and
// the cluster; the cluster is a kind-ocp cluster and stays in place on
// failure (kind-ocp delete cleans up every failure path).
func deploy(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	records, kubeconfigs, err := ensureClusters(ctx, cfg, log)
	if err != nil {
		return err
	}
	cluster := records[0].Name

	// The operator first: the workloads cannot reconcile without it.
	log.Info("installing the Infinispan operator", "cluster", cluster)
	if err := olm.Install(ctx, olm.Options{KubeconfigPath: kubeconfigs[cluster], Log: log}); err != nil {
		return fmt.Errorf("installing the Infinispan operator on %s: %w", cluster, err)
	}

	// The workload: one Infinispan cluster exposed through a Route.
	log.Info("deploying the Infinispan cluster", "cluster", cluster)
	exposure, err := workload.Deploy(ctx, workload.Options{KubeconfigPath: kubeconfigs[cluster], Log: log})
	if err != nil {
		return fmt.Errorf("deploying the Infinispan cluster on %s: %w", cluster, err)
	}

	// The readiness gate — the end-to-end proof: the pinned Infinispan
	// server answering through the Route's NodePort with a
	// service-ca-signed certificate. A converging re-run re-proves it.
	log.Info("proving the exposed endpoint", "cluster", cluster)
	if err := proof.Prove(ctx, proof.Options{KubeconfigPath: kubeconfigs[cluster], Log: log}, exposure); err != nil {
		return fmt.Errorf("proving the exposed endpoint on %s: %w", cluster, err)
	}

	printSummary(cfg, records[0], kubeconfigs[cluster], exposure)
	return nil
}

func printSummary(cfg *config.Config, record clusterRecord, kubeconfig string, exposure workload.Exposure) {
	fmt.Fprintf(os.Stderr, "\nThe Infinispan operator is running on %s, installed through OLM from the example's pinned catalog\n", record.Name)
	fmt.Fprintf(os.Stderr, "The Infinispan cluster is well-formed and exposed: the operator created the Route %s with TLS passthrough, the route-shim admitted it and exposed it on NodePort %d\n", workload.RouteName(), exposure.NodePort)
	fmt.Fprintf(os.Stderr, "Proved end-to-end: the pinned Infinispan %s answered /rest/v2/server through https://<nodeIP>:%d, its certificate issued by the cluster's service CA\n", pinnedServerVersion(), exposure.NodePort)
	fmt.Fprintf(os.Stderr, "  %s: kubectl --kubeconfig %s -n %s get csv,infinispan,route,svc\n",
		record.Name, shell.Quote(kubeconfig), workload.WorkloadNamespace)
	fmt.Fprintf(os.Stderr, "Cleanup: %s\n", deleteCommand(cfg))
}
