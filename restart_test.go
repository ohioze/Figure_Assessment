package main

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const annotation = "kubectl.kubernetes.io/restartedAt"

func meta(name, ownerKind, owner string) metav1.ObjectMeta {
	m := metav1.ObjectMeta{Name: name, Namespace: "data"}
	if owner != "" {
		yes := true
		m.OwnerReferences = []metav1.OwnerReference{{Kind: ownerKind, Name: owner, Controller: &yes}}
	}
	return m
}

func cluster() *fake.Clientset {
	return fake.NewSimpleClientset(
		&appsv1.Deployment{ObjectMeta: meta("database-api", "", "")},
		&appsv1.ReplicaSet{ObjectMeta: meta("database-api-7c9", "Deployment", "database-api")},
		&corev1.Pod{ObjectMeta: meta("database-api-7c9-a", "ReplicaSet", "database-api-7c9")},
		&corev1.Pod{ObjectMeta: meta("database-api-7c9-b", "ReplicaSet", "database-api-7c9")},
		&appsv1.StatefulSet{ObjectMeta: meta("database", "", "")},
		&corev1.Pod{ObjectMeta: meta("database-0", "StatefulSet", "database")},
		&appsv1.Deployment{ObjectMeta: meta("web", "", "")},
		&appsv1.ReplicaSet{ObjectMeta: meta("web-1", "Deployment", "web")},
		&corev1.Pod{ObjectMeta: meta("web-1-a", "ReplicaSet", "web-1")},
	)
}

func TestRestartsEachOwnerOnce(t *testing.T) {
	ctx, c := context.Background(), cluster()
	got, err := RestartMatching(ctx, c, "", "database", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("restarted %v, want the Deployment and the StatefulSet once each", got)
	}
	d, _ := c.AppsV1().Deployments("data").Get(ctx, "database-api", metav1.GetOptions{})
	if d.Spec.Template.Annotations[annotation] == "" {
		t.Error("the Deployment behind the ReplicaSet was not restarted")
	}
	s, _ := c.AppsV1().StatefulSets("data").Get(ctx, "database", metav1.GetOptions{})
	if s.Spec.Template.Annotations[annotation] == "" {
		t.Error("the StatefulSet was not restarted")
	}
	w, _ := c.AppsV1().Deployments("data").Get(ctx, "web", metav1.GetOptions{})
	if w.Spec.Template.Annotations[annotation] != "" {
		t.Error("a workload that does not match was restarted")
	}
}

func TestDryRunChangesNothing(t *testing.T) {
	ctx, c := context.Background(), cluster()
	got, err := RestartMatching(ctx, c, "data", "database", true)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, a := range c.Actions() {
		if a.GetVerb() == "patch" {
			t.Fatalf("dry run patched %s", a.GetResource().Resource)
		}
	}
}

func TestReportsPodsWithoutAWorkload(t *testing.T) {
	c := fake.NewSimpleClientset(&corev1.Pod{ObjectMeta: meta("database-debug", "", "")})
	got, err := RestartMatching(context.Background(), c, "", "database", false)
	if err == nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want an error and nothing restarted", got, err)
	}
}
