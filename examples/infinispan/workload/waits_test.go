package workload

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
)

// infinispanWithStatus builds one Infinispan CR fixture through its
// JSON wire form, so the readers see the shapes the API server would
// serve.
func infinispanWithStatus(t *testing.T, mutate func(obj map[string]any)) *unstructured.Unstructured {
	t.Helper()
	obj := map[string]any{
		"apiVersion": infinispanAPIVersion,
		"kind":       "Infinispan",
		"metadata":   map[string]any{"name": ClusterName, "namespace": WorkloadNamespace},
		"spec":       map[string]any{"version": infinispanpins.ServerVersion, "replicas": int64(1)},
		"status": map[string]any{
			"conditions": []any{
				map[string]any{"type": "PreliminaryChecksPassed", "status": "True"},
				map[string]any{"type": "WellFormed", "status": "True"},
			},
			"podStatus": map[string]any{"ready": []any{ClusterName + "-0"}},
		},
	}
	if mutate != nil {
		mutate(obj)
	}
	return wireForm(t, &unstructured.Unstructured{Object: obj})
}

// TestWellFormedConditionReadsTheOperatorSignal pins the readiness
// reader: WellFormed=True satisfies the wait; every other shape holds
// it with the operator's own words.
func TestWellFormedConditionReadsTheOperatorSignal(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(obj map[string]any)
		ready  bool
		why    string
	}{
		{
			name:  "WellFormed=True beside other conditions",
			ready: true,
		},
		{
			name: "WellFormed=False with a message",
			mutate: func(obj map[string]any) {
				status := obj["status"].(map[string]any)
				status["conditions"] = []any{map[string]any{
					"type": "WellFormed", "status": "False", "message": "Pod example-0 is not ready",
				}}
			},
			why: "Pod example-0 is not ready",
		},
		{
			name: "no WellFormed condition among the statuses",
			mutate: func(obj map[string]any) {
				status := obj["status"].(map[string]any)
				status["conditions"] = []any{map[string]any{"type": "TLSSecretValid", "status": "True"}}
			},
			why: "no WellFormed condition yet",
		},
		{
			name: "no status at all — the operator has not reconciled yet",
			mutate: func(obj map[string]any) {
				delete(obj, "status")
			},
			why: "no WellFormed condition yet",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			infinispan := infinispanWithStatus(t, tc.mutate)
			got, why := wellFormedCondition(infinispan)
			if got != tc.ready {
				t.Errorf("wellFormedCondition = %v, want %v (why: %s)", got, tc.ready, why)
			}
			if tc.why != "" && !strings.Contains(why, tc.why) {
				t.Errorf("wellFormedCondition's why = %q, want it to carry %q", why, tc.why)
			}
		})
	}
}

// readyServerPod builds one Ready server pod running the pinned
// image, or the drift the case stages.
func readyServerPod(imageID string, ready bool) *corev1.Pod {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: ClusterName + "-0", Namespace: WorkloadNamespace},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: serverContainerName}}},
		Status: corev1.PodStatus{
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionFalse}},
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:    serverContainerName,
				ImageID: imageID,
			}},
		},
	}
	if ready {
		pod.Status.Conditions[0].Status = corev1.ConditionTrue
	}
	return pod
}

// TestServerPodsMatchPinnedVerifiesTheLivePin pins the pod reader: the
// ready pods the CR's status names must be Ready and running the
// pinned server image's exact digest — the live pin verification that
// closes the operator's status-write window.
func TestServerPodsMatchPinnedVerifiesTheLivePin(t *testing.T) {
	pinned := infinispanpins.ServerImagePin.DigestRef()
	for _, tc := range []struct {
		name  string
		pod   *corev1.Pod
		ready []any
		why   string
	}{
		{
			name:  "the ready pod runs the pinned digest",
			pod:   readyServerPod(pinned, true),
			ready: []any{ClusterName + "-0"},
		},
		{
			name:  "the operator reports fewer ready pods than the spec demands",
			pod:   readyServerPod(pinned, true),
			ready: []any{},
			why:   "waiting for the operator to report 1 ready server pod(s) (reports 0)",
		},
		{
			name:  "the ready pod runs a drifted image",
			pod:   readyServerPod("quay.io/infinispan/server@sha256:"+strings.Repeat("f", 64), true),
			ready: []any{ClusterName + "-0"},
			why:   "to run the pinned server image",
		},
		{
			name:  "the ready pod is not Ready",
			pod:   readyServerPod(pinned, false),
			ready: []any{ClusterName + "-0"},
			why:   "waiting for the server pod",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			infinispan := infinispanWithStatus(t, func(obj map[string]any) {
				obj["status"].(map[string]any)["podStatus"] = map[string]any{"ready": tc.ready}
			})
			cs := fake.NewSimpleClientset(tc.pod)
			if why := serverPodsMatchPinned(context.Background(), cs, infinispan, 1); tc.why != "" {
				if why == "" {
					t.Errorf("serverPodsMatchPinned passed, want the hold naming %q", tc.why)
				} else if !strings.Contains(why, tc.why) {
					t.Errorf("serverPodsMatchPinned's why = %q, want it to carry %q", why, tc.why)
				}
			} else if why != "" {
				t.Errorf("serverPodsMatchPinned held with %q, want the pass", why)
			}
		})
	}
}

