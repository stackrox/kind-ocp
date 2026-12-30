# Infinispan operator starter (example)

A recipe for the workload whose CI kind-ocp most directly answers:
the Infinispan operator (upstream of Red Hat Data Grid) runs its e2e
on plain kind, where its `expose.type: Route` option cannot be tested
at all — their `scripts/ci/kind-with-olm.sh` builds the OLM substrate
by hand, and the Route path needs an OpenShift API surface. This
recipe proves that path on one kind-ocp cluster, end to end through
the operator's real install: the operator is installed through OLM
from the example's own pinned OperatorHub community catalog, forms
one Infinispan cluster in the `default` namespace, and the operator's
own OpenShift detection does the rest — it selects the Route
implementation of the exposure (not the Ingress fallback plain kind
gets), defaults its endpoint encryption to the
`service.beta.openshift.io` serving certs because the real
service-ca operator is running, and creates the Route with TLS
passthrough. The route-shim admits the Route and programs its
NodePort, and the run ends with the readiness gate: the pinned
Infinispan server answers `/rest/v2/server` through
`https://<nodeIP>:<nodePort>`, its certificate issued by the cluster's
service CA.

Single-cluster scope: the recipe creates exactly one cluster
(`--count` must be 1). Cross-site (Xsite) replication across two
clusters is the documented follow-up, not part of this example.

The design record is `docs/design/infinispan-operator-starter.md`;
the roadmap item is `docs/PLAN.md` §7.

## Prerequisites

