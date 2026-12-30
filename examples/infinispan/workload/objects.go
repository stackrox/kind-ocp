package workload

import (
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
)

// The names of everything the workload layer owns. Fixed, not
// options: they are the workload's identity inside one cluster, and
// the names the summary prints.
const (
	// ClusterName names the Infinispan cluster. The operator derives
	// the cluster Service, the admin and ping services, the Route, and
	// the console URL from it.
	ClusterName = "example"

	// WorkloadNamespace is where the Infinispan CR lands: the default
	// namespace, the one the route-shim layer watches by default (the
	// recipe never broadens the layer's scope). The operator watches
	// every namespace through its AllNamespaces OperatorGroup.
	WorkloadNamespace = "default"

	// routeHost is the Route's spec.host. The operator's pinned
	// github.com/openshift/api dependency serializes an unset host as
	// an empty string, which the real Route CRD's pattern refuses, so
	// the host must be set; it uses the platform-objects layer's
	// domain, the Infinispan naming the operator's console URL
	// derives from. The shim's NodePort reachability enforces no host
	// rule, so the DNS name resolving nowhere changes nothing on this
	// substrate.
	routeHost = ClusterName + "-" + WorkloadNamespace + ".apps.kind-platform.example.com"
)

// RouteHost is the host the rendered Route carries. Exported for the
// readiness proof, which sends it as the HTTP Host header.
func RouteHost() string { return routeHost }

// RouteName is the name the operator gives the exposed Route —
// <cluster>-external, the operator's own external-service naming.
func RouteName() string { return ClusterName + "-external" }

// infinispanCR renders the recipe's single Infinispan cluster: one
// replica running the pinned server version, ephemeral storage (kind
// nodes carry no durable storage to honor, and kind-ocp delete
// removes the cluster and its data together), kind-scale resource
// requests, and the Route exposure. Everything the operator's
// admission webhook defaults — the serving-cert encryption from the
// service-ca, the probes, the anti-affinity — is the operator's own
// content, not this render's.
func infinispanCR() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": infinispanAPIVersion,
		"kind":       "Infinispan",
		"metadata":   map[string]any{"name": ClusterName, "namespace": WorkloadNamespace},
		"spec": map[string]any{
			"version":  infinispanpins.ServerVersion,
			"replicas": 1,
			"expose": map[string]any{
				"type": "Route",
				"host": routeHost,
			},
			"service": map[string]any{
				"type": "DataGrid",
				"container": map[string]any{
					"ephemeralStorage": true,
				},
			},
			"container": map[string]any{
				"memory": "1Gi",
				"cpu":    "500m",
			},
		},
	}}
}
