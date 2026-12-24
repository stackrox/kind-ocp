package workload

import (
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utiljson "k8s.io/apimachinery/pkg/util/json"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
)

// wireForm re-reads one rendered object through its JSON wire form, so
// the unstructured accessors see the JSON shapes (every list a []any,
// whole numbers int64 — apimachinery's JSON decoder, the shape the
// API server's responses decode into) the callers would observe.
func wireForm(t *testing.T, obj *unstructured.Unstructured) *unstructured.Unstructured {
	t.Helper()
	wire, err := obj.MarshalJSON()
	if err != nil {
		t.Fatalf("encoding the rendered %s: %v", obj.GetKind(), err)
	}
	var out unstructured.Unstructured
	if err := utiljson.Unmarshal(wire, &out.Object); err != nil {
		t.Fatalf("decoding the rendered %s: %v", obj.GetKind(), err)
	}
	return &out
}

// TestInfinispanCRPinsTheContract pins the rendered Infinispan CR's
// object contract: the identity, the version pin, the single replica,
// the Route exposure with its host, the ephemeral DataGrid service,
// and the kind-scale container sizing.
func TestInfinispanCRPinsTheContract(t *testing.T) {
	objs := Objects()
	if len(objs) != 1 {
		t.Fatalf("Objects rendered %d objects, want the single Infinispan CR", len(objs))
	}
	cr := wireForm(t, objs[0])
	if cr.GetKind() != "Infinispan" || cr.GetAPIVersion() != infinispanAPIVersion {
		t.Fatalf("the rendered workload is a %s %s, want an %s Infinispan", cr.GetAPIVersion(), cr.GetKind(), infinispanAPIVersion)
	}
	if cr.GetName() != ClusterName || cr.GetNamespace() != WorkloadNamespace {
		t.Errorf("the rendered Infinispan is %s/%s, want %s/%s — the default namespace is the one the route-shim layer watches", cr.GetNamespace(), cr.GetName(), WorkloadNamespace, ClusterName)
	}
	if version, _, _ := unstructured.NestedString(cr.Object, "spec", "version"); version != infinispanpins.ServerVersion {
		t.Errorf("spec.version = %q, want the pins package's %q — the version selects the image the operand map pins", version, infinispanpins.ServerVersion)
	}
	if replicas, _, _ := unstructured.NestedInt64(cr.Object, "spec", "replicas"); replicas != 1 {
		t.Errorf("spec.replicas = %v, want the recipe's single server", replicas)
	}
	if exposeType, _, _ := unstructured.NestedString(cr.Object, "spec", "expose", "type"); exposeType != "Route" {
		t.Errorf("spec.expose.type = %q, want Route — the exposure their own CI cannot test on plain kind", exposeType)
	}
	if host, _, _ := unstructured.NestedString(cr.Object, "spec", "expose", "host"); host != routeHost {
		t.Errorf("spec.expose.host = %q, want the rendered %q — the operator's openshift/api pin serializes an unset host as an empty string the real Route CRD refuses", host, routeHost)
	}
	if serviceType, _, _ := unstructured.NestedString(cr.Object, "spec", "service", "type"); serviceType != "DataGrid" {
		t.Errorf("spec.service.type = %q, want DataGrid", serviceType)
	}
	if ephemeral, _, _ := unstructured.NestedBool(cr.Object, "spec", "service", "container", "ephemeralStorage"); !ephemeral {
		t.Error("spec.service.container.ephemeralStorage is not true — the demo is disposable and kind nodes carry no durable storage to honor")
	}
	for key, want := range map[string]string{
		"memory": "1Gi",
		"cpu":    "500m",
	} {
		if got, _, _ := unstructured.NestedString(cr.Object, "spec", "container", key); got != want {
			t.Errorf("spec.container.%s = %q, want the kind-scale %q", key, got, want)
		}
	}
}

// TestRenderedObjectsCarryNoRefusedPath is the render invariant: the
// renders this package produces carry none of the paths the adoption
// gate refuses, through the same table the gate reads live objects
// with — the render invariant and the live policy cannot drift apart.
func TestRenderedObjectsCarryNoRefusedPath(t *testing.T) {
	for _, obj := range Objects() {
		for _, path := range refusedSpecPaths {
			if _, found, err := unstructured.NestedFieldNoCopy(obj.Object, strings.Split(path, ".")...); err != nil {
				t.Fatalf("reading the rendered %s's %s: %v", obj.GetKind(), path, err)
			} else if found {
				t.Errorf("the rendered %s %s/%s carries %s — a path the adoption gate refuses on live objects", obj.GetKind(), obj.GetNamespace(), obj.GetName(), path)
			}
		}
	}
}

// TestRouteNamePinsTheConvention pins the derived names the wait reads:
// the operator's external Route naming and the shim's Service suffix.
func TestRouteNamePinsTheConvention(t *testing.T) {
	if RouteName() != ClusterName+"-external" {
		t.Errorf("RouteName = %q, want the operator's <cluster>-external convention", RouteName())
	}
	if RouteHost() != routeHost {
		t.Errorf("RouteHost = %q, want the rendered host %q", RouteHost(), routeHost)
	}
	if !strings.Contains(routeHost, WorkloadNamespace) {
		t.Errorf("the rendered host %q does not name the workload namespace %s — the operator's console URL derives from it", routeHost, WorkloadNamespace)
	}
}
