package workload

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
	"github.com/stackrox/kind-ocp/internal/kube"
)

// The gate tests sit over one fake apiserver and prove what only a
// request can prove: the path policy itself — which spec paths are
// refused, and the reason each refusal prints — is proven once, in
// memory, by the rendering tests' policy table (objects_test.go), and
// this fixture drives the real deploy for the properties a table
// cannot see. The fake does not model server-side apply — the
// preservation of foreign fields through a real apply is proven on
// the real cluster. No Docker.

// fakeAPIServer is an in-memory apiserver carrying the API surface the
// workload gate and deploy touch.
type fakeAPIServer struct {
	server *httptest.Server

	mu    sync.Mutex
	calls []string                  // "METHOD path" of every object request, in order
	reads map[string]map[string]any // object path → fixed GET body
}

func newFakeAPIServer(t *testing.T) *fakeAPIServer {
	t.Helper()
	api := &fakeAPIServer{reads: map[string]map[string]any{}}
	mux := http.NewServeMux()

	mux.HandleFunc("/api", func(w http.ResponseWriter, _ *http.Request) {
		api.write(w, `{"kind":"APIVersions","versions":["v1"],
		"serverAddressByClientCIDRs":[{"clientCIDR":"0.0.0.0/0","serverAddress":"127.0.0.1"}]}`)
	})
	mux.HandleFunc("/apis", func(w http.ResponseWriter, _ *http.Request) {
		api.write(w, `{"kind":"APIGroupList","apiVersion":"v1","groups":[
		{"name":"infinispan.org","versions":[{"groupVersion":"infinispan.org/v1","version":"v1"}],"preferredVersion":{"groupVersion":"infinispan.org/v1","version":"v1"}}]}`)
	})
	mux.HandleFunc("/api/v1", func(w http.ResponseWriter, _ *http.Request) {
		api.write(w, `{"kind":"APIResourceList","groupVersion":"v1","resources":[
		{"name":"pods","singularName":"pod","namespaced":true,"kind":"Pod","verbs":["get"]},
		{"name":"services","singularName":"service","namespaced":true,"kind":"Service","verbs":["get","patch"]}]}`)
	})
	mux.HandleFunc("/apis/infinispan.org/v1", func(w http.ResponseWriter, _ *http.Request) {
		api.write(w, `{"kind":"APIResourceList","groupVersion":"infinispan.org/v1","resources":[
		{"name":"infinispans","singularName":"infinispan","namespaced":true,"kind":"Infinispan","verbs":["get","patch"]}]}`)
	})
	mux.HandleFunc("/apis/", api.handleObject)
	mux.HandleFunc("/api/v1/", api.handleObject)

	api.server = httptest.NewServer(mux)
	t.Cleanup(api.server.Close)
	return api
}

// The keys the fixed reads and the recorded calls share.
func infinispanPath() string {
	return "/apis/infinispan.org/v1/namespaces/" + WorkloadNamespace + "/infinispans/" + ClusterName
}

// handleObject refuses every apply: the fake does not model
// server-side apply, and a deploy that passes the gate must stop at
// its first apply.
func (a *fakeAPIServer) handleObject(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSuffix(r.URL.Path, "/")

	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, r.Method+" "+strings.SplitN(r.URL.RequestURI(), "?", 2)[0])

	switch r.Method {
	case http.MethodGet:
		if fixed, ok := a.reads[key]; ok {
			a.write(w, rawJSON(fixed))
			return
		}
		a.notFound(w, key)
	case http.MethodPatch:
		http.Error(w, "the fake apiserver refuses applies", http.StatusMethodNotAllowed)
	default:
		http.Error(w, "method not handled: "+r.Method, http.StatusMethodNotAllowed)
	}
}

func (a *fakeAPIServer) respond(path string, obj map[string]any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reads[path] = obj
}

func (a *fakeAPIServer) notFound(w http.ResponseWriter, key string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = fmt.Fprintf(w, `{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404,"message":%q}`, key+" not found")
}

func (a *fakeAPIServer) write(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

func rawJSON(obj map[string]any) string {
	b, err := json.Marshal(obj)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func (a *fakeAPIServer) recordedCalls() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.calls...)
}

func (a *fakeAPIServer) appliedPaths() []string {
	var paths []string
	for _, call := range a.recordedCalls() {
		if method, path, found := strings.Cut(call, " "); found && method == http.MethodPatch {
			paths = append(paths, path)
		}
	}
	return paths
}

// liveInfinispan builds the fixed GET body of a live Infinispan CR:
// the converged spec the run renders, plus the extra fields the case
// stages.
func liveInfinispan(extra map[string]any) map[string]any {
	spec := map[string]any{
		"version":  infinispanpins.ServerVersion,
		"replicas": int64(1),
		"expose":   map[string]any{"type": "Route", "host": routeHost},
	}
	for key, value := range extra {
		spec[key] = value
	}
	return map[string]any{
		"kind":       "Infinispan",
		"apiVersion": infinispanAPIVersion,
		"metadata":   map[string]any{"name": ClusterName, "namespace": WorkloadNamespace},
		"spec":       spec,
	}
}

