package failures

import (
	"bytes"
	"os"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"
	clienttesting "k8s.io/client-go/testing"

	"github.com/culprit/culprit/internal/collect"
	"github.com/culprit/culprit/internal/diagnose"
)

// Load the same objects used in the lab. Only the scheduler and kubelet
// observations are simulated. Collect must discover the dependencies itself.
func scenario(t *testing.T, name, state string) *fake.Clientset {
	t.Helper()
	data, err := os.ReadFile(name + ".yaml")
	if err != nil {
		t.Fatal(err)
	}
	decoder := serializer.NewCodecFactory(scheme.Scheme, serializer.EnableStrict).UniversalDeserializer()
	objects := []runtime.Object{
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "worker"}},
		&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "default", Namespace: "lab"}},
	}
	for _, doc := range bytes.Split(data, []byte("\n---")) {
		obj, _, err := decoder.Decode(doc, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		switch v := obj.(type) {
		case *corev1.ConfigMap:
			v.Namespace = "lab"
		case *corev1.Pod:
			v.Namespace = "lab"
			v.Status.Phase = corev1.PodPending
			if state == "Unschedulable" {
				v.Status.Conditions = []corev1.PodCondition{{
					Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: state,
				}}
				break
			}
			v.Spec.NodeName = "worker"
			status := corev1.ContainerStatus{Name: v.Spec.Containers[0].Name}
			if state == "Running" {
				v.Status.Phase = corev1.PodRunning
				status.State.Running = &corev1.ContainerStateRunning{}
			} else {
				status.State.Waiting = &corev1.ContainerStateWaiting{Reason: state}
			}
			v.Status.ContainerStatuses = []corev1.ContainerStatus{status}
		default:
			t.Fatalf("unexpected resource %T", obj)
		}
		objects = append(objects, obj)
	}
	return fake.NewSimpleClientset(objects...)
}

func TestConfigKeyAccessDenied(t *testing.T) {
	client := scenario(t, "config-key", "CreateContainerConfigError")
	client.PrependReactor("get", "configmaps", func(a clienttesting.Action) (bool, runtime.Object, error) {
		name := a.(clienttesting.GetAction).GetName()
		return true, nil, apierrors.NewForbidden(a.GetResource().GroupResource(), name, nil)
	})
	snap, err := collect.New(client).Collect(t.Context(), "lab", "config-key")
	if err != nil {
		t.Fatal(err)
	}
	d := diagnose.Diagnose(snap)
	if len(d.Incomplete) != 1 || !strings.Contains(d.Incomplete[0], "access denied") ||
		len(d.RootCauses) != 0 || len(d.Findings) != 1 || d.Findings[0].Kind != diagnose.Symptom {
		t.Fatalf("denied reads should leave the cause unknown: %s", d)
	}
}

func TestFailureExamples(t *testing.T) {
	for _, tc := range []struct{ pod, state, root, detail string }{
		{"config-key", "CreateContainerConfigError", "ConfigMap lab/culprit-settings", `has no key "mode"`},
		{"config-mount", "ContainerCreating", "ConfigMap lab/culprit-missing-settings", "doesn't exist"},
		{"missing-claim", "Unschedulable", "PersistentVolumeClaim lab/culprit-missing-data", "doesn't exist"},
		{"readiness", "Running", "", "running but not ready"},
	} {
		t.Run(tc.pod, func(t *testing.T) {
			client := scenario(t, tc.pod, tc.state)
			snap, err := collect.New(client).Collect(t.Context(), "lab", tc.pod)
			if err != nil {
				t.Fatal(err)
			}
			d := diagnose.Diagnose(snap)
			if d.Healthy || len(d.Incomplete) > 0 || !strings.Contains(d.String(), tc.detail) {
				t.Fatalf("unexpected diagnosis: %s", d)
			}
			if tc.root == "" {
				if len(d.RootCauses) != 0 || len(d.Findings) != 1 || d.Findings[0].Kind != diagnose.Symptom {
					t.Fatalf("expected only a symptom: %s", d)
				}
				return
			}
			if len(d.RootCauses) != 1 || len(d.Findings) != 2 || d.Findings[1].Object != tc.root ||
				d.Findings[0].CausedBy != d.RootCauses[0] || d.Findings[1].Fix == "" {
				t.Fatalf("expected a chain ending at %s: %s", tc.root, d)
			}
		})
	}
}
