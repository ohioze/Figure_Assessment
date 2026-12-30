# Kubernetes rollout restart tool

A small Go command that gracefully restarts every workload that owns a pod with a given word in its name. It does what `kubectl rollout restart` does, for many workloads at once.

```console
$ ./redeploy -match database -dry-run
would restart deployment data/database-api
would restart statefulset data/database
```

## How it works

1. List the pods, in one namespace or in all of them, and keep those whose name contains the word.
2. Follow each pod to the workload that controls it. A Deployment's pods belong to a ReplicaSet, so the tool looks one level further up.
3. Restart each workload once by setting the `kubectl.kubernetes.io/restartedAt` annotation. Kubernetes then replaces the pods under the workload's own update strategy. No pod is deleted directly.

If one workload fails, the others still restart, and the command exits with an error that names each failure.

## Usage

```bash
go build -o redeploy .
./redeploy -dry-run                  # see what would restart
./redeploy                           # restart workloads with "database" pods
./redeploy -namespace data -match api
```

It uses your kubeconfig (`-kubeconfig`, then `KUBECONFIG`, then `~/.kube/config`).

## Tests

`go test ./...` runs against a fake cluster, so no Kubernetes is needed. CI checks formatting, `go vet`, the tests and the build on every pull request.

## Background

This began in 2024 as a skills assessment, kept in [ASSESSMENT.md](ASSESSMENT.md). The first version did not find Deployments, because it did not look past their ReplicaSets. This version fixes that and adds tests, a dry run and CI. The corrected manifest from the same assessment is in [k8s/nginx.yaml](k8s/nginx.yaml).
