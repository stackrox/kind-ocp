# Infinispan operator starter — design record

History: docs/agent-worklog/infinispan-operator-starter.md.

## Design

### The spike that gated the recipe

- The risky assumption was verified live before any recipe code: on a
  full-profile kind-ocp cluster the Infinispan operator v2.5.20
  selects the Route implementation of `expose.type: Route` (its
  `exposeGVK` checks the served Route API), the real service-ca signs
  the server certificate (the operator's webhook detects the
  `servicecas.operator.openshift.io` CRD and defaults
  `spec.security.endpointEncryption` to the
  `service.beta.openshift.io` serving certs), and the route-shim
  admits the created Route and programs its NodePort. End to end,
  `https://<nodeIP>:<nodePort>` answered `/rest/v2/server` with the
  pinned server banner, over a certificate issued by
  `openshift-service-serving-signer`.
- One required adaptation surfaced: the operator's pinned 2018-era
  `github.com/openshift/api` serializes a hostless Route with
  `host: ""`, which the real Route CRD's pattern refuses. The recipe
  sets `spec.expose.host`; on this substrate the shim's NodePort
  reachability ignores the Host header, so the host's DNS not
  resolving is irrelevant.

### The bundle source and its pins

- The bundle source is the OperatorHub community feed: the infinispan
  package's stable channel head, `quay.io/operatorhubio/infinispan`
  v2.5.20 `@sha256:a3c74831…`, recorded in `infinispanpins` as the
  digest the operatorhub.io catalog itself records.
- The bundle image is single-platform (linux/amd64) on purpose: it is
  a content source the regeneration tool reads, never executed on
  any cluster, and hash-verified against the pin before pulling.
  Everything that must run everywhere — the operator image, the
  pinned server image, and the catalog server image — is a manifest
  list with linux/amd64 and linux/arm64.
- Unlike the Strimzi bundle, whose CSV pins every image by digest,
  the Infinispan CSV ships floating tags: the operator image, its
  containerImage annotation, and the `INFINISPAN_OPERAND_VERSIONS`
  map of upstream-version → server image. The committed catalog
  therefore closes to digests what runs on this example's clusters —
  the operator slot and the server entry the pinned ServerVersion
  selects — through the same rewrite-table discipline the monitoring
  layer uses (same-tag drift is a refusal at regeneration, not a
  silent rewrite). The map's other ~60 entries are inert content:
  the recipe's CR pins `spec.version`, so no other entry is ever
  pulled, and rewriting them would pin digests this example neither
  runs nor re-verifies.
- One shared CSV validator (`ValidateManifests`,
  examples/infinispan/catalog) serves the assembly and the
  regeneration tool, so committed content, tool output, and the pin
  table cannot drift apart. Its standing rules: the version must
  agree with the pins; exactly the one operator deployment the
  pinned bundle carries (no init containers, the one manager
  container, the image's own entrypoint, the pinned arguments
  `operator --leader-elect`); the operator slot carries exactly the
  operator pin's digest (a role swap is a refusal); the operand map
  parses as the operator's JSON array and maps ServerVersion to
  exactly the server pin's digest; relatedImages, if the bundle ever
  grows them, must be digest literals.
- The CSV's `customresourcedefinitions.owned` entries name each CRD
  by its plural resource (`backups.infinispan.org`), not by group:
  the `olm.gvk` properties derive the group by cutting the first
  label off the name — a shape difference from the Strimzi CSV the
  assembly models.
- The assembled catalog (~216 KB) fits one ConfigMap with headroom;
  the size is pinned by test with a 64 KiB margin — a bundle bump
  approaching the 1 MiB cap fails the bump, not a run on a cluster.

### The OLM install

