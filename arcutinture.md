# Culprit architecture

Use the [architecture decision notebook](architecture-decisions.md) to compare alternatives and record your reasoning as you read.

## Why Culprit exists

**Culprit helps engineers debug Kubernetes failures in plain English without sending company logs or configuration to an external AI service.**

When an application goes down, the engineer on call may have to piece together a pod's status, earlier logs and cluster events. That takes time, especially for someone new to Kubernetes. Company policy may also restrict what they can paste into an AI assistant.

Culprit gathers the evidence, applies diagnostic rules on the machine running Culprit, and explains what to check next. For example, the saved `user-api` pod shows `ImagePullBackOff`. In plain English, Kubernetes couldn't download the image needed to start the application. The registry message leaves two possibilities open. Check that the image name and tag exist, then check whether the cluster has permission to download it.

The business goal is to shorten the time between seeing a failure and knowing what to try next. Teams can measure that by timing how long engineers take to identify a useful next step on the same set of incidents with and without Culprit.

### What stays local

- **Scope.** Culprit runs on your machine and investigates a Kubernetes pod you select. It doesn't scan your entire computer.
- **Live access.** Culprit uses your configured Kubernetes API server, which may be remote. It reads cluster data using your existing permissions.
- **Diagnosis.** Built-in Go rules interpret the evidence locally. No prompt or AI account is required. You can also replay a saved snapshot offline.
- **Sensitive data.** Logs and pod settings can contain confidential information. Treat snapshots and reports as sensitive and review them before sharing.

## The two main data structures

Culprit answers a question about one Kubernetes pod. **What went wrong, and what evidence explains it?** The command line and web app share the same Go code for gathering evidence and explaining failures.

Start with two Go structs. A struct groups related fields under one name.

| Struct | Question it answers | Examples |
| --- | --- | --- |
| [`snapshot.Snapshot`](internal/snapshot/snapshot.go) | What did Kubernetes report? | Pod state, logs, events, nodes, failed reads |
| [`diagnose.Diagnosis`](internal/diagnose/diagnose.go) | What can Culprit conclude? | Status, findings, supporting evidence, known root causes |

## How the pieces connect

Follow the arrows from either input. The CLI and web server each support both paths.

```mermaid
flowchart TD
    Live["Live pod name"] --> Connect["cluster.Connect"]
    Connect --> Collect["Collector.Collect"]
    Collect --> Snap["Snapshot"]
    File["Saved JSON file"] --> Parse["snapshot.Parse"]
    Parse --> Snap
    Snap -->|CLI -o snapshot| Save["Snapshot JSON"]
    Snap --> Rules["diagnose.Diagnose"]
    Rules --> D["Diagnosis"]
    D --> CLI["CLI text or JSON"]
    D --> HTML["HTML report"]
    Snap --> HTML
    D --> UI["Web result"]
    Snap --> UI
    HTML --> UI
```

The key connection is `d := diagnose.Diagnose(snap)`. The function receives a snapshot and returns a diagnosis. It needs no Kubernetes connection. That lets you replay a failure locally, change a rule, and compare answers using the same evidence.

## First walkthrough — diagnose a saved pod

Run this from the directory containing `go.mod`. You only need Go and the project's dependencies for this walkthrough.

```powershell
go run ./cmd/kubectl-culprit --from internal/diagnose/testdata/user-api.json
```

Keep [user-api.json](internal/diagnose/testdata/user-api.json) open beside the code. Search for the function names below or press **F12** in VS Code to jump to a definition.

1. In [main.go](cmd/kubectl-culprit/main.go), `main()` asks Cobra, the command-line library, to execute the command. Find `RunE`, the function Cobra calls after parsing the arguments.
2. Follow `case from != ""`. The user supplied a file, so `readSnapshot` reads its bytes. [`snapshot.Parse`](internal/snapshot/snapshot.go) decodes the JSON and checks that it contains a pod. The live cluster branch is skipped.
3. Find `diagnose.Diagnose(snap)`. In [diagnose.go](internal/diagnose/diagnose.go), the function creates a diagnosis, records any missing evidence, calculates pod status, and runs the rules.
4. In [containers.go](internal/diagnose/containers.go), follow `containers` → `container` → `imagePull`. Look for the assignment to `pullErr`. This is where the rule chooses which message explains the failure.
5. Return to `RunE`. With the default output format, [`diagnose.Render`](internal/diagnose/render.go) writes the explanation to the terminal.

### Why the image rule checks two places

Kubernetes can report different states for the same image problem. Culprit uses the state to decide where to look for the original error.

| Container state | Where the rule looks | Why |
| --- | --- | --- |
| `ErrImagePull` | The waiting container's message | It can contain the pull error directly. |
| `ImagePullBackOff` | The most recent matching `Failed` event | The current message may only say Kubernetes is waiting to retry. |

Read [`TestDiagnose_UserAPIInBothStates`](internal/diagnose/diagnose_test.go). It changes the waiting state on the saved pod and checks that both cases still point to the same image. Run just that test with the following command.