func openWorkloadClient(t *testing.T, api *fakeAPIServer) *kube.Client {
	t.Helper()
	cfg, err := kube.RESTConfig(writeWorkloadKubeconfig(t, api))
	if err != nil {
		t.Fatalf("loading the kubeconfig: %v", err)
	}
	client, err := kube.NewNoRedirectClientFromConfig(cfg)
	if err != nil {
		t.Fatalf("building Kubernetes clients: %v", err)
	}
	return client
}

func runGate(t *testing.T, api *fakeAPIServer) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), preflightTimeout)
	defer cancel()
	return refuseRetainedSpecFields(ctx, openWorkloadClient(t, api), Objects())
}

func writeWorkloadKubeconfig(t *testing.T, api *fakeAPIServer) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kubeconfig")
	content := fmt.Sprintf(`apiVersion: v1
kind: Config
clusters:
- name: fake
  cluster:
    server: %s
contexts:
- name: fake
  context:
    cluster: fake
    user: fake
current-context: fake
users:
- name: fake
  user: {}
`, api.server.URL)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestDeployReadsTheGateBeforeTheFirstApply pins the gate's ordering:
// on a fresh cluster the deploy reaches its first apply with the
// gate's read recorded before it.
func TestDeployReadsTheGateBeforeTheFirstApply(t *testing.T) {
	api := newFakeAPIServer(t)
	err := runDeploy(t, api)
	if err == nil || !strings.Contains(err.Error(), "applying the Infinispan cluster") {
		t.Fatalf("the deploy must stop at its apply against the fake apiserver: %v", err)
	}
	calls := api.recordedCalls()
	read := -1
	firstPatch := -1
	for i, call := range calls {
		if call == "GET "+infinispanPath() && read < 0 {
			read = i
		}
		if strings.HasPrefix(call, "PATCH ") && firstPatch < 0 {
			firstPatch = i
		}
	}
	if read < 0 {
		t.Fatalf("the gate never read the live Infinispan (calls = %v)", calls)
	}
	if firstPatch < 0 || read > firstPatch {
		t.Errorf("the gate's read (call %d) did not precede the first apply (call %d): %v", read, firstPatch, calls)
	}
}

// TestGateRefusesARetainedImageOverride pins the adoption gate: a
// live Infinispan CR carrying spec.image — the one image override the
// CRD carries, which takes precedence over the pinned operand map —
// is refused before any apply, naming the object, the field, and the
// remedy, never the override's contents.
func TestGateRefusesARetainedImageOverride(t *testing.T) {
	const override = "quay.io/qa/benign-override@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for _, tc := range []struct {
		name string
		spec map[string]any
	}{
		{
			name: "a filled image override",
			spec: map[string]any{"image": override},
		},
		{
			name: "an empty image stanza — the presence is the field",
			spec: map[string]any{"image": ""},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeAPIServer(t)
			api.respond(infinispanPath(), liveInfinispan(tc.spec))
			err := runDeploy(t, api)
			if err == nil {
				t.Fatal("the deploy accepted a retained image override: unexpected success")
			}
			for _, want := range []string{
				"Infinispan",
				WorkloadNamespace + "/" + ClusterName,
				"spec.image",
				"remove it in place",
			} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the refusal does not name %q: %v", want, err)
				}
			}
			if strings.Contains(err.Error(), override) {
				t.Errorf("the refusal echoes the override's contents (%q) — a value on a live object is another manager's, never this run's to report: %v", override, err)
			}
			if applied := api.appliedPaths(); len(applied) != 0 {
				t.Errorf("a refused gate still applied objects: %v", applied)
			}
		})
	}
}

// TestGateAcceptsConvergedAndBenignForeignFields pins the gate's pass
// side: the converged spec the run renders passes, and so do benign
// foreign fields this run does not render — an independently managed
// storage class name or an annotation stanza is another manager's
// content the apply preserves.
func TestGateAcceptsConvergedAndBenignForeignFields(t *testing.T) {
	api := newFakeAPIServer(t)
	api.respond(infinispanPath(), liveInfinispan(map[string]any{
		"container": map[string]any{
			"memory": "1Gi",
			"cpu":    "500m",
			"storage": map[string]any{
				"storageClassName": "someone-elses-storage-class",
			},
		},
	}))
	if err := runGate(t, api); err != nil {
		t.Fatalf("the converged cluster with benign foreign fields was refused: %v", err)
	}
	if applied := api.appliedPaths(); len(applied) != 0 {
		t.Errorf("the gate applied %v — a gate read must apply nothing at all", applied)
	}
}

func runDeploy(t *testing.T, api *fakeAPIServer) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), preflightTimeout)
	defer cancel()
	_, err := Deploy(ctx, Options{KubeconfigPath: writeWorkloadKubeconfig(t, api)})
	return err
}
