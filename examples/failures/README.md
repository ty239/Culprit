# Investigate four pod failures

Start from the repository root. Run the examples offline first.

```powershell
go test ./examples/failures -v
```

The tests load these YAML files into a fake Kubernetes client, supply the
expected pod status and run the real collector and diagnostic rules. They
also deny a ConfigMap read to check that an unreadable key stays unknown.
Use the live exercise to check the status Kubernetes actually produces.

| Pod | Look for in Kubernetes | What Culprit should report |
|---|---|---|
| [config-key](config-key.yaml) | `CreateContainerConfigError` | ConfigMap `culprit-settings` exists but lacks the required `mode` key. |
| [config-mount](config-mount.yaml) | `ContainerCreating` and a `FailedMount` event | The volume references a missing ConfigMap named `culprit-missing-settings`. |
| [missing-claim](missing-claim.yaml) | `PodScheduled=False` | The PVC `culprit-missing-data` is absent. No disk is requested by these manifests. |
| [readiness](readiness.yaml) | `Running`, `0/1` ready and an HTTP 404 probe event | The container is running but unready. Culprit reports the symptom without claiming a confirmed cause. |

## Optional Kind exercise

Use a disposable cluster from [kind.yaml](../../kind.yaml). Check that the
context is `kind-culprit-lab` before continuing. Use a fresh namespace so
existing ConfigMaps and claims cannot accidentally satisfy the examples.

```powershell
$cfg = './bin/culprit-lab.config'
kubectl --kubeconfig $cfg config current-context
```

Deploy the examples and wait for the statuses above. The worker nodes need
access to the Python image. An image pull failure can mask the intended case.

```powershell
$ns = 'culprit-examples'
kubectl --kubeconfig $cfg create namespace $ns
kubectl --kubeconfig $cfg -n $ns apply -f examples/failures/
kubectl --kubeconfig $cfg -n $ns get pods
```

Pick a name from the table. Read the Kubernetes events first, predict the
cause, then compare the diagnosis with the raw evidence.

```powershell
$pod = 'config-key'
kubectl --kubeconfig $cfg -n $ns describe pod $pod
go run ./cmd/kubectl-culprit --kubeconfig $cfg -n $ns $pod
go run ./cmd/kubectl-culprit --kubeconfig $cfg -n $ns $pod -o snapshot
```

For `config-key`, compare the requested key with the keys that actually exist.
For `readiness`, check the restart count. A failed readiness probe leaves
the process running.

Remove the example resources when finished. This leaves the namespace in place.

```powershell
kubectl --kubeconfig $cfg -n $ns delete -f examples/failures/ --ignore-not-found
```
