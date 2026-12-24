package workload

import (
	"context"
	"errors"
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/stackrox/kind-ocp/internal/kube"
)

// imageOverrideReason is the one policy the refused path serves. The
// live-read adoption gate prints it; the rendering tests pin that the
// render carries none of the refused paths at all, so the render
// invariant and the policy share one table and cannot drift apart.
const imageOverrideReason = "an image override this example never renders: it takes precedence over the image the committed CSV's operand map pins for the rendered version, so the cluster would run an image the committed catalog never vouched for"

// refusedSpecPaths lists the spec paths the adoption gate refuses on
// the live Infinispan CR. spec.image is the one image override the
// Infinispan CRD carries — every other field shapes the pods the
// operator renders from the pinned operand map.
var refusedSpecPaths = []string{"spec.image"}

// refuseRetainedSpecFields is the workload layer's adoption gate: a
// reused cluster can carry a live object whose spec holds fields
// another manager owns, and a server-side apply owns exactly the
// fields its render carries — a field this run does not render
// survives the apply untouched, so every wait would then report
// well-formed beside an image the committed catalog never vouched
// for. The gate reads the live object before the apply and refuses
// every path in the table it finds; a refusal changes nothing on the
// cluster.
func refuseRetainedSpecFields(ctx context.Context, client *kube.Client, objs []*unstructured.Unstructured) error {
	gateCtx, cancel := context.WithTimeout(ctx, preflightTimeout)
	defer cancel()
	for _, obj := range objs {
		if obj.GetKind() != "Infinispan" {
			continue
		}
		live, err := client.Dynamic.Resource(infinispanGVR).Namespace(obj.GetNamespace()).Get(gateCtx, obj.GetName(), metav1.GetOptions{})
		if err != nil {
			if !apierrors.IsNotFound(err) {
				return fmt.Errorf("reading the live %s %s/%s: %w", obj.GetKind(), obj.GetNamespace(), obj.GetName(), err)
			}
			// A fresh object: the apply creates it from the render
			// alone.
			continue
		}
		for _, path := range refusedSpecPaths {
			if _, found, err := unstructured.NestedFieldNoCopy(live.Object, strings.Split(path, ".")...); err != nil {
				return fmt.Errorf("reading the live Infinispan %s/%s's %s: %w", live.GetNamespace(), live.GetName(), path, err)
			} else if found {
				return errors.New(retainedRefusal(live, path))
			}
		}
	}
	return nil
}

// retainedRefusal names one refused path retained on a live object a
// run is about to apply onto, with the remedy.
func retainedRefusal(obj *unstructured.Unstructured, path string) string {
	return fmt.Sprintf("the live %s %s/%s carries %s — %s; a field this run does not render survives its server-side apply, so every wait would report well-formed beside it — have whoever manages the field remove it in place and re-run this example, or start from a clean disposable demo cluster (kind-ocp delete removes the whole demo and its ephemeral data)",
		obj.GetKind(), obj.GetNamespace(), obj.GetName(), path, imageOverrideReason)
}

// infinispanGVR is the workload's custom resource, read through the
// dynamic client: the kind has no typed Go type in this module.
var infinispanGVR = schema.GroupVersionResource{
	Group: "infinispan.org", Version: "v1", Resource: "infinispans",
}
