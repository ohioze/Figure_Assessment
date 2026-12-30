package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
)

// Workload identifies a controller that can be rolled out again.
type Workload struct {
	Kind, Namespace, Name string
}

func (w Workload) String() string {
	return fmt.Sprintf("%s %s/%s", strings.ToLower(w.Kind), w.Namespace, w.Name)
}

// RestartMatching restarts, once each, the workloads that own pods whose name
// contains match. It keeps going when one workload fails and returns every
// error together with the workloads that were restarted.
func RestartMatching(ctx context.Context, client kubernetes.Interface, namespace, match string, dryRun bool) ([]Workload, error) {
	pods, err := client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("listing pods: %w", err)
	}

	var done []Workload
	var errs []error
	seen := map[Workload]bool{}

	for _, pod := range pods.Items {
		if !strings.Contains(pod.Name, match) {
			continue
		}
		w, ok, err := ownerOf(ctx, client, pod.Namespace, metav1.GetControllerOf(&pod))
		if err != nil {
			errs = append(errs, fmt.Errorf("finding the owner of pod %s/%s: %w", pod.Namespace, pod.Name, err))
			continue
		}
		if !ok {
			errs = append(errs, fmt.Errorf("pod %s/%s has no Deployment, StatefulSet or DaemonSet to restart", pod.Namespace, pod.Name))
			continue
		}
		if seen[w] {
			continue
		}
		seen[w] = true
		if !dryRun {
			if err := restart(ctx, client, w); err != nil {
				errs = append(errs, fmt.Errorf("restarting %s: %w", w, err))
				continue
			}
		}
		done = append(done, w)
	}
	return done, errors.Join(errs...)
}

// ownerOf walks from a pod's controller to the workload that can be restarted.
// A Deployment's pods are owned by a ReplicaSet, so that case needs one more step.
func ownerOf(ctx context.Context, client kubernetes.Interface, namespace string, ref *metav1.OwnerReference) (Workload, bool, error) {
	if ref == nil {
		return Workload{}, false, nil
	}
	switch ref.Kind {
	case "Deployment", "StatefulSet", "DaemonSet":
		return Workload{Kind: ref.Kind, Namespace: namespace, Name: ref.Name}, true, nil
	case "ReplicaSet":
		rs, err := client.AppsV1().ReplicaSets(namespace).Get(ctx, ref.Name, metav1.GetOptions{})
		if err != nil {
			return Workload{}, false, err
		}
		return ownerOf(ctx, client, namespace, metav1.GetControllerOf(rs))
	}
	return Workload{}, false, nil
}

// restart sets the same annotation as `kubectl rollout restart`, so the
// controller replaces the pods under the workload's own update strategy.
func restart(ctx context.Context, client kubernetes.Interface, w Workload) error {
	patch := []byte(fmt.Sprintf(
		`{"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":%q}}}}}`,
		time.Now().Format(time.RFC3339)))
	opts := metav1.PatchOptions{FieldManager: "redeploy"}
	apps := client.AppsV1()

	var err error
	switch w.Kind {
	case "Deployment":
		_, err = apps.Deployments(w.Namespace).Patch(ctx, w.Name, types.StrategicMergePatchType, patch, opts)
	case "StatefulSet":
		_, err = apps.StatefulSets(w.Namespace).Patch(ctx, w.Name, types.StrategicMergePatchType, patch, opts)
	case "DaemonSet":
		_, err = apps.DaemonSets(w.Namespace).Patch(ctx, w.Name, types.StrategicMergePatchType, patch, opts)
	default:
		err = fmt.Errorf("unsupported kind %q", w.Kind)
	}
	return err
}
