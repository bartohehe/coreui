package kube

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"

	"github.com/bartohehe/coreui/internal/store"
)

// Store implements store.Store with the Kubernetes API.
type Store struct {
	client     kubernetes.Interface
	namespace  string
	configMap  string
	deployment string
}

// New returns a store for one CoreDNS deployment. It takes the interface
// instead of the concrete client so that tests can pass a fake one.
func New(client kubernetes.Interface, namespace, configMap, deployment string) *Store {
	return &Store{client: client, namespace: namespace, configMap: configMap, deployment: deployment}
}

// ConfigMap implements store.Store.
func (s *Store) ConfigMap(ctx context.Context) (store.ConfigMap, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	cm, err := s.get(ctx)
	if err != nil {
		return store.ConfigMap{}, err
	}
	return convertConfigMap(cm), nil
}

func (s *Store) get(ctx context.Context) (*corev1.ConfigMap, error) {
	cm, err := s.client.CoreV1().ConfigMaps(s.namespace).Get(ctx, s.configMap, metav1.GetOptions{})
	if err != nil {
		return nil, translate("ConfigMap "+s.namespace+"/"+s.configMap, err)
	}
	return cm, nil
}

// UpdateConfigMap implements store.Store.
//
// It reads the whole object and writes it back with one key changed, so all
// other keys, labels and annotations stay as they are. Two checks protect
// against lost updates: the comparison below catches changes made while the
// user was editing, and the API server catches one made between this Get and
// Update, because the object still carries its resourceVersion.
func (s *Store) UpdateConfigMap(ctx context.Context, resourceVersion, key, value string) (store.ConfigMap, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	cm, err := s.get(ctx)
	if err != nil {
		return store.ConfigMap{}, err
	}
	if cm.ResourceVersion != resourceVersion {
		return store.ConfigMap{}, store.ErrConflict
	}
	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	cm.Data[key] = value
	updated, err := s.client.CoreV1().ConfigMaps(s.namespace).Update(ctx, cm, metav1.UpdateOptions{FieldManager: userAgent})
	if err != nil {
		return store.ConfigMap{}, translate("update ConfigMap "+s.namespace+"/"+s.configMap, err)
	}
	return convertConfigMap(updated), nil
}

func convertConfigMap(cm *corev1.ConfigMap) store.ConfigMap {
	return store.ConfigMap{
		ResourceVersion: cm.ResourceVersion,
		Data:            cm.Data,
		Labels:          cm.Labels,
		Annotations:     cm.Annotations,
	}
}

// Pods implements store.Store. The deployment's own selector decides which
// pods belong to it, so the panel needs no label configuration.
func (s *Store) Pods(ctx context.Context) ([]store.Pod, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	dep, err := s.client.AppsV1().Deployments(s.namespace).Get(ctx, s.deployment, metav1.GetOptions{})
	if err != nil {
		return nil, translate("Deployment "+s.namespace+"/"+s.deployment, err)
	}
	selector, err := metav1.LabelSelectorAsSelector(dep.Spec.Selector)
	if err != nil {
		return nil, fmt.Errorf("selector of Deployment %s: %w", s.deployment, err)
	}
	list, err := s.client.CoreV1().Pods(s.namespace).List(ctx, metav1.ListOptions{LabelSelector: selector.String()})
	if err != nil {
		return nil, translate("pods in "+s.namespace, err)
	}
	pods := make([]store.Pod, 0, len(list.Items))
	for i := range list.Items {
		pods = append(pods, convertPod(&list.Items[i]))
	}
	return pods, nil
}

// Restart implements store.Store. Kubernetes has no restart operation:
// "kubectl rollout restart" changes this annotation in the pod template, and
// the deployment replaces its pods because the template is different.
func (s *Store) Restart(ctx context.Context, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	patch := fmt.Sprintf(`{"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":%q}}}}}`,
		now.Format(time.RFC3339))
	_, err := s.client.AppsV1().Deployments(s.namespace).Patch(ctx, s.deployment,
		types.StrategicMergePatchType, []byte(patch), metav1.PatchOptions{FieldManager: userAgent})
	if err != nil {
		return translate("restart Deployment "+s.namespace+"/"+s.deployment, err)
	}
	return nil
}

func convertPod(p *corev1.Pod) store.Pod {
	out := store.Pod{
		Name:    p.Name,
		Node:    p.Spec.NodeName,
		IP:      p.Status.PodIP,
		Phase:   string(p.Status.Phase),
		Created: p.CreationTimestamp.Time,
	}
	if len(p.Spec.Containers) > 0 {
		out.Container = p.Spec.Containers[0].Name
		out.Image = p.Spec.Containers[0].Image
	}
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodReady {
			out.Ready = c.Status == corev1.ConditionTrue
		}
	}
	out.Stopping = p.DeletionTimestamp != nil
	for _, c := range p.Status.ContainerStatuses {
		out.Restarts += int(c.RestartCount)
		if w := c.State.Waiting; w != nil && out.Reason == "" {
			out.Reason = w.Reason
		}
	}
	return out
}

// translate maps API errors to the errors of the store package and says
// which object the call was about. %w is used twice: errors.Is then finds
// both the general error and the original.
func translate(what string, err error) error {
	switch {
	case apierrors.IsConflict(err):
		return fmt.Errorf("%s: %w: %w", what, store.ErrConflict, err)
	case apierrors.IsNotFound(err):
		return fmt.Errorf("%s: %w: %w", what, store.ErrNotFound, err)
	case apierrors.IsForbidden(err), apierrors.IsUnauthorized(err):
		return fmt.Errorf("%s: %w: %w", what, store.ErrForbidden, err)
	default:
		return fmt.Errorf("%s: %w", what, err)
	}
}
