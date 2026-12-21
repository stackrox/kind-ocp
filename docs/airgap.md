# Air-gapped quickstart

Create a full-profile cluster from a machine with no public egress:
mirror every image a create pulls, stage the two manifest inputs once
on a connected machine, and spell every override in one config file.
The pinned public sources stay the defaults — an unset key keeps the
connected behavior — and a mirror serves the compiled digest or the
create fails naming the reference
([the override rule](reference.md#configuration)).

## What a create pulls

The mirror must be reachable and trusted by both the host Docker
daemon and the kind nodes. The node-side pulls go through each node's
own containerd with no credentials — `crictl` pre-pulls and the
kubelet's rollout pulls alike — so a host-level `docker login` alone
is not enough.

Everything a full-profile create pulls, with the config key that
points it at your mirror. Copy each row by digest into your registry
(any digest-preserving copy tool; `crane copy` retains the digest, and
the pinned digests name manifest lists where they exist — copy the
list, not one platform):

```sh
crane copy quay.io/operator-framework/olm@sha256:4404599eb7b7736bdbd0f36260a60599f32acb6edeaf7d0c54bb10b36619e5fe \
  registry.example.com/kind-ocp/olm@sha256:4404599eb7b7736bdbd0f36260a60599f32acb6edeaf7d0c54bb10b36619e5fe
```

| What | Config key | Pulled by | Pinned reference |
|---|---|---|---|
| kind node image | `kindNodeImage` | the host daemon | `kindest/node:v1.36.4@sha256:099e049362a1526b2db71494e1947aae99bd16290d7c895f2b7ea312e3cbfaed` |
| Go builder — the only network input of the three locally built images (route-shim controller, scc-admission webhook, monitoring exporter) | `route-shim.builderImage`, `scc-admission.builderImage`, `monitoring.builderImage` | the host daemon | `docker.io/library/golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280` |
| OLM operator — the release's three deployments (olm-operator, catalog-operator, packageserver) share one image | `olm.operatorImage` | the cluster nodes | `quay.io/operator-framework/olm@sha256:4404599eb7b7736bdbd0f36260a60599f32acb6edeaf7d0c54bb10b36619e5fe` |
| OLM configmap registry — pulled only by ConfigMap-based CatalogSources; the default flow never pulls it | `olm.configmapRegistryImage` | the cluster nodes | `quay.io/operator-framework/configmap-operator-registry:v1.73.0@sha256:c59709eaadcb33651b7753399532cc636788394023383b54dffc166631627f54` |
| machine-config operator — operator, controller, daemon, and server share one image | `machine-config.images.operator` | the cluster nodes | `quay.io/okd/scos-content@sha256:8726f93de442a4676fb66222c0e47c91ccefdb26be758005510285901ad44626` |
| kube-rbac-proxy — sidecar on the controller and daemon pods and every rendered node MachineConfig | `machine-config.images.kubeRbacProxy` | the cluster nodes | `quay.io/brancz/kube-rbac-proxy@sha256:bb7c6fbfbb00cc2892e97fd102b8f01eb19eef09ce216385a7cf68ea7a9e7fac` |
| service-ca operator — operator and operand share one image | `service-ca.images.operator` | the cluster nodes | `quay.io/okd/scos-content@sha256:e830d67b8e4aaf7192384552afda182f0d427ff124aa956903929146edb2e0e8` |
| opm — the monitoring layer's catalog server | `monitoring.images.catalogServer` | the cluster nodes | `quay.io/operator-framework/opm:v1.73.0@sha256:e5a6220603fb4504d58c6e3e488386b817e3695c906a62ee0370b5faedc3799a` |
| Prometheus | `monitoring.images.prometheus` | the cluster nodes | `quay.io/prometheus/prometheus@sha256:b440bc0e8aa5bab44a782952c09516b6a50f9d7b2325c1ffafac7bc833298e2e` |
| prometheus-operator | `monitoring.images.operator` | the cluster nodes | `quay.io/prometheus-operator/prometheus-operator@sha256:5ce078d4cd5d0b39bbb2d323a7902eb05680276e25a041115db9128f61b451c8` |
| config-reloader — injected into every Prometheus pod | `monitoring.images.reloader` | the cluster nodes | `quay.io/prometheus-operator/prometheus-config-reloader@sha256:e20576b76ffd85d2a28d62809092f47b339737320e80646ec6d0e7ac0f4c8e43` |

The values are the pins compiled into this checkout; a released binary
carries its tag's pins. Mirror the table's exact digests: the
mirror-rule keys (`olm.operatorImage`, `monitoring.images.*`,
`monitoring.builderImage`, `route-shim.builderImage`) refuse a changed
digest at plan time, and machine-config additionally refuses a
different operator build at rollout. A create pulls exactly this
table. Installing operators from a catalog afterward pulls that
catalog's image plus the release's bundle-unpack images, which the
applied olm.yaml references publicly and no key in this file repoints
— serving those locally takes registry routing this tool does not
configure.

## Stage the manifest inputs (once, on a connected machine)

The olm layer's two release manifests — fetch once and check the
digests (create verifies both files again at its digest preflight and
refuses a mismatch naming the file and the digest it wanted, so a
kind-ocp release that bumps the OLM version fails loudly with the new
values to fetch, never silently). The fetch follows only the redirect
host create itself allows — release-assets.githubusercontent.com, the
runtime fetcher's reviewed set — into a fresh private directory;
`curl -q` keeps a local `~/.curlrc` from following the redirect
before the host check. The digest check below is the content boundary:

```sh
(
  set -e
  set +x
  mkdir -m 700 ~/airgap   # fails if it exists
  rel=https://github.com/operator-framework/operator-lifecycle-manager/releases/download/v0.46.0
  for f in crds.yaml olm.yaml; do
    url=$(curl -q -fsS -o /dev/null -w '%{redirect_url}' "$rel/$f" 2>/dev/null) || url=""
    case "$url" in
      https://release-assets.githubusercontent.com/*) ;;
      *)
        echo "refusing $f: the release redirect is not the reviewed host" >&2
        exit 1 ;;
    esac
    code=$(curl -q -fsS --globoff -o ~/airgap/$f -w '%{http_code}' "$url" 2>/dev/null) || code=""
    case "$code" in
      200) ;;
      *)
        echo "refusing $f: the reviewed host did not answer the asset" >&2
        exit 1 ;;
    esac
  done
  sha256sum ~/airgap/crds.yaml ~/airgap/olm.yaml
)
# crds.yaml must digest to 2ecd51a33dfa00a5abcae7bf47bcc4eea6c6d6b4212bb36d6b887aa6ef6d63c5
# olm.yaml must digest to 3a6cd5caea67bedc11464ad443fa0826d3777d7f1b4f2dfa00766a739f2ab44c
```

The 33 OpenShift CRDs have no release URL to curl: the layer fetches
them from the `openshift/api` commit go.mod pins and caches them at
`<state-root>/<prefix>/cache`, in exactly the names and bytes the
`manifestsDir` setting reads. Run one create on the connected machine
with an unused prefix — `kind-ocp create --prefix
kind-ocp-airgap-staging`, and `kind-ocp delete --prefix
kind-ocp-airgap-staging` once the copy is done (the default full
profile populates the cache), then copy the cache directory:

```sh
state="${XDG_STATE_HOME:-$HOME/.local/state}/kind-ocp"
ls "$state/kind-ocp-airgap-staging/cache/openshift-api-crds"   # one directory, named by the pinned commit
cp -a "$state/kind-ocp-airgap-staging/cache/openshift-api-crds/<commit>" ~/airgap/openshift-api-crds
```

`cp -a` keeps the files private (0600) and yours. The reader refuses a
symlinked, shared, or foreign entry, and every file is digest-verified
exactly like a download — never re-fetched.

## The config file

Pick a prefix no other kind-ocp work on this machine uses — `delete`
sweeps the whole prefix (the Clean up section below names the scope),
so the default `kind-ocp` would sweep clusters from other runs. Every
image value below is its table row's reference with your registry's
host and repository — keep the digest. Paths must be absolute on the
air-gapped host:

```yaml
prefix: kind-ocp-airgap
count: 1
profile: full
kindNodeImage: registry.example.com/kind-ocp/kindest-node:v1.36.4@sha256:<digest from the table>
layers:
  olm:
    crdManifestsFile: /home/you/airgap/crds.yaml
    olmManifestsFile: /home/you/airgap/olm.yaml
    operatorImage: registry.example.com/kind-ocp/olm@sha256:<digest from the table>
    configmapRegistryImage: registry.example.com/kind-ocp/configmap-operator-registry:v1.73.0@sha256:<digest from the table>
  openshift-api-crds:
    manifestsDir: /home/you/airgap/openshift-api-crds
  scc-admission:
    builderImage: registry.example.com/kind-ocp/golang:1.27.4-alpine@sha256:<digest from the table>
  machine-config:
    images:
      operator: registry.example.com/kind-ocp/scos-content@sha256:<digest from the table>
      kubeRbacProxy: registry.example.com/kind-ocp/kube-rbac-proxy@sha256:<digest from the table>
  service-ca:
    images:
      operator: registry.example.com/kind-ocp/scos-content@sha256:<digest from the table>
  monitoring:
    images:
      catalogServer: registry.example.com/kind-ocp/opm:v1.73.0@sha256:<digest from the table>
      prometheus: registry.example.com/kind-ocp/prometheus@sha256:<digest from the table>
      operator: registry.example.com/kind-ocp/prometheus-operator@sha256:<digest from the table>
      reloader: registry.example.com/kind-ocp/prometheus-config-reloader@sha256:<digest from the table>
    builderImage: registry.example.com/kind-ocp/golang:1.27.4-alpine@sha256:<digest from the table>
  route-shim:
    builderImage: registry.example.com/kind-ocp/golang:1.27.4-alpine@sha256:<digest from the table>
```

## Create and verify

```sh
kind-ocp create --config ~/airgap/config.yaml
kind-ocp verify --config ~/airgap/config.yaml
```

`verify` must run with the same configuration
([why](reference.md#configuration)). create's digest preflight probes
only the reviewed public registries (reference.md names them), so it
never reads your mirror — with every reference overridden, the
preflight makes no public request, and a mirror that cannot serve a
digest fails the rollout naming the reference.

## Clean up (optional)

```sh
kind-ocp delete --config ~/airgap/config.yaml
```

`delete` removes every cluster named `<prefix>-<n>` — including
leftovers from a run with a larger `count` — and clears the prefix's
state directory. Clusters under other prefixes are never touched.
