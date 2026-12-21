package main

// The loop's tests: the real reconcile path driven against a fake
// apiserver over HTTP — the same wire shape the in-cluster client
// speaks.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAPI records every request, so the tests can assert not just
// state but the writes that did (or did not) happen.
type fakeAPI struct {
	mu       sync.Mutex
	objects  map[string]map[string]any // object path → object
	calls    []string                  // "METHOD path" of every request, in order
	nextPort int64
	// serviceDeletePrecondition, when set, is checked on every Service
	// delete: a body whose preconditions.uid disagrees with the stored
	// uid is refused, the way the real apiserver refuses.
	checkDeletePreconditions bool
	// onDeleteSwap, when set, runs before a Service delete is
	// processed: the seam the name-reuse race uses to replace the
	// stored object between the controller's read and its delete.
	onDeleteSwap func(path string)
	// failDomainReads makes every IngressController read answer 403 —
	// the shape a deleted domain-read Role produces live, with the
	// watched-namespace permissions still working.
	failDomainReads bool
	// conflictStatusPuts, when positive, makes that many Route status
	// PUTs answer 409 — the shape a Route edited under the
	// controller's read produces — without applying the write.
	conflictStatusPuts int
}

func newFakeAPI(t *testing.T) (*fakeAPI, *apiClient) {
	t.Helper()
	api := &fakeAPI{objects: map[string]map[string]any{}, nextPort: 31000}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		api.serve(w, r)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return api, newClient(server.URL, "test-token", nil, 5*time.Second)
}

func (a *fakeAPI) serve(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	path := strings.SplitN(r.URL.RequestURI(), "?", 2)[0]
	a.calls = append(a.calls, r.Method+" "+path)
	var body map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/apis/route.openshift.io/v1/namespaces/") && strings.HasSuffix(path, "/routes"):
		a.listRoutes(w, path)
	case r.Method == http.MethodPut && strings.Contains(path, "/routes/") && strings.HasSuffix(path, "/status"):
		a.putRouteStatus(w, path, body)
	case r.Method == http.MethodGet && path == ingressControllerPath:
		if a.failDomainReads {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"kind":"Status","message":"forbidden: the domain-read Role is gone"}`))
			return
		}
		obj, ok := a.objects[path]
		if !ok {
			a.notFound(w, path)
			return
		}
		a.write(w, obj)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/namespaces/") && strings.HasSuffix(path, "/services"):
		a.notFound(w, path) // the shim never lists Services
	case strings.HasPrefix(path, "/api/v1/namespaces/") && strings.Contains(path, "/services/"):
		a.serveService(w, r, path, body)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/services"):
		a.createService(w, path, body)
	case strings.HasPrefix(path, "/apis/operator.openshift.io/"):
		a.notFound(w, path)
	default:
		a.notFound(w, path)
	}
}

func (a *fakeAPI) listRoutes(w http.ResponseWriter, path string) {
	ns := path[strings.Index(path, "namespaces/")+len("namespaces/"):]
	ns = ns[:strings.Index(ns, "/")]
	var items []any
	for _, obj := range a.objects {
		if meta, _ := obj["metadata"].(map[string]any); meta != nil {
			if n, _ := meta["namespace"].(string); n == ns && obj["kind"] == "Route" {
				items = append(items, obj)
			}
		}
	}
	if items == nil {
		items = []any{}
	}
	a.write(w, map[string]any{"kind": "RouteList", "apiVersion": "route.openshift.io/v1", "items": items})
}

func (a *fakeAPI) putRouteStatus(w http.ResponseWriter, path string, body map[string]any) {
	base := strings.TrimSuffix(path, "/status")
	stored, ok := a.objects[base]
	if !ok {
		a.notFound(w, base)
		return
	}
	if a.conflictStatusPuts > 0 {
		a.conflictStatusPuts--
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"kind":"Status","message":"the object has been modified; please apply your changes to the latest version and try again"}`))
		return
	}
	stored["status"] = body["status"]
	stored["metadata"].(map[string]any)["resourceVersion"] = fmt.Sprintf("%d", len(a.calls))
	a.write(w, stored)
}

