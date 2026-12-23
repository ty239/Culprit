// Types mirror the JSON the Go server sends (internal/ui/server.go and
// internal/diagnose/diagnose.go). Only the fields the page reads are typed.

export type Kind = "symptom" | "cause" | "rootCause";

export interface Finding {
  id: string;
  kind: Kind;
  object: string;
  summary: string;
  causedBy?: string;
  evidence: string[];
  fix?: string;
}

export interface Evidence {
  id: string;
  source: string;
  value: string;
}

export interface Diagnosis {
  namespace: string;
  podName: string;
  status: string;
  healthy: boolean;
  findings: Finding[];
  evidence: Evidence[];
  rootCauses: string[];
  incomplete?: string[];
}

// The snapshot is shown and saved as-is, so only a few fields are typed.
export interface Snapshot {
  collectedAt: string;
  context?: string;
  namespace: string;
  podName: string;
  [field: string]: unknown;
}

export type Source = "live" | "saved" | "file";

export interface Result {
  source: Source;
  label: string;
  snapshot: Snapshot;
  diagnosis: Diagnosis;
  text: string;
  report: string;
}

export interface ClusterInfo {
  connected: boolean;
  context?: string;
  server?: string;
  version?: string;
  namespace?: string;
  error?: string;
}

export interface PodSummary {
  name: string;
  status: string;
  healthy: boolean;
  ready: string;
  restarts: number;
  created: string;
}

export interface SavedSnapshot {
  name: string;
  pod: string;
  status: string;
  healthy: boolean;
}

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, init);
  let body: unknown;
  try {
    body = await res.json();
  } catch {
    body = { error: `${res.status} ${res.statusText}` };
  }
  if (!res.ok) {
    const message = (body as { error?: string }).error ?? res.statusText;
    throw new Error(message);
  }
  return body as T;
}

export const api = {
  cluster: () => call<ClusterInfo>("/api/cluster"),

  pods: (namespace: string) =>
    call<{ namespace: string; pods: PodSummary[] }>(
      `/api/pods?namespace=${encodeURIComponent(namespace)}`,
    ),

  collect: (namespace: string, pod: string) =>
    call<Result>("/api/collect", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ namespace, pod }),
    }),

  snapshots: () =>
    call<{ dir: string; snapshots: SavedSnapshot[] }>("/api/snapshots"),

  saved: (name: string) =>
    call<Result>(`/api/snapshots/${encodeURIComponent(name)}`),

  diagnoseFile: async (file: File) =>
    call<Result>(`/api/diagnose?name=${encodeURIComponent(file.name)}`, {
      method: "POST",
      body: await file.text(),
    }),
};
