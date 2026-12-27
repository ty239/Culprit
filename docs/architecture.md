# How Culprit explains a failing pod

Start with one question. **If Kubernetes says a pod is Pending, how can Culprit tell you which resource to fix?**

This walkthrough follows a real example from the repository. You can run it on your laptop with Go and the project dependencies. You don't need a cluster or an AWS account.

## 1. See the result first

Open PowerShell in the `Culprit` folder, where `go.mod` lives. Run all commands in this guide from there.

```powershell
$sample = 'internal/diagnose/testdata/storage-api.json'
go run ./cmd/kubectl-culprit --from $sample
```

The pod needs a disk. It requests one through a **PersistentVolumeClaim (PVC)** named `storage-api-data`. The claim specifies a **StorageClass** named `fast-ssd`, which tells Kubernetes how to provision the disk. That class is missing.

![The storage-api pod is Pending because its claim is unbound and the requested StorageClass is missing](causal-chain.svg)

Try reading the diagram in both directions. Starting at the pod tells you how to investigate. Starting at the missing class explains why the pod is stuck.

## 2. Follow the data through the application

```text
                  CLI                         Browser
                   |                             |
                   |                       React + Go API
                   |                             |
                   +---------- choose input -----+
                                  |
              +-------------------+-------------------+
              |                                       |
          Live pod                               Saved JSON
              |                                       |
       cluster.Connect()                              |
              |                                       |
      Collector.Collect()                       Decode file
              |                                       |
              +-------------> Snapshot <--------------+
                                  |
                                  +----> CLI -o snapshot stops here
                                  |
                              Diagnose()
                                  |
                              Diagnosis
                                  |
                      Text, JSON or HTML report
```

**A snapshot records what Culprit could observe. A diagnosis explains what those observations mean.** Both can be JSON, so check which one you're looking at.

| What you want | CLI option | What to look for |
|---|---|---|
| Save a case for later investigation | `-o snapshot` | Pod, logs, events, resource states and read errors |
| Inspect the reasoning | `-o json` | Findings, evidence and root cause IDs |
| Read the chain in a terminal | Default text output | Summaries and suggested fixes |
| Open a report in a browser | `-o html` | A report built from the diagnosis and snapshot |

The [CLI entry point](../cmd/kubectl-culprit/main.go) makes the choice inside `newRootCmd`. Find `RunE` and trace the `from != ""` branch. The command you just ran calls `readSnapshot` and skips the entire live branch. That's why you can replay the same case after a cluster is gone.

## 3. Trace the proof for storage-api

Open the [saved input](../internal/diagnose/testdata/storage-api.json) beside the diagnosis. This command shows the parts of the output you'll need.

```powershell
$result = go run ./cmd/kubectl-culprit --from $sample -o json | ConvertFrom-Json
$result.findings | Format-Table id, kind, object, causedBy, evidence
$result.evidence | Format-List id, source, value
$result.rootCauses
```

| Finding | What Culprit concludes | Evidence from the snapshot | Follow `causedBy` |
|---|---|---|---|
| `f-1` symptom | The scheduler can't place the pod | `ev-1` says the pod has an unbound immediate claim | `f-2` |
| `f-2` cause | The claim is waiting for a disk | `ev-2` shows its phase is `Pending` | `f-3` |
| `f-3` root cause | The requested class is missing | `ev-3` names `fast-ssd` and `ev-4` confirms its state is `missing` | End |

Notice why the last row needs two facts. The claim tells us which class to look up. Only the lookup tells us whether that class exists.

### Read these functions in order

1. [Diagnose](../internal/diagnose/diagnose.go) creates the result, copies read failures into `Incomplete`, derives the display status and calls `scheduling()`. It checks for eviction before running the container and failed-pod rules.
2. [scheduling](../internal/diagnose/scheduling.go) checks whether the pod's `PodScheduled` condition is false. It tries storage, resource capacity and placement rules in that order. The first rule to return any links wins for this symptom, even if its explanation is incomplete.
3. [storageCause](../internal/diagnose/scheduling.go) follows the pending claim to its class. The `snapshot.Missing` branch returns two links and `true`. That boolean tells the builder it has enough evidence to identify a root cause.
4. [builder.ev and builder.add](../internal/diagnose/diagnose.go) turn facts and links into the output above. `ev` reuses an evidence ID when the source and value match. `add` assigns finding IDs, connects them with `CausedBy` and records confirmed root causes in `RootCauses`.

**A chain can end before Culprit knows the root cause.** An empty `causedBy` means there is no next link. Check `kind` and `rootCauses` to see whether the last link actually identifies a fix.