- Docker (a running daemon; on macOS with Docker Desktop see the
  [macOS pitfalls](../../docs/troubleshooting.md#macos-pitfalls) for
  the `DOCKER_HOST` and buildx notes).
- Network access to the image registries the pins name (quay.io).
- A Go toolchain, to run the example from a checkout:

```
go run -buildvcs=true ./examples/infinispan [--prefix <p>] [--state-root <r>]
```

`--count` must be 1: the recipe proves one exposed cluster.

The example creates the prefix's cluster itself (full profile, the
façade's own create-or-reconcile) and installs everything on top. It
creates no credentials at all. Re-running converges: the applies are
server-side applies of the same content, the waits are already
satisfied, and the readiness gate re-proves the endpoint. A reused
cluster passes adoption gates before any apply, per cluster and ahead
of that cluster's own apply: a live Infinispan CR carrying a
`spec.image` override the recipe never renders is refused (it takes
precedence over the image the committed catalog's operand map pins),
and the install layer carries the same gates one level down — a live
CatalogSource carrying a `spec.image`, or a live Subscription
carrying a `spec.config`, is refused rather than reported as
converged. The refusals name the object and the field, never the
retained contents.

## What the run proves — and what it does not

Proven, end to end: the operator installed through OLM from exactly
the committed catalog bytes, the operator Deployment running exactly
the runtime inputs the committed CSV declares (the rollout wait
compares the live Deployment against the CSV's own declaration), the
Infinispan cluster well-formed (the CR's WellFormed condition, the
ready server pods each running the pinned server image's exact
digest), the operator's OpenShift detection selecting the real paths —
a Route with TLS passthrough onto the cluster's Service, created
because the Route API is served; a serving cert requested from the
service-ca because the `servicecas` CRD exists — the route-shim
admitting the Route (status.ingress Admitted=True) and programming
its NodePort Service, and the exposure dialed from outside the
cluster: HTTP 200 from `/rest/v2/server` naming the pinned server
version, over a TLS certificate whose issuer is the cluster's
`openshift-service-serving-signer`.

Not proven: cross-site replication (one cluster), anything needing
the real router's TLS termination (the Route is passthrough — the
client sees the backend's own certificate, and the shim's NodePort
carries it untouched), DNS for the Route's host (the shim does not
configure DNS; the proof dials the node address with the Route's host
as the HTTP Host header), cache operations behind authentication (the
endpoint's auth-gated paths stay auth-gated; the proof reads the
unauthenticated server-info endpoint), and Xsite.

Failures exit non-zero naming the cluster, the phase, and the cause,
and leave the cluster in place for debugging. The run prints what it
proved plus the exact cleanup command; the shape is:

```
kind-ocp delete --config '' --prefix <p> --state-root <r>
```

## Pins and determinism

Every external input is pinned, and the pins live in
`examples/infinispan/infinispanpins` — the same values the example
enforces and `make check-pins` reports on:

| Input | Pin |
|---|---|
| OperatorHub community bundle | `quay.io/operatorhubio/infinispan@sha256:a3c74831…` (its `/manifests` content is committed under `examples/infinispan/catalog/manifests`) |
| Operator / CSV version | `2.5.20` |
| Operator image | `quay.io/infinispan/operator@sha256:6355c7fa…` (the committed CSV's operator slot) |
| Server version and image | `16.3.3`, `quay.io/infinispan/server@sha256:fa558bab…` (the operand-map entry the CR's `spec.version` selects) |
| Catalog server image | `quay.io/operator-framework/opm:v1.73.0@sha256:e5a62206…` |
| Regeneration crane | `go-containerregistry/cmd/crane v0.22.1` |

The Infinispan bundle, unlike the Strimzi bundle, ships floating
tags: the committed catalog manifests are the bundle's `/manifests`
content with the floating references the pin table records — the
operator image and the server image the recipe's `spec.version`
selects — closed to immutable digests, the same closure the
monitoring layer performs on its bundle. The operand map's other
entries stay as the bundle ships them: the recipe pins
`spec.version`, so no other entry is ever pulled, and rewriting them
would pin digests this example neither runs nor re-verifies. The
committed catalog is regenerated by `make pin-infinispan-catalog`:
the tool hash-verifies the bundle's manifest against its pin,
re-resolves every floating tag the table records and refuses one that
moved under its pin, and verifies every image that runs plus the
catalog server image is a multi-arch manifest list (linux/amd64 and
linux/arm64 — the example runs on Apple Silicon) before it writes.
An unchanged-pin re-run is byte-identical. Bump procedures are in
[docs/maintenance.md](../../docs/maintenance.md); the weekly
staleness report covers the release, the catalog server image, and
the example's crane pin, and records the digest-only pins as
exclusions with their reasons.

A pin bump is delete-and-recreate for the clusters by design: the
install's binding gate refuses a cluster whose catalog server was
staged from different bytes, because a running operator would keep
serving the old content otherwise.

## Why the workload lands in the default namespace

The route-shim layer watches the `default` namespace unless its
`watchedNamespaces` setting says otherwise, and this recipe never
broadens that scope: the Infinispan CR lands in `default`, where the
Route the operator creates is watched and admitted. The operator
watches every namespace through an AllNamespaces OperatorGroup, so
the CR is reconciled wherever it lands. The recipe reads no
kind-ocp config file and no `KIND_OCP_*` environment — an ambient
configuration cannot change what it deploys.

## The expose host, and what the operator cannot do hostless

The operator's pinned `github.com/openshift/api` dependency predates
the Route `spec.host` field's `omitempty` tag, so an unset host is
serialized as an empty string the real Route CRD's pattern refuses.
The recipe sets `spec.expose.host`
(`example-default.apps.kind-platform.example.com`, the
platform-objects layer's domain) — the shim's NodePort reachability
enforces no host rule, so the DNS name resolving nowhere changes
nothing on this substrate.

## Secrets handling

There are none — the recipe's credential policy. The operator mints
its own generated credentials in the CR's namespace for the
auth-gated endpoints; the recipe creates no credentials and its
proof reads the unauthenticated server-info endpoint. The transport
is the cluster's own NodePort on the shared kind network: do not
point this recipe at data you care about, and do not run it beside
untrusted tenants on the same Docker daemon.

## Known limitations

- The servers' storage is ephemeral by design; a server pod restart
  discards its data (`kind-ocp delete` removes cluster and data
  together).
- The config listener the operator deploys beside the cluster
  (default-enabled) runs the same pinned server image.
- Cross-site (Xsite) topologies need two clusters and the operator's
  cross-site configuration — a documented follow-up, out of scope
  here.