- The Strimzi example's install, carried over whole: the catalog
  server (immutable ConfigMap + opm pod bound to the stream's
  SHA-256), the three pre-apply gates (retained CatalogSource image,
  catalog binding, surviving-install read, retained Subscription
  config), the resolution wait tied to the committed CSV's name, and
  the rollout wait proving the operator Deployment's runtime inputs
  against the CSV's declaration. The deltas: the operator namespace
  is `infinispan`, the catalog's package is `infinispan` on channel
  `stable`, and the OperatorGroup carries no target namespaces —
  AllNamespaces mode — because the workload lands in `default`, the
  namespace the route-shim watches, and an OwnNamespace operator
  could not see it.
- The served-input deltas the rollout wait models for this bundle:
  OLM's `OPERATOR_CONDITION_NAME` env append and the omitted fieldRef
  apiVersion defaulting. The committed CSV declares no volumes, no
  envFrom, no mounts — a future bundle that grows them fails the
  wait closed until the defaulting set is extended.

### The workload layer

- The Infinispan CR renders as a pure function: name `example`,
  namespace `default`, `spec.version` pinned to the server pin,
  one replica, `spec.expose.type: Route` with the host, DataGrid
  service with `ephemeralStorage: true`, and kind-scale container
  requests. Everything the operator's admission webhook defaults —
  the serving-cert encryption, probes, anti-affinity, the
  config-listener — is the operator's own content, driven by the
  substrate's real APIs (the `servicecas` CRD, the Route CRD).
- The wait reads four objects: the Infinispan CR (WellFormed
  condition; the CR carries no `observedGeneration`, so the
  condition is the operator's progress report and the pods beside it
  are the live state), the ready pods the CR's own `status.podStatus`
  names — each Ready and running the pinned server image's exact
  digest, the live pin verification — the operator's Route (TLS
  passthrough onto the cluster's Service, the shim's Admitted
  ingress on the rendered host), and the shim's NodePort Service
  (`<route>-route-shim`, its allocated nodePort).
- The adoption gate refuses one path: a live Infinispan CR carrying
  `spec.image`, the one image override the CRD carries, which takes
  precedence over the operand map's pinned entry. Benign foreign
  fields are preserved untouched, the strimzi gate's pass-side
  discipline.

### The readiness gate

- The proof dials `https://<nodeIP>:<nodePort>` — the shim's
  documented reachability for an admitted Route — with the Route's
  host as the HTTP Host header, and demands three things of one
  response: HTTP 200 from `/rest/v2/server`, the server banner
  naming the pinned server version, and the TLS certificate's issuer
  carrying the `openshift-service-serving-signer` prefix — the
  service-ca operator's signer, reached through the Route's TLS
  passthrough. TLS verification against the node address is skipped
  on purpose: the certificate names the Service, not the node; the
  issuer check is the proof. Redirects are refused, every request is
  bounded, and the whole gate is bounded by a fixed budget.
- Hermetic proof tests serve the fixture endpoint over TLS with
  self-signed certificates whose issuer CN the case chooses, and pin
  every demand and refusal.

### The pins inventory

- Four inventory entries, three wired checkers and one recorded
  exclusion, every pin read from `infinispanpins`. The Infinispan
  release walk reuses the plain-`X.Y.Z` listing walk (Infinispan
  tags like Strimzi). The catalog server image check is the quay
  same-tag rule. The crane pin carries its own entry (the example's
  copy bumps independently of the CO proof's and the Strimzi
  example's). The bundle and rewrite-table digests are the recorded
  exclusion: digest-only references whose floating forms the
  regeneration re-resolves and compares.
- The weekly report's summary, the wired-checker set, and the
  enforcing-file assertions in tools/check-pins's tests all carry
  the four entries.

## Open items

- Cross-site (Xsite): two clusters with the operator's cross-site
  configuration — the follow-up this example deliberately leaves
  out; the multi-cluster shape the Strimzi example already carries.
- The crane pin carries GO-2026-6865 with no reachable path in this
  use (gzip-only reads) — the same advisory the other two crane pins
  carry.
