# AegisCloud operator

A small Kubernetes operator in Go that audits the Deployments of a namespace against a security baseline and corrects the settings that are safe to correct.

```yaml
apiVersion: security.aegiscloud.dev/v1alpha1
kind: SecurityBaseline
metadata:
  name: default
  namespace: demo
spec:
  mode: Enforce   # Audit (default) only reports
  exclude: []     # Deployments to ignore
```

```text
$ kubectl get securitybaselines -A
NAMESPACE   NAME      MODE      WORKLOADS   COMPLIANT   VIOLATIONS
aegis       aegis     Audit     3           3           0
demo        default   Enforce   1           0           3
```

## Rules

| Rule | Corrected in Enforce mode |
| --- | --- |
| `privilege-escalation` | Yes, unless the container is privileged or adds `SYS_ADMIN` |
| `seccomp-profile` | Yes when absent; an explicit `Unconfined` is only reported |
| `run-as-non-root`, `drop-all-capabilities`, `privileged-container` | No: could break the application |
| `mutable-image-tag`, `memory-limit` | No: only the owner knows the right value |

## How it works

1. It watches the `SecurityBaseline` and `Deployment` objects, and also runs a full pass every 5 minutes.
2. Each pass starts from the current state of the cluster, so a missed event has no lasting effect.
3. Corrections are strategic merge patches that carry the `resourceVersion` read before: the API server refuses them if the object changed in between, and the pass is retried.
4. Results go to the object status, to Kubernetes events and to `/metrics`.

It uses only the Go standard library: the REST calls and the watch are explicit in `kube.go`. A larger operator should use `controller-runtime`, which adds caching, work queues and leader election.

## Limits

* Deployments only, one replica, no leader election.
* If a GitOps tool manages the Deployment and sets an insecure value itself, both would keep changing it: use `Audit` there and fix the manifest in Git.
* One `SecurityBaseline` per namespace: metrics are grouped by namespace.

## Test

```bash
go test -race -cover ./...
```