// routeFixture builds one Route and its shim Service through their
// JSON wire forms.
func routeFixture(t *testing.T, mutateRoute, mutateService func(obj map[string]any)) (*unstructured.Unstructured, *unstructured.Unstructured) {
	t.Helper()
	route := map[string]any{
		"apiVersion": "route.openshift.io/v1",
		"kind":       "Route",
		"metadata":   map[string]any{"name": RouteName(), "namespace": WorkloadNamespace},
		"spec": map[string]any{
			"host": routeHost,
			"tls":  map[string]any{"termination": "passthrough"},
			"to":   map[string]any{"kind": "Service", "name": ClusterName, "weight": int64(100)},
		},
		"status": map[string]any{
			"ingress": []any{map[string]any{
				"host":           routeHost,
				"routerName":     "default",
				"wildcardPolicy": "None",
				"conditions": []any{map[string]any{
					"type": "Admitted", "status": "True", "reason": "",
				}},
			}},
		},
	}
	service := map[string]any{
		"apiVersion": "v1",
		"kind":       "Service",
		"metadata":   map[string]any{"name": RouteName() + shimServiceSuffix, "namespace": WorkloadNamespace},
		"spec": map[string]any{
			"type": "NodePort",
			"ports": []any{map[string]any{
				"port": int64(11222), "targetPort": int64(11222), "nodePort": int64(32355), "protocol": "TCP",
			}},
		},
	}
	if mutateRoute != nil {
		mutateRoute(route)
	}
	if mutateService != nil {
		mutateService(service)
	}
	return wireForm(t, &unstructured.Unstructured{Object: route}),
		wireForm(t, &unstructured.Unstructured{Object: service})
}

// TestRouteExposureReadsTheWholeChain pins the pure verdict over the
// Route and the shim's Service: TLS passthrough onto the cluster's
// Service, the Admitted ingress on the rendered host, and the
// allocated NodePort.
func TestRouteExposureReadsTheWholeChain(t *testing.T) {
	for _, tc := range []struct {
		name          string
		mutateRoute   func(obj map[string]any)
		mutateService func(obj map[string]any)
		why           string
	}{
		{
			name: "the admitted Route over the shim's NodePort Service",
		},
		{
			name: "the Route carries no TLS stanza — the operator's OpenShift detection did not enable encryption",
			mutateRoute: func(obj map[string]any) {
				spec := obj["spec"].(map[string]any)
				delete(spec, "tls")
			},
			why: "waiting for the Route",
		},
		{
			name: "the Route targets a foreign Service",
			mutateRoute: func(obj map[string]any) {
				obj["spec"].(map[string]any)["to"].(map[string]any)["name"] = "someone-elses"
			},
			why: "want the cluster's own",
		},
		{
			name: "the Route is refused by the shim — the refusal reason names the hold",
			mutateRoute: func(obj map[string]any) {
				ingress := obj["status"].(map[string]any)["ingress"].([]any)[0].(map[string]any)
				ingress["conditions"] = []any{map[string]any{
					"type": "Admitted", "status": "False", "reason": "UnsupportedTermination",
				}}
			},
			why: "UnsupportedTermination",
		},
		{
			name: "the shim has not admitted the Route yet",
			mutateRoute: func(obj map[string]any) {
				delete(obj, "status")
			},
			why: "waiting for the route-shim to admit",
		},
		{
			name: "the shim's Service holds no NodePort yet",
			mutateService: func(obj map[string]any) {
				ports := obj["spec"].(map[string]any)["ports"].([]any)
				delete(ports[0].(map[string]any), "nodePort")
			},
			why: "waiting for the route-shim's Service",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			route, service := routeFixture(t, tc.mutateRoute, tc.mutateService)
			why := routeExposure(route, service)
			if tc.why == "" {
				if why != "" {
					t.Errorf("routeExposure held with %q, want the pass", why)
				}
				if nodePort := shimNodePort(service); nodePort != 32355 {
					t.Errorf("shimNodePort = %d, want the fixture's 32355", nodePort)
				}
				return
			}
			if why == "" {
				t.Errorf("routeExposure passed, want the hold naming %q", tc.why)
			} else if !strings.Contains(why, tc.why) {
				t.Errorf("routeExposure's why = %q, want it to carry %q", why, tc.why)
			}
		})
	}
}
