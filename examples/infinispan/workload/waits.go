package workload

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
	"github.com/stackrox/kind-ocp/internal/kube"
)

// The custom resources the wait reads, as resource paths: the kinds
// have no typed Go types in this module.
var (
	routeGVR = schema.GroupVersionResource{
		Group: "route.openshift.io", Version: "v1", Resource: "routes",
	}
)

// The names the operator and the shim derive from the cluster name.
const (
	// serverContainerName is the container the operator renders the
	// server into — the container whose image the wait verifies
	// against the server pin.
	serverContainerName = "infinispan"

	// shimServiceSuffix is the route-shim's NodePort Service naming:
	// the Service it owns per admitted Route, named after the Route.
	shimServiceSuffix = "-route-shim"
)

// waitForCluster waits, bounded, until the deployed Infinispan cluster
// reports itself well-formed across every object that carries its
// state: the Infinispan CR's WellFormed condition, exactly the
// rendered replica count of ready server pods the CR's own status
// names (each Ready and running the pinned server image's exact
// digest), the operator's Route — created with TLS passthrough onto
// the cluster's Service, the operator's own OpenShift-detection
// output — carrying the shim's Admitted ingress, and the shim's
// NodePort Service with its allocated port. It returns the exposure
// the readiness proof dials.
func waitForCluster(ctx context.Context, client *kube.Client, timeout time.Duration) (Exposure, error) {
	var exposure Exposure
	err := kube.WaitForCondition(ctx, timeout,
		fmt.Sprintf("the Infinispan cluster %s/%s becoming well-formed (CR, server pods, Route, NodePort)", WorkloadNamespace, ClusterName),
		fmt.Sprintf("the Infinispan cluster %s/%s did not become well-formed — read the CR's conditions, the operator pod's logs, the Route's status, and the route-shim controller's logs; the cluster is left in place for debugging (kind-ocp delete cleans up)", WorkloadNamespace, ClusterName),
		func(ctx context.Context) (bool, string) {
			return clusterReady(ctx, client, &exposure)
		})
	if err != nil {
		return Exposure{}, err
	}
	return exposure, nil
}

// clusterReady is one readiness observation across the whole chain.
func clusterReady(ctx context.Context, client *kube.Client, exposure *Exposure) (bool, string) {
	infinispan, err := client.Dynamic.Resource(infinispanGVR).Namespace(WorkloadNamespace).Get(ctx, ClusterName, metav1.GetOptions{})
	if err != nil {
		return false, fmt.Sprintf("reading the Infinispan %s/%s: %v", WorkloadNamespace, ClusterName, err)
	}
	if wellFormed, why := wellFormedCondition(infinispan); !wellFormed {
		return false, why
	}
	replicas, found, err := unstructured.NestedInt64(infinispan.Object, "spec", "replicas")
	if err != nil || !found || replicas < 1 {
		return false, fmt.Sprintf("the Infinispan %s/%s carries no spec.replicas — the server count to wait for is unknown", WorkloadNamespace, ClusterName)
	}
	if why := serverPodsMatchPinned(ctx, client.Clientset, infinispan, int(replicas)); why != "" {
		return false, why
	}
	if why := routeAdmitted(ctx, client.Dynamic, exposure); why != "" {
		return false, why
	}
	return true, ""
}

// wellFormedCondition reports the operator's own readiness signal:
// the WellFormed condition on the Infinispan CR. The Infinispan CR
// carries no observedGeneration, so the condition alone is the
// operator's progress report — the pods and Route the rest of the
// wait reads are the live state beside it.
func wellFormedCondition(infinispan *unstructured.Unstructured) (bool, string) {
	conditions, _, err := unstructured.NestedSlice(infinispan.Object, "status", "conditions")
	if err != nil {
		return false, fmt.Sprintf("reading the Infinispan %s/%s conditions: %v", WorkloadNamespace, ClusterName, err)
	}
	for _, c := range conditions {
		condition, ok := c.(map[string]any)
		if !ok || condition["type"] != "WellFormed" {
			continue
		}
		if condition["status"] == "True" {
			return true, ""
		}
		message, _ := condition["message"].(string)
		if message != "" {
			return false, fmt.Sprintf("WellFormed=%v (%s)", condition["status"], message)
		}
		return false, fmt.Sprintf("WellFormed=%v", condition["status"])
	}
	return false, "no WellFormed condition yet"
}

// serverPodsMatchPinned verifies the running servers against the
// rendered replica count and the server pin: exactly as many ready
// pods as the CR's status names, each Ready and running the pinned
// server image's exact digest — the live pin verification, closing
// the window where the operator's conditions report a cluster whose
// pods still run a previous version's image. The pod list is the
// CR's own status.podStatus.ready, the operator's live pod
// accounting.
func serverPodsMatchPinned(ctx context.Context, cs kubernetes.Interface, infinispan *unstructured.Unstructured, replicas int) string {
	ready, found, err := unstructured.NestedStringSlice(infinispan.Object, "status", "podStatus", "ready")
	if err != nil {
		return fmt.Sprintf("reading the Infinispan %s/%s status.podStatus.ready: %v", WorkloadNamespace, ClusterName, err)
	}
	if !found || len(ready) != replicas {
		return fmt.Sprintf("waiting for the operator to report %d ready server pod(s) (reports %d)", replicas, len(ready))
	}
	for _, name := range ready {
		pod, err := cs.CoreV1().Pods(WorkloadNamespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return fmt.Sprintf("reading the server pod %s/%s: %v", WorkloadNamespace, name, err)
		}
		if !podReady(pod) {
			return fmt.Sprintf("waiting for the server pod %s Ready", name)
		}
		imageID, found := serverImageID(pod)
		if !found {
			return fmt.Sprintf("the server pod %s carries no %s container's image status — an operator shape change to revisit, not to forgive", name, serverContainerName)
		}
		if want := infinispanpins.ServerImagePin.DigestRef(); imageID != want {
			return fmt.Sprintf("waiting for the server pod %s to run the pinned server image %s (runs %s)", name, want, imageID)
		}
	}
	return ""
}

