# Infinispan operator starter example

## 2026-12-24 — the example, from spike to recipe (owner-ordered single-session round)

**Status:** Landed on the round branch (draft PR) — the roadmap item stays unchecked until merge.

### What
`examples/infinispan`: one kind-ocp cluster, the Infinispan operator
installed through OLM from the example's own pinned OperatorHub
community catalog, one Infinispan cluster with `expose.type: Route`,
and a readiness gate proving the exposure end to end — the path the
upstream project's own CI cannot test on plain kind. Plus the
regeneration tool (`make pin-infinispan-catalog`), the check-pins
inventory entries, the README, and the design record.

### Why
The adoption research's top-ranked candidate (9/10,
/tmp/opencode/redhat-fit-report.md §1.2, §2): the only project whose
docs already name the three gaps kind-ocp fills — a DIY
kind-with-OLM script, an `EXPOSE_SERVICE_TYPE=Route` option
untestable on plain kind, and Xsite tests that need two clusters or
prepared OKD. This recipe proves the first two on one cluster.

### Spike (the gate before the recipe)
Verified live on a throwaway full-profile cluster (evidence:
/tmp/opencode/infinispan-example/spike-findings.md, spike.log):
- The operator v2.5.20 installed through OLM from a committed-bytes
  FBC catalog (the strimzi delivery shape) — CSV Succeeded, including
  its OLM-managed admission webhooks.
- Its OpenShift detection selected the real paths: Route API served
  → Route implementation of expose.type (not the plain-kind Ingress
  fallback); `servicecas` CRD served → encryption auto-defaulted to
  service.beta.openshift.io serving certs → the real service-ca
  signed the server cert.
- The route-shim admitted the operator's Route (Admitted=True) and
  programmed its NodePort; `https://<nodeIP>:<nodePort>` answered
  `/rest/v2/server` with the pinned server banner over a
  service-ca-issued certificate. PASS.
- One required adaptation found: the operator's 2018-era
  `github.com/openshift/api` pin serializes a hostless Route with
  `host: ""`, which the real Route CRD refuses → the recipe sets
  `spec.expose.host`.

### How
- Pins: the bundle digest (operatorhub.io infinispan stable head
  v2.5.20), the CSV version, the operator and server image digests
  (both multi-arch manifest lists), the opm catalog server, and the
  example's own crane pin.
- The Infinispan CSV ships floating tags where the Strimzi CSV ships
  digests: the committed catalog closes to digests what runs (the
  operator slot and the server entry the CR's pinned `spec.version`
  selects) through the monitoring layer's rewrite-table discipline;
  the operand map's ~60 other entries stay as the bundle ships them
  (inert for this recipe — smaller than rewriting them, and no
  re-verification burden this example cannot carry).
- The olm package is the Strimzi install carried over whole
  (delivery, binding gates, resolution and rollout waits), with three
  deltas: the `infinispan` namespace, the `infinispan`/`stable`
  catalog identity, and an AllNamespaces OperatorGroup — the workload
  lands in `default`, the namespace the route-shim watches by
  default, and an OwnNamespace operator could not see it.
- The workload wait reads WellFormed, the ready pods the CR's own
  status names (each running the pinned server image's exact digest
  — the Infinispan CR carries no observedGeneration, so the pods
  beside the condition are the live state), the Route (TLS
  passthrough onto the cluster's Service, Admitted), and the shim's
  NodePort Service.
- The proof dials nodeIP:nodePort with the Route's host, demands
  HTTP 200 from `/rest/v2/server` naming the pinned version, and
  checks the TLS issuer is the service-ca signer — the passthrough
  certificate is the substrate's own work. TLS verification against
  the node address is skipped on purpose (the certificate names the
  Service); the issuer check is the proof.
- check-pins: three wired entries (release walk over
  infinispan-operator's plain X.Y.Z tags, the opm quay same-tag
  rule, the example's own crane pin) and one recorded exclusion (the
  bundle and rewrite-table digests — digest-only, re-derived and
  same-tag-verified by the regeneration).

### Testing / verification
- `go test ./examples/infinispan/... ./tools/pin-infinispan-catalog/
  ./tools/check-pins/` green: hermetic fixture-apiserver install
  scenarios, gate refusals, wait readers, TLS-endpoint proof cases,
  and the check-pins inventory/report/report-count pins (33 entries).
- Live run of the finished recipe recorded in
  /tmp/opencode/infinispan-example/live-run.log: create 16:23:55 →
  proof 16:30:2x (full-profile create ~4.5 m, OLM install ~35 s
  including the catalog pod, workload + proof ~1.5 m). The converging
  re-run re-proved the endpoint in ~75 s
  (live-run-converge.log). No integration CI leg — the Strimzi
  example's precedent (unit tests only; the live run is the
  evidence).
- The first live run caught a real model gap: the rollout wait held
  because OLM v0.46.0 appends two certificate volumes and mounts
  (apiservice-cert, webhook-cert, the Secret
  `<deployment>-service-cert`) to every deployment the CSV's webhook
  definitions name — AddDefaultCertVolumeAndVolumeMounts in OLM's
  install/certresources.go, read at the pin. The model now carries
  them, the validator exposes the cert-targeted deployment names, and
  the hermetic expectation is written independently as before.

### Decisions & trade-offs
- The workload lands in `default` because that is what the
  route-shim watches by default; the recipe never broadens the
  layer's scope and reads no kind-ocp config — the honest
  zero-configuration shape.
- Xsite is out of scope (single cluster, `--count` must be 1); the
  multi-cluster follow-up is recorded in the design record's open
  items.
