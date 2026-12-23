import { useCallback, useRef, useState } from "react";
import { api, type Result } from "./api";
import { useCluster } from "./useCluster";
import { LiveCluster } from "./components/LiveCluster";
import { SavedSnapshots } from "./components/SavedSnapshots";
import { FileDrop } from "./components/FileDrop";
import { ResultView } from "./components/ResultView";

// What the main area shows.
type View =
  | { kind: "empty" }
  | { kind: "loading"; text: string }
  | { kind: "error"; title: string; message: string }
  | { kind: "result"; result: Result };

export function App() {
  const cluster = useCluster();
  const [view, setView] = useState<View>({ kind: "empty" });
  // Which sidebar item is selected, e.g. "live:default/crash-api".
  const [selected, setSelected] = useState("");
  // Each open() gets a number, so a slow answer can't replace a newer one.
  const latest = useRef(0);

  const open = useCallback(
    async (key: string, loading: string, errorTitle: string, load: () => Promise<Result>) => {
      const mine = ++latest.current;
      setSelected(key);
      setView({ kind: "loading", text: loading });
      try {
        const result = await load();
        if (mine === latest.current) setView({ kind: "result", result });
      } catch (err) {
        if (mine === latest.current) {
          setView({ kind: "error", title: errorTitle, message: (err as Error).message });
        }
      }
    },
    [],
  );

  const openLive = useCallback(
    (namespace: string, pod: string) =>
      open(
        `live:${namespace}/${pod}`,
        `Collecting ${namespace}/${pod} from the cluster…`,
        `Couldn't collect ${pod}`,
        () => api.collect(namespace, pod),
      ),
    [open],
  );

  const openSaved = useCallback(
    (name: string) =>
      open(`saved:${name}`, `Diagnosing ${name}.json…`, `Couldn't open ${name}.json`, () =>
        api.saved(name),
      ),
    [open],
  );

  const openFile = useCallback(
    (file: File) =>
      open(`file:${file.name}`, `Diagnosing ${file.name}…`, `Couldn't diagnose ${file.name}`, () =>
        api.diagnoseFile(file),
      ),
    [open],
  );

  return (
    <>
      <header className="top">
        <div className="brand">
          Culprit <span>test bench</span>
        </div>
        <div className="conn">
          <span className={`dot ${cluster.state}`} />
          <span>
            {cluster.state === "checking" && "Checking the cluster…"}
            {cluster.state === "off" && "Cluster offline"}
            {cluster.state === "on" &&
              `${cluster.info?.context} · Kubernetes ${cluster.info?.version}`}
          </span>
        </div>
      </header>

      <div className="layout">
        <aside>
          <LiveCluster cluster={cluster} selected={selected} onOpen={openLive} />
          <SavedSnapshots selected={selected} onOpen={openSaved} />
          <FileDrop onFile={openFile} />
        </aside>

        <main>
          {view.kind === "empty" && <EmptyState />}
          {view.kind === "loading" && (
            <div className="status">
              <span className="spinner" />
              <span>{view.text}</span>
            </div>
          )}
          {view.kind === "error" && (
            <div className="error">
              <h2>{view.title}</h2>
              <p>{view.message}</p>
            </div>
          )}
          {view.kind === "result" && (
            <ResultView
              result={view.result}
              onCollectAgain={() =>
                openLive(view.result.diagnosis.namespace, view.result.diagnosis.podName)
              }
            />
          )}
        </main>
      </div>
    </>
  );
}

function EmptyState() {
  return (
    <div className="empty">
      <h1>Pick a pod to diagnose</h1>
      <p>
        This page runs the same collect and diagnose steps as <code>kubectl culprit</code>,
        and only reads from the cluster.
      </p>
      <ol>
        <li>
          <strong>Live cluster</strong>: collects a fresh snapshot of the pod, then diagnoses it.
        </li>
        <li>
          <strong>Saved snapshots</strong>: the test fixtures, diagnosed with no cluster needed.
        </li>
        <li>
          <strong>Snapshot file</strong>: any file made with <code>-o snapshot</code>, or saved
          from this page.
        </li>
      </ol>
    </div>
  );
}