```powershell
go test ./internal/diagnose -run '^TestDiagnose_UserAPIInBothStates$' -v
```

## What changes for a live pod?

With `kubectl culprit crash-api`, the CLI takes the `default` branch in the input switch. It must build the snapshot before it can run those same rules.

1. [`cluster.Connect`](internal/cluster/connect.go) reads the Kubernetes configuration, resolves the namespace, creates a client and checks that the API server responds.
2. [`collect.New`](internal/collect/collect.go) wraps the client in a collector. Its `Collect` method reads the pod and creates a snapshot.
3. The collector passes that same snapshot to five helpers. Each adds the evidence it can read.

| Helper | Evidence it adds |
| --- | --- |
| [`collectLogs`](internal/collect/pod.go) | Current and previous container logs |
| [`collectEvents`](internal/collect/events.go) | Kubernetes events related to the pod |
| [`collectNodes`](internal/collect/nodes.go) | Node conditions, resources and images |
| [`collectRefs`](internal/collect/refs.go) | References to Secrets, ConfigMaps and service accounts |
| [`collectStorage`](internal/collect/storage.go) | Volume claims, volumes and storage classes |

### Reading the Go

```go
snap, err = collect.New(conn.Client).Collect(cmd.Context(), conn.Namespace, args[0])
if err != nil {
    return err
}
```

Read this from left to right. Create a collector with the client, then ask it to collect evidence using the command's context, namespace and first argument (the pod name). Go lets a function return two values here. The caller stores them in `snap` and `err`. If the error has a value, the caller stops.

Inside `Collect`, calls such as `c.collectEvents(ctx, snap)` have no assignment. The helper receives a `*snapshot.Snapshot`, a pointer to the same snapshot, so the caller sees the events it adds.

**Which failures stop the command?** If Culprit cannot read the pod, collection returns an error. If a supporting read fails, the collector can record it in `snap.Errors` and continue. The diagnosis lists these gaps in `Incomplete`. Check that field before assuming an empty list means Kubernetes had nothing to report.

## How the rules build an explanation

In [`Diagnose`](internal/diagnose/diagnose.go), `b` is a builder that holds the input snapshot and the diagnosis being assembled. This short block controls which groups of rules run.

```go
b.scheduling()
if !b.evicted() {
    b.containers()
    b.failedPod()
}
```

The [scheduling rules](internal/diagnose/scheduling.go) run first. The `!` means “false” here. If the eviction check returns true, Culprit skips the two calls inside the braces. Otherwise it checks containers and pod-level failure.

Each finding describes one step in an explanation. Follow `CausedBy` to the next finding and use the evidence IDs to find the facts behind each step. `RootCauses` contains IDs of findings with a known cause. It can be empty for a healthy pod **or** an unexplained failure. Check `Healthy` to tell those cases apart.

## Where the answer goes

| CLI option | What gets written to standard output |
| --- | --- |
| `-o snapshot` | The collected snapshot. The CLI returns before diagnosis. Use this file with `--from`. |
| `-o json` | The diagnosis. This has a different structure from a replayable snapshot. |
| `-o text` (default) | The explanation formatted by [render.go](internal/diagnose/render.go). |
| `-o html` | A [report](internal/diagnose/html.go) built from both the diagnosis and snapshot. |

The CLI writes connection messages and warnings to standard error. This keeps them out of files created by redirecting standard output. If you add a verbose flag, follow that convention so saved JSON stays readable.

### Web app

[`cmd/culprit-ui`](cmd/culprit-ui/main.go) starts a local HTTP server on `127.0.0.1:8080` by default. The [React app](web/src/App.tsx) uses [api.ts](web/src/api.ts) to call the [Go handlers](internal/ui/server.go).

| Browser action | Request | Go handler |
| --- | --- | --- |
| Check the cluster or list pods | `GET /api/cluster`, `GET /api/pods` | `clusterInfo`, `pods` |
| Diagnose a live pod | `POST /api/collect` | `collect` |
| Browse saved files | `GET /api/snapshots` | `snapshots` |
| Open a saved file | `GET /api/snapshots/{name}` | `savedSnapshot` |
| Upload a snapshot | `POST /api/diagnose` | `diagnoseFile` |

For a full result, follow `writeResult` → `newResult`. The server calls the same `diagnose.Diagnose` as the CLI and returns the snapshot, diagnosis, text and HTML report together.

[Vite](web/vite.config.ts) builds the frontend into `internal/ui/dist/app` for Go to embed in the UI executable. During development, Vite forwards `/api` requests to the running Go server on port 8080.

## How to trace a change yourself

Pick one field, such as `Events`. Find where [the collector](internal/collect/events.go) writes it, inspect its value in [the saved snapshot](internal/diagnose/testdata/user-api.json), then find where [the image rule](internal/diagnose/containers.go) reads it. Use **Shift+F12** in VS Code to find references.

Before changing the rule, predict what happens if the pod says `ImagePullBackOff` and the matching event is missing. Follow `pullErr` down to the code that builds the summary. What can Culprit still say with confidence?