## 4. Try changing one fact

What would happen if Culprit couldn't read the StorageClass? Predict the last finding before running this experiment. It changes a temporary copy and leaves the original fixture untouched.

```powershell
$copy = Get-Content -Raw $sample | ConvertFrom-Json
$copy.storageClasses[0].state = 'unreadable'
$tempFile = New-TemporaryFile
try {
    $json = $copy | ConvertTo-Json -Depth 100
    [IO.File]::WriteAllText($tempFile.FullName, $json)
    $changed = go run ./cmd/kubectl-culprit --from $tempFile.FullName -o json | ConvertFrom-Json
    $changed.findings | Format-Table id, kind, object, causedBy
    $changed.rootCauses.Count
} finally {
    Remove-Item -LiteralPath $tempFile.FullName
}
```

Expect two findings and **zero confirmed root causes**. The claim is still pending. Culprit can no longer prove the class is missing. This exercise changes only the state field. A real failed read also produces an entry in `Snapshot.Errors`.

Now try the opposite question. Can a pending claim be perfectly normal? Read [TestDiagnose_WaitForFirstConsumerIsNotACause](../internal/diagnose/diagnose_test.go). Some classes wait until a node is chosen before provisioning a disk. In that test, the pod's 100-CPU request explains why scheduling failed.

```powershell
go test ./internal/diagnose -run 'StorageAPI|WaitForFirstConsumer|CrashWithoutLogs' -v
```

## 5. Where live evidence comes from

For a live pod, [cluster.Connect](../internal/cluster/connect.go) reads the Kubernetes configuration, selects a context and namespace, and checks that the API server responds. [Collector.Collect](../internal/collect/collect.go) then reads the pod. If that fails, collection stops. If a later read fails, Culprit keeps the other evidence and records the error.

| Question | Where to look |
|---|---|
| What fields can a snapshot hold? | [snapshot.go](../internal/snapshot/snapshot.go) |
| What did the container print? | [pod.go](../internal/collect/pod.go) |
| What events did Kubernetes report? | [events.go](../internal/collect/events.go) |
| Would the pod fit on a node? | [nodes.go](../internal/collect/nodes.go) and [scheduling.go](../internal/diagnose/scheduling.go) |
| Does a referenced Secret or ConfigMap exist? | [refs.go](../internal/collect/refs.go) |
| What happened to the requested disk? | [storage.go](../internal/collect/storage.go) |
| How does Culprit interpret crashes and restarts? | [containers.go](../internal/diagnose/containers.go) |

### Where AWS EKS would fit

In a future EKS test, Culprit can run on your laptop. Your Kubernetes context points to the EKS API server. The live collector reads the resources your identity can access. The same Go rules then analyze the snapshot locally.

A useful first comparison is to capture the same failing pod locally and on EKS. Compare the scheduler condition, claim state, StorageClass state and read errors before comparing the conclusions. If the conclusions differ, those fields help you tell whether the cluster behaved differently or a rule missed evidence. Review logs and pod configuration for sensitive values before sharing snapshots.

## 6. Follow a click in the web UI

Open [App.tsx](../web/src/App.tsx) and [api.ts](../web/src/api.ts). Pick one action and follow its request into the [Go server](../internal/ui/server.go).

| Browser action | HTTP request | Go handler |
|---|---|---|
| Select a live pod for collection | `POST /api/collect` | `collect` |
| Open a saved example | `GET /api/snapshots/{name}` | `savedSnapshot` |
| Drop a snapshot file | `POST /api/diagnose` | `diagnoseFile` |

All three paths reach `newResult`, which calls the same `Diagnose` function as the CLI. It packages the snapshot, diagnosis, text and HTML report for [ResultView.tsx](../web/src/components/ResultView.tsx).

## 7. Check your understanding

Close the guide and try to explain these three cases aloud.

- **A fact is absent from the snapshot.** Which collector would you inspect first?
- **The fact is present but the explanation is wrong.** Which rule ran first, and what evidence did it use?
- **The JSON is correct but the browser shows the wrong result.** What came back from the API, and how did the component display it?

For a second walkthrough, use [crash-api.json](../internal/diagnose/testdata/crash-api.json). Follow the container logs into [containers.go](../internal/diagnose/containers.go), then read `TestDiagnose_CrashWithoutLogsHasNoRootCause` in the [diagnosis tests](../internal/diagnose/diagnose_test.go). Explain which conclusion becomes impossible when the logs disappear.