// serverImageID returns the digest the node pulled for the pod's
// server container.
func serverImageID(pod *corev1.Pod) (string, bool) {
	for i := range pod.Status.ContainerStatuses {
		status := &pod.Status.ContainerStatuses[i]
		if status.Name == serverContainerName {
			if status.ImageID == "" {
				return "", false
			}
			return status.ImageID, true
		}
	}
	return "", false
}

// podReady reports the pod's own Ready condition.
func podReady(pod *corev1.Pod) bool {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady {
			return condition.Status == corev1.ConditionTrue
		}
	}
	return false
}

// routeAdmitted verifies the operator's Route and the shim's exposure
// of it, through one fetch pair and the pure verdict over both: the
// Route must carry TLS passthrough onto the cluster's Service (the
// operator sets the TLS stanza only when its own OpenShift detection
// enabled serving-cert encryption), its status must carry the shim's
// Admitted ingress on the rendered host, and the shim's NodePort
// Service must expose the backend. On success it fills the exposure
// for the proof.
func routeAdmitted(ctx context.Context, dyn dynamic.Interface, exposure *Exposure) string {
	route, err := dyn.Resource(routeGVR).Namespace(WorkloadNamespace).Get(ctx, RouteName(), metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Sprintf("waiting for the operator to create the Route %s/%s — the operator creates it once the cluster is well-formed", WorkloadNamespace, RouteName())
		}
		return fmt.Sprintf("reading the Route %s/%s: %v", WorkloadNamespace, RouteName(), err)
	}
	service, err := dyn.Resource(serviceGVR).Namespace(WorkloadNamespace).Get(ctx, RouteName()+shimServiceSuffix, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Sprintf("waiting for the route-shim's NodePort Service for the Route %s/%s", WorkloadNamespace, RouteName())
		}
		return fmt.Sprintf("reading the route-shim's NodePort Service %s/%s: %v", WorkloadNamespace, RouteName()+shimServiceSuffix, err)
	}
	if why := routeExposure(route, service); why != "" {
		return why
	}
	exposure.Host = routeHost
	exposure.NodePort = shimNodePort(service)
	return ""
}

// routeExposure is the pure verdict over the Route and the shim's
// Service: empty when the Route is admitted with TLS passthrough onto
// the cluster's Service and the Service exposes a NodePort, else the
// hold's why.
func routeExposure(route, service *unstructured.Unstructured) string {
	if termination, _, _ := unstructured.NestedString(route.Object, "spec", "tls", "termination"); termination != "passthrough" {
		return fmt.Sprintf("waiting for the Route %s/%s to carry TLS passthrough (carries %q) — the operator sets it only when its OpenShift detection enabled serving-cert encryption", WorkloadNamespace, RouteName(), termination)
	}
	if backend, _, _ := unstructured.NestedString(route.Object, "spec", "to", "name"); backend != ClusterName {
		return fmt.Sprintf("the Route %s/%s targets the Service %q, want the cluster's own %q", WorkloadNamespace, RouteName(), backend, ClusterName)
	}
	ingresses, _, err := unstructured.NestedSlice(route.Object, "status", "ingress")
	if err != nil {
		return fmt.Sprintf("reading the Route %s/%s status.ingress: %v", WorkloadNamespace, RouteName(), err)
	}
	admitted := false
	for _, i := range ingresses {
		ingress, ok := i.(map[string]any)
		if !ok {
			continue
		}
		if host, _, _ := unstructured.NestedString(ingress, "host"); host != routeHost {
			continue
		}
		conditions, _, _ := unstructured.NestedSlice(ingress, "conditions")
		for _, c := range conditions {
			condition, ok := c.(map[string]any)
			if !ok || condition["type"] != "Admitted" {
				continue
			}
			if condition["status"] == "True" {
				admitted = true
			} else if reason, _ := condition["reason"].(string); reason != "" {
				return fmt.Sprintf("the Route %s/%s is not admitted (%s)", WorkloadNamespace, RouteName(), reason)
			}
		}
	}
	if !admitted {
		return fmt.Sprintf("waiting for the route-shim to admit the Route %s/%s", WorkloadNamespace, RouteName())
	}
	if serviceType, _, _ := unstructured.NestedString(service.Object, "spec", "type"); serviceType != "NodePort" {
		return fmt.Sprintf("the route-shim's Service %s/%s is a %s, want a NodePort", WorkloadNamespace, RouteName()+shimServiceSuffix, serviceType)
	}
	if nodePort := shimNodePort(service); nodePort <= 0 {
		return fmt.Sprintf("waiting for the route-shim's Service %s/%s to hold an allocated NodePort", WorkloadNamespace, RouteName()+shimServiceSuffix)
	}
	return ""
}

// shimNodePort reads the NodePort the shim's Service allocated. The
// Service carries exactly the one port the Route exposes.
func shimNodePort(service *unstructured.Unstructured) int32 {
	ports, _, err := unstructured.NestedSlice(service.Object, "spec", "ports")
	if err != nil || len(ports) != 1 {
		return 0
	}
	port, ok := ports[0].(map[string]any)
	if !ok {
		return 0
	}
	nodePort, found, _ := unstructured.NestedInt64(port, "nodePort")
	if !found {
		return 0
	}
	return int32(nodePort)
}

// serviceGVR is the core Service resource, read through the dynamic
// client beside the custom resources.
var serviceGVR = schema.GroupVersionResource{
	Group: "", Version: "v1", Resource: "services",
}
