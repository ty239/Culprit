# Culprit

Culprit traces Kubernetes failures back to their root cause by following the `causedBy` chain through events, resource states, and scheduler messages.

## How it works

Each finding in a diagnosis is linked to the finding that caused it. Culprit walks that chain from the visible symptom to the terminal node — the root cause.

![Causal chain from symptom to root cause](docs/causal-chain.svg)

- **Symptom** — what you see first (e.g. a pod stuck in `Pending`)
- **Intermediate cause** — a resource that failed to satisfy the pod's requirements (e.g. a PVC that was never bound)
- **Root cause** — the terminal node where the chain ends (e.g. the StorageClass the PVC asks for doesn't exist)

Each node is backed by an evidence record (`ev-N`) that points to the raw Kubernetes event or resource status that supports the finding.

## Usage

```powershell
go build -o kubectl-culprit.exe ./cmd/kubectl-culprit

kubectl-culprit storage-api                      # the chain, symptom to root cause
kubectl-culprit storage-api -o json              # the diagnosis as JSON
kubectl-culprit storage-api -o html > r.html     # a report page: what's broken, why, how to fix
kubectl-culprit storage-api -o snapshot > s.json # only collect the evidence
kubectl-culprit --from s.json                    # diagnose a saved snapshot, no cluster needed
```

With `kubectl-culprit` on your `PATH`, it also runs as `kubectl culprit POD`.

It works in two steps: **collect** reads the pod and everything it depends on into a snapshot
(read-only), then **diagnose** follows the chain using only that snapshot.

## Test bench (web UI)

`culprit-ui` is a local page for trying Culprit: pick a pod in the live cluster, one of the
saved test snapshots, or drop a snapshot file, and see the report, the chain, and the raw JSON.
It listens on `127.0.0.1` only and, like the CLI, only reads from the cluster.

```powershell
cd web; npm install; npm run build; cd ..   # builds the React app into internal/ui/dist/app
go build -o culprit-ui.exe ./cmd/culprit-ui  # embeds it in the binary
culprit-ui                                   # http://127.0.0.1:8080
```

It takes the same cluster flags as kubectl (`--context`, `-n`, ...), plus `--port` and
`--snapshots DIR` (default `internal/diagnose/testdata`).

To work on the page with hot reload, keep `culprit-ui` running and run `npm run dev` in `web/`:
Vite serves the page and sends `/api` to port 8080.

## Docs

| Document | Description |
|---|---|
| [Collect requirements](docs/collect-requirements.md) | What the collect step gathers, and its rules |
| [Diagnose requirements](docs/diagnose-requirements.md) | The finding format and the rules that follow each chain |
| [Broken pods evidence](broken-pods-evidence.md) | How to prove each test pod's failure by hand |
| [More failure examples](examples/failures/README.md) | Compare missing keys, failed mounts, missing claims and readiness failures offline or on Kind |
| [Causal chain diagram](docs/causal-chain.svg) | The `storage-api` diagnosis, from symptom to root cause |
