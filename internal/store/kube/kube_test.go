package kube

import (
	"errors"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/bartohehe/coreui/internal/store"
)

func object(name string, labels map[string]string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Namespace: "lan-dns", Name: name, ResourceVersion: "7", Labels: labels}
}

func newStore(objects ...runtime.Object) (*Store, *fake.Clientset) {
	client := fake.NewClientset(objects...)
	return New(client, "lan-dns", "coredns-lan", "coredns-lan"), client
}

func configMap() *corev1.ConfigMap {
	return &corev1.ConfigMap{
		ObjectMeta: object("coredns-lan", map[string]string{"keep": "me"}),
		Data:       map[string]string{"Corefile": "old", "db.a": "untouched"},
	}
}

func TestUpdateConfigMapChangesOneKey(t *testing.T) {
	s, _ := newStore(configMap())
	got, err := s.UpdateConfigMap(t.Context(), "7", "Corefile", "new")
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["Corefile"] != "new" || got.Data["db.a"] != "untouched" || got.Labels["keep"] != "me" {
		t.Errorf("unexpected result: %+v", got)
	}
}

func TestUpdateConfigMapConflicts(t *testing.T) {
	t.Run("changed while editing", func(t *testing.T) {
		s, client := newStore(configMap())
		if _, err := s.UpdateConfigMap(t.Context(), "6", "Corefile", "new"); !errors.Is(err, store.ErrConflict) {
			t.Errorf("got %v, want ErrConflict", err)
		}
		for _, a := range client.Actions() {
			if a.GetVerb() == "update" {
				t.Error("nothing may be written after a conflict")
			}
		}
	})
	t.Run("changed between get and update", func(t *testing.T) {
		s, client := newStore(configMap())
		client.PrependReactor("update", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewConflict(schema.GroupResource{Resource: "configmaps"}, "coredns-lan", nil)
		})
		if _, err := s.UpdateConfigMap(t.Context(), "7", "Corefile", "new"); !errors.Is(err, store.ErrConflict) {
			t.Errorf("got %v, want ErrConflict", err)
		}
	})
}

func TestErrorsAreTranslated(t *testing.T) {
	s, client := newStore()
	if _, err := s.ConfigMap(t.Context()); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("missing ConfigMap: got %v", err)
	}
	client.PrependReactor("get", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "deployments"}, "coredns-lan", nil)
	})
	if _, err := s.Pods(t.Context()); !errors.Is(err, store.ErrForbidden) {
		t.Errorf("forbidden Deployment: got %v", err)
	}
}

func TestPodsFollowTheDeploymentSelector(t *testing.T) {
	labels := map[string]string{"app": "coredns-lan"}
	pod := &corev1.Pod{
		ObjectMeta: object("coredns-lan-abc", labels),
		Spec:       corev1.PodSpec{NodeName: "m920q", Containers: []corev1.Container{{Image: "coredns/coredns:1.15.0"}}},
		Status: corev1.PodStatus{
			Phase:             corev1.PodRunning,
			Conditions:        []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}},
			ContainerStatuses: []corev1.ContainerStatus{{RestartCount: 3, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}},
		},
	}
	other := &corev1.Pod{ObjectMeta: object("other", map[string]string{"app": "other"})}
	dep := &appsv1.Deployment{
		ObjectMeta: object("coredns-lan", nil),
		Spec:       appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: labels}},
	}
	s, _ := newStore(dep, pod, other)
	pods, err := s.Pods(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(pods) != 1 {
		t.Fatalf("got %d pods, want 1", len(pods))
	}
	if p := pods[0]; !p.Ready || p.Restarts != 3 || p.Reason != "CrashLoopBackOff" || p.Stopping || p.Node != "m920q" || p.Image != "coredns/coredns:1.15.0" {
		t.Errorf("unexpected pod: %+v", p)
	}
}

func TestRestartChangesOnlyThePodTemplate(t *testing.T) {
	dep := &appsv1.Deployment{ObjectMeta: object("coredns-lan", map[string]string{"keep": "me"})}
	dep.Spec.Template.Annotations = map[string]string{"keep": "me"}
	s, client := newStore(dep)
	if err := s.Restart(t.Context(), time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	got, err := client.AppsV1().Deployments("lan-dns").Get(t.Context(), "coredns-lan", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	a := got.Spec.Template.Annotations
	if a["kubectl.kubernetes.io/restartedAt"] != "2026-12-21T12:00:00Z" || a["keep"] != "me" || got.Labels["keep"] != "me" {
		t.Errorf("labels %v, template annotations %v", got.Labels, a)
	}
}
