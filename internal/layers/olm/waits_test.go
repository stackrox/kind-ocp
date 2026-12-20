package olm

import (
	"context"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

// rolledOutDeployment builds a Deployment kube.DeploymentRolledOut
// accepts.
func rolledOutDeployment(name, image string) *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: operatorNamespace, Generation: 1},
		Spec: appsv1.DeploymentSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: name, Image: image}}},
			},
		},
		Status: appsv1.DeploymentStatus{
			ObservedGeneration: 1,
			UpdatedReplicas:    1,
			AvailableReplicas:  1,
			Replicas:           1,
		},
	}
}

func TestWaitOperatorRollouts(t *testing.T) {
	// Same digest, different host and repository: a wait that regressed
	// to digest-only equality would pass the old-image subtest below.
	mirror := "registry.example.com/mirror/olm@sha256:" + refDigest(DefaultOperatorImage)
	seed := func(extra ...*appsv1.Deployment) *fake.Clientset {
		objs := []runtime.Object{
			rolledOutDeployment(olmOperatorDeployment, mirror),
			rolledOutDeployment(catalogDeployment, mirror),
		}
		for _, d := range extra {
			objs = append(objs, d)
		}
		return fake.NewSimpleClientset(objs...)
	}

	t.Run("without the mirror the package server is not waited on", func(t *testing.T) {
		// No packageserver exists: an unconditional wait would fail here.
		if err := waitOperatorRollouts(context.Background(), seed(), "", 150*time.Millisecond); err != nil {
			t.Fatalf("waitOperatorRollouts(no mirror) = %v, want nil", err)
		}
	})

	t.Run("with the mirror a ready package server on the old image does not pass", func(t *testing.T) {
		err := waitOperatorRollouts(context.Background(),
			seed(rolledOutDeployment(packageServerDeployment, DefaultOperatorImage)), mirror, 150*time.Millisecond)
		if err == nil {
			t.Fatal("waitOperatorRollouts(old image) = nil, want the wait to hold for the mirror image")
		}
		for _, substr := range []string{
			"did not roll out with the configured operatorImage",
			"runs an image other than the configured operatorImage",
		} {
			if !strings.Contains(err.Error(), substr) {
				t.Errorf("error %q does not mention %q", err, substr)
			}
		}
	})

	t.Run("with the mirror the re-rendered package server passes", func(t *testing.T) {
		err := waitOperatorRollouts(context.Background(),
			seed(rolledOutDeployment(packageServerDeployment, mirror)), mirror, 150*time.Millisecond)
		if err != nil {
			t.Fatalf("waitOperatorRollouts(mirror image) = %v, want nil", err)
		}
	})
}