func (a *fakeAPI) serveService(w http.ResponseWriter, r *http.Request, path string, body map[string]any) {
	switch r.Method {
	case http.MethodGet:
		obj, ok := a.objects[path]
		if !ok {
			a.notFound(w, path)
			return
		}
		a.write(w, obj)
	case http.MethodPut:
		a.objects[path] = body
		a.write(w, body)
	case http.MethodDelete:
		if a.onDeleteSwap != nil {
			a.onDeleteSwap(path)
		}
		obj, ok := a.objects[path]
		if !ok {
			a.notFound(w, path)
			return
		}
		if a.checkDeletePreconditions {
			pre, _ := body["preconditions"].(map[string]any)
			wantUID, _ := pre["uid"].(string)
			storedUID, _ := obj["metadata"].(map[string]any)["uid"].(string)
			if wantUID == "" || wantUID != storedUID {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"kind":"Status","message":"precondition failed: uid does not match"}`))
				return
			}
			// The resourceVersion precondition, when the delete carries
			// one, is the version the caller inspected: a rewrite under
			// the read fails here rather than letting stale knowledge
			// delete.
			wantRV, _ := pre["resourceVersion"].(string)
			if wantRV != "" {
				storedRV, _ := obj["metadata"].(map[string]any)["resourceVersion"].(string)
				if wantRV != storedRV {
					w.WriteHeader(http.StatusConflict)
					_, _ = w.Write([]byte(`{"kind":"Status","message":"precondition failed: resourceVersion does not match"}`))
					return
				}
			}
		}
		delete(a.objects, path)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"kind":"Status","status":"Success"}`))
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (a *fakeAPI) createService(w http.ResponseWriter, collectionPath string, body map[string]any) {
	name, _ := body["metadata"].(map[string]any)["name"].(string)
	path := collectionPath + "/" + name
	if _, exists := a.objects[path]; exists {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"kind":"Status","message":"already exists"}`))
		return
	}
	meta, _ := body["metadata"].(map[string]any)
	meta["uid"] = fmt.Sprintf("svc-uid-%d", a.nextPort)
	meta["resourceVersion"] = "1"
	meta["creationTimestamp"] = nil
	// The apiserver's allocation: a NodePort Service's port gains a
	// nodePort, and a cluster IP.
	spec, _ := body["spec"].(map[string]any)
	if spec["type"] == "NodePort" {
		if ports, ok := spec["ports"].([]any); ok && len(ports) > 0 {
			if p, ok := ports[0].(map[string]any); ok {
				if _, has := p["nodePort"]; !has {
					p["nodePort"] = a.nextPort
				}
			}
		}
		spec["clusterIP"] = fmt.Sprintf("10.96.0.%d", a.nextPort%250+1)
	}
	a.nextPort++
	a.objects[path] = body
	w.WriteHeader(http.StatusCreated)
	a.write(w, body)
}

func (a *fakeAPI) notFound(w http.ResponseWriter, path string) {
	w.WriteHeader(http.StatusNotFound)
	_, _ = fmt.Fprintf(w, `{"kind":"Status","message":"%s not found"}`, path)
}

func (a *fakeAPI) write(w http.ResponseWriter, obj any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(obj)
}

func (a *fakeAPI) seedRoute(r route) {
	body, _ := json.Marshal(r)
	var obj map[string]any
	_ = json.Unmarshal(body, &obj)
	obj["kind"] = "Route"
	obj["apiVersion"] = routeAPIVersion
	a.objects[fmt.Sprintf("/apis/route.openshift.io/v1/namespaces/%s/routes/%s", r.Metadata.Namespace, r.Metadata.Name)] = obj
}

const testNamespace = "stackrox"

func (a *fakeAPI) routeStatus() route {
	a.mu.Lock()
	obj := a.objects[fmt.Sprintf("/apis/route.openshift.io/v1/namespaces/%s/routes/central", testNamespace)]
	a.mu.Unlock()
	body, _ := json.Marshal(obj)
	var r route
	_ = json.Unmarshal(body, &r)
	return r
}

func (a *fakeAPI) service() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.objects[fmt.Sprintf(servicePath, testNamespace, "central-route-shim")]
}

func (a *fakeAPI) seedService(obj map[string]any) {
	name, _ := obj["metadata"].(map[string]any)["name"].(string)
	a.objects[fmt.Sprintf(servicePath, testNamespace, name)] = obj
}

func (a *fakeAPI) removeService(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.objects, fmt.Sprintf(servicePath, testNamespace, name))
}

func (a *fakeAPI) seedIngressController(domain string) {
	if domain == "" {
		delete(a.objects, ingressControllerPath)
		return
	}
	a.objects[ingressControllerPath] = map[string]any{
		"apiVersion": "operator.openshift.io/v1",
		"kind":       "IngressController",
		"metadata":   map[string]any{"name": "default", "namespace": "openshift-ingress-operator"},
		"spec":       map[string]any{"domain": domain},
	}
}

func (a *fakeAPI) callsSince(marker int) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.calls[marker:]...)
}

func (a *fakeAPI) callCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.calls)
}

func targetServiceJSON() map[string]any {
	return map[string]any{
		"apiVersion": "v1",
		"kind":       "Service",
		"metadata":   map[string]any{"name": "web", "namespace": "stackrox", "uid": "target-svc-uid"},
		"spec": map[string]any{
			"selector": map[string]any{"app": "web"},
			"ports":    []any{map[string]any{"name": "http", "port": 80, "targetPort": "webhttp"}},
		},
	}
}

// runPass drives one pass the way runLoop does, without the timed
// loop, keeping each test's assertions synchronous.
func runPass(ctx context.Context, s *shim) error {
	routes, err := s.listRoutes(ctx, testNamespace)
	if err != nil {
		return err
	}
	for _, r := range routes {
		if err := s.reconcileRoute(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func newTestShim(client *apiClient) *shim {
	return &shim{client: client}
}

func TestLoopCreatesAndConverges(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.kind-platform.example.com")
	api.seedService(targetServiceJSON())
	r := testRoute("central", func(r *route) {
		r.Spec.Port.TargetPort = intOrString{IsString: true, Str: "http"}
	})
	api.seedRoute(r)
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	owned := api.service()
	if owned == nil {
		t.Fatal("the owned NodePort Service was not created")
	}
	spec := owned["spec"].(map[string]any)
	if spec["type"] != "NodePort" {
		t.Errorf("type = %v, want NodePort", spec["type"])
	}
	if sel := spec["selector"].(map[string]any); sel["app"] != "web" {
		t.Errorf("selector = %v, want the target Service's", sel)
	}
	ports := spec["ports"].([]any)
	port := ports[0].(map[string]any)
	if port["port"].(float64) != 80 || port["targetPort"] != "webhttp" {
		t.Errorf("port = %v, want the resolved backend", port)
	}
	if port["protocol"] != "TCP" {
		t.Errorf("protocol = %v, want TCP: the shim forwards one transport", port["protocol"])
	}
	if np, ok := asInt64(port["nodePort"]); !ok || np < 30000 {
		t.Errorf("nodePort = %v, want an allocated one", port["nodePort"])
	}
	refs := owned["metadata"].(map[string]any)["ownerReferences"].([]any)
	ref := refs[0].(map[string]any)
	if ref["uid"] != r.Metadata.UID {
		t.Errorf("ownerReference uid = %v, want the Route's", ref["uid"])
	}

	status := api.routeStatus()
	if len(status.Status.Ingress) != 1 {
		t.Fatalf("status.ingress = %+v, want one entry", status.Status.Ingress)
	}
	ing := status.Status.Ingress[0]
	if ing.Host != "central-stackrox.apps.kind-platform.example.com" {
		t.Errorf("host = %q, want the domain-derived host", ing.Host)
	}
	if ing.RouterName != "default" || ing.WildcardPolicy != "None" {
		t.Errorf("ingress = %+v, want the router name and wildcard policy", ing)
	}
	cond := ing.Conditions[0]
	if cond.Type != "Admitted" || cond.Status != "True" {
		t.Errorf("condition = %+v, want Admitted/True", cond)
	}

	found := false
	for _, call := range api.callsSince(0) {
		if call == "PUT /apis/route.openshift.io/v1/namespaces/stackrox/routes/central/status" {
			found = true
		}
	}
	if !found {
		t.Error("the status was not written through the status subresource")
	}

	marker := api.callCount()
	for i := 0; i < 3; i++ {
		if err := runPass(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	for _, call := range api.callsSince(marker) {
		if strings.HasPrefix(call, "POST") || strings.HasPrefix(call, "PUT") || strings.HasPrefix(call, "DELETE") {
			t.Errorf("a settled Route produced the write %q; only reads should happen", call)
		}
	}
}

func TestLoopNoDomainRefusalRemovesTheOwnedNodePort(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.kind-platform.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", nil))
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created while the domain existed")
	}

	// The domain source goes away (a custom profile without
	// platform-objects).
	api.seedIngressController("")
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() != nil {
		t.Fatal("the no-domain refusal left the owned NodePort Service in place")
	}
	status := api.routeStatus()
	cond := status.Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonNoDomainSource {
		t.Fatalf("condition = %+v, want Admitted/False naming the missing domain source", cond)
	}
	if !strings.Contains(cond.Message, "IngressController") {
		t.Errorf("message %q does not name the domain source", cond.Message)
	}
}

func TestLoopForeignServiceCollisionIsNeverTouched(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) { r.Spec.Host = "central.example.com" }))
	foreign := map[string]any{
		"apiVersion": "v1",
		"kind":       "Service",
		"metadata":   map[string]any{"name": "central-route-shim", "namespace": "stackrox", "uid": "foreign-uid"},
		"spec":       map[string]any{"type": "ClusterIP", "selector": map[string]any{"someone": "elses"}},
	}
	api.seedService(foreign)
	before, _ := json.Marshal(foreign)
	s := newTestShim(client)

	if err := runPass(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(api.service())
	if string(before) != string(after) {
		t.Fatalf("the foreign Service under the derived name was modified:\n before %s\n after  %s", before, after)
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonCollision {
		t.Fatalf("condition = %+v, want the collision refusal", cond)
	}
}

func TestLoopStaleOwnedServiceWaitsForGC(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) { r.Spec.Host = "central.example.com" }))
	stale := map[string]any{
		"apiVersion": "v1",
		"kind":       "Service",
		"metadata": map[string]any{
			"name": "central-route-shim", "namespace": "stackrox", "uid": "stale-svc-uid",
			"ownerReferences": []any{map[string]any{
				"apiVersion": routeAPIVersion, "kind": routeKind, "uid": "an-earlier-route-uid",
			}},
		},
		"spec": map[string]any{"type": "NodePort", "selector": map[string]any{"app": "web"},
			"ports": []any{map[string]any{"port": 80, "targetPort": "webhttp", "nodePort": 30111}}},
	}
	api.seedService(stale)
	s := newTestShim(client)

	if err := runPass(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("the stale-owned Service was deleted; the garbage collector owns its removal")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonStaleOwned {
		t.Fatalf("condition = %+v, want the stale-owned refusal", cond)
	}
}

func TestLoopEdgeRefusalRemovesTheOwnedNodePort(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) { r.Spec.Host = "central.example.com" }))
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created")
	}

	edge := testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.TLS = &struct {
			Termination string `json:"termination"`
		}{Termination: "edge"}
	})
	edge.Status = api.routeStatus().Status
	api.seedRoute(edge)
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() != nil {
		t.Fatal("the edge refusal left the owned NodePort Service in place")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonUnsupportedTLS {
		t.Fatalf("condition = %+v, want the edge refusal", cond)
	}
}

// spec.to.name is the one Route field the CRD leaves unvalidated beyond
// nonempty, and the backend lookup interpolates it into the request
// path — the reconcile refuses the name before the GET, so no request
// carries it and no other path is ever addressed through it.
func TestLoopMalformedBackendNameNeverReachesTheWire(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.To.Name = "../../secrets/kube-system"
	}))
	s := newTestShim(client)

	if err := runPass(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	for _, call := range api.callsSince(0) {
		if strings.Contains(call, "secrets") || strings.Contains(call, "../") {
			t.Errorf("the malformed backend name reached the wire: %q", call)
		}
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonBackendShape {
		t.Fatalf("condition = %+v, want Admitted/False with the backend-shape refusal", cond)
	}
}

// The Route API's contract sends no traffic to a zero-weight backend,
// so nothing may be created for it.
func TestLoopZeroWeightRouteIsNeverAdmitted(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.To.Weight = int64Ptr(0)
	}))
	s := newTestShim(client)

	if err := runPass(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if api.service() != nil {
		t.Fatal("a zero-weight Route owns a NodePort Service")
	}
	for _, call := range api.callsSince(0) {
		if strings.HasPrefix(call, "POST ") {
			t.Errorf("the zero-weight Route produced the create %q; nothing may be created for it", call)
		}
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonBackendShape {
		t.Fatalf("condition = %+v, want Admitted/False with the backend-shape refusal", cond)
	}
}

func TestLoopZeroWeightRefusalRemovesTheOwnedNodePort(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
	}))
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created while the backend was enabled")
	}

	disabled := testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.To.Weight = int64Ptr(0)
	})
	disabled.Status = api.routeStatus().Status
	api.seedRoute(disabled)
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() != nil {
		t.Fatal("the zero-weight refusal left the owned NodePort Service in place")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonBackendShape {
		t.Fatalf("condition = %+v, want Admitted/False with the backend-shape refusal", cond)
	}
	if !strings.Contains(cond.Message, "spec.to.weight") {
		t.Errorf("message %q does not name the weight", cond.Message)
	}
}

// Splitting traffic by weight is router behavior the NodePort shim
// cannot provide, and admitting the Route primary-only would silently
// drop the split its spec promises.
func TestLoopAlternateBackendsRouteIsNeverAdmitted(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.To.Weight = int64Ptr(50)
		r.Spec.AlternateBackends = []routeBackendRef{{Kind: "Service", Name: "web2", Weight: int64Ptr(50)}}
	}))
	s := newTestShim(client)

	if err := runPass(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if api.service() != nil {
		t.Fatal("a Route with alternateBackends owns a NodePort Service")
	}
	for _, call := range api.callsSince(0) {
		if strings.HasPrefix(call, "POST ") {
			t.Errorf("the alternate-backends Route produced the create %q; nothing may be created for it", call)
		}
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonAlternateBackends {
		t.Fatalf("condition = %+v, want Admitted/False with the alternate-backends refusal", cond)
	}
	if !strings.Contains(cond.Message, "spec.alternateBackends") {
		t.Errorf("message %q does not name the field", cond.Message)
	}
}

func TestLoopAlternateBackendsRefusalRemovesTheOwnedNodePort(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
	}))
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created while the Route was primary-only")
	}

	split := testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.To.Weight = int64Ptr(50)
		r.Spec.AlternateBackends = []routeBackendRef{{Kind: "Service", Name: "web2", Weight: int64Ptr(50)}}
	})
	split.Status = api.routeStatus().Status
	api.seedRoute(split)
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() != nil {
		t.Fatal("the alternate-backends refusal left the owned NodePort Service in place")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonAlternateBackends {
		t.Fatalf("condition = %+v, want Admitted/False with the alternate-backends refusal", cond)
	}
	if !strings.Contains(cond.Message, "spec.alternateBackends") {
		t.Errorf("message %q does not name the field", cond.Message)
	}
}

// A disabled hostless Route is revoked without consulting the domain
// read: the verdict names spec.to.weight alone, so a failing read
// cannot leave the exposure standing until it heals.
func TestLoopDisabledHostlessRouteIsRevokedWhenTheDomainReadFails(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", nil)) // hostless: the pass reads the domain
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created while the Route was admitted")
	}

	api.failDomainReads = true
	disabled := testRoute("central", func(r *route) { r.Spec.To.Weight = int64Ptr(0) })
	disabled.Status = api.routeStatus().Status
	api.seedRoute(disabled)
	marker := api.callCount()
	if err := runPass(ctx, s); err != nil {
		t.Fatalf("the disabled Route's reconcile failed on the domain read instead of refusing on the Route's face: %v", err)
	}
	if api.service() != nil {
		t.Fatal("the disabled Route kept its NodePort Service while the domain read failed")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonBackendShape {
		t.Fatalf("condition = %+v, want Admitted/False with the zero-weight refusal", cond)
	}
	if !strings.Contains(cond.Message, "spec.to.weight") {
		t.Errorf("message %q does not name the weight", cond.Message)
	}
	for _, call := range api.callsSince(marker) {
		if call == "GET "+ingressControllerPath {
			t.Errorf("the disabled Route's refusal consulted the domain read it does not need: %q", call)
		}
	}
}

func TestLoopMalformedHostlessNameRefusedWhenTheDomainReadFails(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", nil)) // hostless: the pass reads the domain
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created while the Route was admitted")
	}

	api.failDomainReads = true
	corrupted := testRoute("central", func(r *route) {
		r.Spec.To.Name = "../../secrets/kube-system"
	})
	corrupted.Status = api.routeStatus().Status
	api.seedRoute(corrupted)
	marker := api.callCount()
	if err := runPass(ctx, s); err != nil {
		t.Fatalf("the malformed-name reconcile failed on the domain read instead of refusing on the Route's face: %v", err)
	}
	if api.service() != nil {
		t.Fatal("the malformed-name refusal left the owned NodePort Service in place while the domain read failed")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonBackendShape {
		t.Fatalf("condition = %+v, want Admitted/False with the backend-shape refusal", cond)
	}
	for _, call := range api.callsSince(marker) {
		if strings.Contains(call, "secrets") || strings.Contains(call, "../") || call == "GET "+ingressControllerPath {
			t.Errorf("the refusal consulted a source it does not need: %q", call)
		}
	}
}

// The owned NodePort carries a copy of the old selector and is owned
// by the Route, not the backend: nothing but the shim's refusal path
// would ever remove it after the backend is deleted.
func TestLoopBackendLossIsRevokedWhenTheDomainReadFails(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", nil)) // hostless: the pass reads the domain
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created while the Route was admitted")
	}

	api.failDomainReads = true
	api.removeService("web")
	marker := api.callCount()
	if err := runPass(ctx, s); err != nil {
		t.Fatalf("the backend-lost Route's reconcile failed on the domain read instead of refusing on the backend: %v", err)
	}
	if api.service() != nil {
		t.Fatal("the backend-lost Route kept its NodePort Service while the domain read failed")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonBackendMissing {
		t.Fatalf("condition = %+v, want Admitted/False with the missing-backend refusal", cond)
	}
	for _, call := range api.callsSince(marker) {
		if call == "GET "+ingressControllerPath {
			t.Errorf("the backend refusal consulted the domain read it does not need: %q", call)
		}
	}

	api.failDomainReads = false
	api.seedService(targetServiceJSON())
	current := api.routeStatus()
	r := testRoute("central", nil)
	r.Status = current.Status
	api.seedRoute(r)
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("the Route did not converge back after its backend returned and the domain read recovered")
	}
	cond = api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "True" {
		t.Fatalf("condition = %+v, want Admitted/True after the heal", cond)
	}
}

func TestLoopSelectorlessBackendIsRevokedWhenTheDomainReadFails(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", nil)) // hostless: the pass reads the domain
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created while the Route was admitted")
	}

	// The backend loses its selector (an Endpoints-managed Service):
	// the shim routes by selector, so the backend is unusable
	// whatever the domain says.
	api.failDomainReads = true
	selectorless := targetServiceJSON()
	selectorless["spec"] = map[string]any{
		"ports": []any{map[string]any{"name": "http", "port": 80, "targetPort": "webhttp"}},
	}
	api.seedService(selectorless)
	marker := api.callCount()
	if err := runPass(ctx, s); err != nil {
		t.Fatalf("the selectorless-backend reconcile failed on the domain read instead of refusing on the backend: %v", err)
	}
	if api.service() != nil {
		t.Fatal("the selectorless-backend refusal left the owned NodePort Service in place while the domain read failed")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonBackendShape {
		t.Fatalf("condition = %+v, want Admitted/False with the backend-shape refusal", cond)
	}
	for _, call := range api.callsSince(marker) {
		if call == "GET "+ingressControllerPath {
			t.Errorf("the backend refusal consulted the domain read it does not need: %q", call)
		}
	}
}

// A failed read over an unchanged backend is not a revocation: the
// standing NodePort still serves what the Route selects, so the pass
// reports the read's own failure for the next pass to retry and
// writes nothing. Revocation is drift-gated, not read-failure-gated.
func TestLoopUnchangedBackendKeepsItsNodePortWhenTheDomainReadFails(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", nil)) // hostless: the pass reads the domain
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created while the Route was admitted")
	}

	api.failDomainReads = true
	marker := api.callCount()
	err := runPass(ctx, s)
	if err == nil || !strings.Contains(err.Error(), "reading the domain source") {
		t.Fatalf("err = %v, want the domain-read failure named for the next pass to retry", err)
	}
	if api.service() == nil {
		t.Fatal("the unchanged backend's NodePort was revoked by a read failure it survives")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "True" {
		t.Fatalf("condition = %+v, want the standing admission kept: the exposure still serves the selected backend", cond)
	}
	for _, call := range api.callsSince(marker) {
		if strings.HasPrefix(call, "POST") || strings.HasPrefix(call, "PUT") || strings.HasPrefix(call, "DELETE") {
			t.Errorf("the failed read over a matching exposure produced the write %q; only reads should happen", call)
		}
	}

	api.failDomainReads = false
	marker = api.callCount()
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	for _, call := range api.callsSince(marker) {
		if strings.HasPrefix(call, "POST") || strings.HasPrefix(call, "PUT") || strings.HasPrefix(call, "DELETE") {
			t.Errorf("the recovered pass produced the write %q; a settled Route costs only reads", call)
		}
	}
}

// The read gates only the replacement's admission, and the old
// exposure must not survive to serve a backend the Route no longer
// selects — the resolved backend is in hand before the read, so the
// mismatch on the owned NodePort is drift this pass can see. The
// revocation's status write can lose a conflict, and the stale
// admission it leaves behind (the NodePort gone, the status still
// claiming it) must not outlive it: a later pass re-derives the
// refusal from current state — no owned exposure plus a stored
// admission — instead of deferring to the removal that already
// happened. The refusal is the read's own failure, distinct from
// NoDomainSource: the source was never read.
func TestLoopChangedBackendIsRevokedWhenTheDomainReadFails(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", nil)) // hostless: the pass reads the domain
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	owned := api.service()
	if owned == nil {
		t.Fatal("setup: the owned Service was not created while the Route was admitted")
	}
	if sel := owned["spec"].(map[string]any)["selector"].(map[string]any); sel["app"] != "web" {
		t.Fatalf("setup: the owned Service's selector = %v, want the original backend's", sel)
	}

	api.failDomainReads = true
	changedBackend := map[string]any{
		"apiVersion": "v1",
		"kind":       "Service",
		"metadata":   map[string]any{"name": "web2", "namespace": "stackrox", "uid": "target-svc-uid-2"},
		"spec": map[string]any{
			"selector": map[string]any{"app": "web2"},
			"ports":    []any{map[string]any{"name": "http", "port": 8080, "targetPort": "webhttp2"}},
		},
	}
	api.seedService(changedBackend)
	retargeted := testRoute("central", func(r *route) { r.Spec.To.Name = "web2" })
	retargeted.Status = api.routeStatus().Status
	api.seedRoute(retargeted)
	api.conflictStatusPuts = 1
	if err := runPass(ctx, s); err != nil {
		t.Fatalf("the backend-changed Route's reconcile failed on the domain read instead of resolving the mismatch it can already see: %v", err)
	}
	if api.service() != nil {
		t.Fatal("the backend-changed Route kept its NodePort Service while the domain read failed: it served a backend the Route no longer selected")
	}
	if cond := api.routeStatus().Status.Ingress[0].Conditions[0]; cond.Status != "True" {
		t.Fatalf("premise broken: condition = %+v, want the stale admission still standing after the conflicted status write", cond)
	}

	// A later pass, the domain read still failing and no conflict
	// injected.
	if err := runPass(ctx, s); err != nil {
		t.Fatalf("reconciling the stale-admitted Route over the failed domain read: %v", err)
	}
	if api.service() != nil {
		t.Fatal("a NodePort Service exists for the revoked Route after the later pass")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonDomainReadFailed {
		t.Fatalf("condition = %+v, want Admitted=False naming the failed domain read — a lost status write must not leave the admission standing", cond)
	}

	marker := api.callCount()
	err := runPass(ctx, s)
	if err == nil || !strings.Contains(err.Error(), "reading the domain source") {
		t.Fatalf("err = %v, want the domain-read failure named for the next pass to retry", err)
	}
	for _, call := range api.callsSince(marker) {
		if strings.HasPrefix(call, "POST") || strings.HasPrefix(call, "PUT") || strings.HasPrefix(call, "DELETE") {
			t.Errorf("the settled refusal produced the write %q; only reads should happen", call)
		}
	}

	api.failDomainReads = false
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	converged := api.service()
	if converged == nil {
		t.Fatal("the Route did not converge back after the domain read recovered")
	}
	spec := converged["spec"].(map[string]any)
	if sel := spec["selector"].(map[string]any); sel["app"] != "web2" {
		t.Errorf("selector = %v, want the new backend's", sel)
	}
	port := spec["ports"].([]any)[0].(map[string]any)
	if port["port"].(float64) != 8080 || port["targetPort"] != "webhttp2" {
		t.Errorf("port = %v, want the new backend's resolved port", port)
	}
	ing := api.routeStatus().Status.Ingress[0]
	if ing.Conditions[0].Status != "True" {
		t.Fatalf("condition = %+v, want Admitted/True after the heal", ing.Conditions[0])
	}
	if ing.Host != "central-stackrox.apps.example.com" {
		t.Errorf("host = %q, want the domain-derived one after the heal", ing.Host)
	}
}

func TestLoopBackendUpdateConverges(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.Port.TargetPort = intOrString{IsString: true, Str: "http"}
	}))
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	allocated, _ := asInt64(api.service()["spec"].(map[string]any)["ports"].([]any)[0].(map[string]any)["nodePort"])

	rolled := targetServiceJSON()
	rolled["spec"] = map[string]any{
		"selector": map[string]any{"app": "web", "tier": "v2"},
		"ports":    []any{map[string]any{"name": "http", "port": 8080, "targetPort": 8080}},
	}
	api.seedService(rolled)

	// The Route re-lists with its current status (the stored shape).
	current := api.routeStatus()
	r := testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.Port.TargetPort = intOrString{IsString: true, Str: "http"}
	})
	r.Status = current.Status
	api.seedRoute(r)

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	owned := api.service()
	spec := owned["spec"].(map[string]any)
	if sel := spec["selector"].(map[string]any); sel["tier"] != "v2" || sel["app"] != "web" {
		t.Errorf("selector = %v, want the rolled backend's", sel)
	}
	port := spec["ports"].([]any)[0].(map[string]any)
	if port["port"].(float64) != 8080 || port["targetPort"].(float64) != 8080 {
		t.Errorf("port = %v, want the rolled backend's resolved port", port)
	}
	carried, _ := asInt64(port["nodePort"])
	if carried != allocated {
		t.Errorf("nodePort = %v, want the allocation carried unchanged (%d)", port["nodePort"], allocated)
	}
	if spec["clusterIP"] == nil {
		t.Error("the update dropped the apiserver-owned clusterIP")
	}
}

// The shim forwards TCP only — a backend that drifts to a non-TCP
// port loses its exposure — and the transport is part of the match,
// so a stored owned Service whose protocol was corrupted is rewritten,
// not left as a settled wrong-transport exposure.
func TestLoopProtocolRefusalAndDrift(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.Port.TargetPort = intOrString{IsString: true, Str: "http"}
	}))
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Fatal("setup: the owned Service was not created on the TCP backend")
	}
	if proto := api.service()["spec"].(map[string]any)["ports"].([]any)[0].(map[string]any)["protocol"]; proto != "TCP" {
		t.Fatalf("the owned Service's port protocol = %v, want TCP", proto)
	}

	rolled := targetServiceJSON()
	rolled["spec"] = map[string]any{
		"selector": map[string]any{"app": "web"},
		"ports":    []any{map[string]any{"name": "http", "port": 80, "targetPort": "webhttp", "protocol": "UDP"}},
	}
	api.seedService(rolled)
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() != nil {
		t.Fatal("the non-TCP backend refusal left the owned NodePort Service in place")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonUnsupportedProto {
		t.Fatalf("condition = %+v, want Admitted/False naming the unsupported protocol", cond)
	}

	api.seedService(targetServiceJSON())
	current := api.routeStatus()
	r := testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.Port.TargetPort = intOrString{IsString: true, Str: "http"}
	})
	r.Status = current.Status
	api.seedRoute(r)
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	owned := api.service()
	if owned == nil {
		t.Fatal("the Route did not converge back onto the TCP backend")
	}

	corrupted := api.service()
	corrupted["spec"].(map[string]any)["ports"].([]any)[0].(map[string]any)["protocol"] = "UDP"
	api.seedService(corrupted)
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if proto := api.service()["spec"].(map[string]any)["ports"].([]any)[0].(map[string]any)["protocol"]; proto != "TCP" {
		t.Errorf("the stored owned Service's protocol = %v, want the drift repaired to TCP", proto)
	}
}

func TestLoopOwnedServiceDeleteIsPreconditioned(t *testing.T) {
	api, client := newFakeAPI(t)
	api.checkDeletePreconditions = true
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", func(r *route) { r.Spec.Host = "central.example.com" }))
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	api.onDeleteSwap = func(path string) {
		api.objects[path] = map[string]any{
			"apiVersion": "v1",
			"kind":       "Service",
			"metadata": map[string]any{
				"name": "central-route-shim", "namespace": "stackrox", "uid": "reused-uid",
				"ownerReferences": []any{map[string]any{
					"apiVersion": routeAPIVersion, "kind": routeKind, "uid": "route-uid-central",
				}},
			},
			"spec": map[string]any{"type": "NodePort", "selector": map[string]any{"app": "web"},
				"ports": []any{map[string]any{"port": 80, "targetPort": "webhttp", "nodePort": 30111}}},
		}
	}
	edge := testRoute("central", func(r *route) {
		r.Spec.Host = "central.example.com"
		r.Spec.TLS = &struct {
			Termination string `json:"termination"`
		}{Termination: "edge"}
	})
	api.seedRoute(edge)
	err := runPass(ctx, s)
	if err == nil {
		t.Fatal("the preconditioned delete of a reused name was not reported")
	}
	if !strings.Contains(err.Error(), "deleting the owned Service") {
		t.Errorf("error = %v, want the delete failure named", err)
	}
	if api.service() == nil {
		t.Error("the reused object under the shim's name was deleted despite the precondition")
	}
}

// One read of the owned Service drives both the drift decision and
// its delete. A rewrite under that read — the uid keeps the object's
// identity, the resourceVersion moves, and the spec is repaired onto
// the backend the Route now selects — must fail the delete's
// precondition instead of removing an exposure that no longer drifts;
// the error propagates for the next pass, which re-reads the current
// shape and keeps the matching NodePort the concurrent repair left.
func TestLoopDriftDeleteIsPreconditionedOnTheInspectedShape(t *testing.T) {
	api, client := newFakeAPI(t)
	api.checkDeletePreconditions = true
	api.seedIngressController("apps.example.com")
	api.seedService(targetServiceJSON())
	api.seedRoute(testRoute("central", nil)) // hostless: the pass reads the domain
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	owned := api.service()
	if owned == nil {
		t.Fatal("setup: the owned Service was not created while the Route was admitted")
	}

	api.failDomainReads = true
	changedBackend := map[string]any{
		"apiVersion": "v1",
		"kind":       "Service",
		"metadata":   map[string]any{"name": "web2", "namespace": "stackrox", "uid": "target-svc-uid-2"},
		"spec": map[string]any{
			"selector": map[string]any{"app": "web2"},
			"ports":    []any{map[string]any{"name": "http", "port": 8080, "targetPort": "webhttp2"}},
		},
	}
	api.seedService(changedBackend)
	retargeted := testRoute("central", func(r *route) { r.Spec.To.Name = "web2" })
	retargeted.Status = api.routeStatus().Status
	api.seedRoute(retargeted)
	ownedUID, _ := owned["metadata"].(map[string]any)["uid"].(string)
	api.onDeleteSwap = func(path string) {
		api.objects[path] = map[string]any{
			"apiVersion": "v1",
			"kind":       "Service",
			"metadata": map[string]any{
				"name": "central-route-shim", "namespace": "stackrox", "uid": ownedUID,
				"resourceVersion": "999",
				"ownerReferences": []any{map[string]any{
					"apiVersion": routeAPIVersion, "kind": routeKind, "uid": "route-uid-central",
				}},
			},
			"spec": map[string]any{"type": "NodePort", "selector": map[string]any{"app": "web2"},
				"ports": []any{map[string]any{"port": 8080, "targetPort": "webhttp2", "protocol": "TCP", "nodePort": 30112}}},
		}
	}

	marker := api.callCount()
	err := runPass(ctx, s)
	if err == nil || !strings.Contains(err.Error(), "deleting the owned Service") {
		t.Fatalf("err = %v, want the preconditioned delete of the rewritten Service to fail and be named", err)
	}
	reads := 0
	for _, call := range api.callsSince(marker) {
		if call == "GET "+fmt.Sprintf(servicePath, testNamespace, shimServiceName("central")) {
			reads++
		}
	}
	if reads != 1 {
		t.Errorf("the drift decision and its deletion read the owned Service %d times; one inspection must drive both", reads)
	}
	survivor := api.service()
	if survivor == nil {
		t.Fatal("the rewritten owned Service was deleted on the stale inspection: it serves the backend the Route selects")
	}
	if sel := survivor["spec"].(map[string]any)["selector"].(map[string]any); sel["app"] != "web2" {
		t.Fatalf("the surviving Service's selector = %v, want the repaired shape", sel)
	}

	marker = api.callCount()
	err = runPass(ctx, s)
	if err == nil || !strings.Contains(err.Error(), "reading the domain source") {
		t.Fatalf("err = %v, want the domain-read failure named over the matching exposure", err)
	}
	for _, call := range api.callsSince(marker) {
		if strings.HasPrefix(call, "POST") || strings.HasPrefix(call, "PUT") || strings.HasPrefix(call, "DELETE") {
			t.Errorf("the matching exposure produced the write %q; only reads should happen", call)
		}
	}
	if api.service() == nil {
		t.Fatal("the matching owned Service did not survive the read failure")
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "True" {
		t.Fatalf("condition = %+v, want the standing admission kept: the repaired exposure serves the selected backend", cond)
	}
}

func TestLoopMissingBackendThenConverges(t *testing.T) {
	api, client := newFakeAPI(t)
	api.seedIngressController("apps.example.com")
	api.seedRoute(testRoute("central", func(r *route) { r.Spec.Host = "central.example.com" }))
	s := newTestShim(client)
	ctx := context.Background()

	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	cond := api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "False" || cond.Reason != reasonBackendMissing {
		t.Fatalf("condition = %+v, want the missing-backend refusal", cond)
	}
	if api.service() != nil {
		t.Error("a Route with no backend must not own a NodePort Service")
	}

	api.seedService(targetServiceJSON())
	current := api.routeStatus()
	r := testRoute("central", func(r *route) { r.Spec.Host = "central.example.com" })
	r.Status = current.Status
	api.seedRoute(r)
	if err := runPass(ctx, s); err != nil {
		t.Fatal(err)
	}
	if api.service() == nil {
		t.Error("the Route did not converge once its backend landed")
	}
	cond = api.routeStatus().Status.Ingress[0].Conditions[0]
	if cond.Status != "True" {
		t.Errorf("condition = %+v, want Admitted/True after the backend landed", cond)
	}
}
