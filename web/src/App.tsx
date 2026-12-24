import { useCallback, useRef, useState } from "react";
import { api, type Result, type SavedSnapshot } from "./api";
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

// The last saved snapshot opened, so a reload comes back to it.
const lastKey = "culprit-ui.last-saved";

export function App() {
  const cluster = useCluster();
  const [view, setView] = useState<View>({ kind: "empty" });
  const [filter, setFilter] = useState("");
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
    (name: string) => {
      localStorage.setItem(lastKey, name);
      return open(`saved:${name}`, `Diagnosing ${name}.json…`, `Couldn't open ${name}.json`, () =>
        api.saved(name),
      );
    },
    [open],
  );

  const openFile = useCallback(
    (file: File) =>
      open(`file:${file.name}`, `Diagnosing ${file.name}…`, `Couldn't diagnose ${file.name}`, () =>
        api.diagnoseFile(file),
      ),
    [open],
  );

  // Open in the middle of use: the last saved snapshot looked at, or else
  // the first broken one, unless something was already picked.
  const onSavedLoaded = useCallback(
    (snapshots: SavedSnapshot[]) => {
      if (latest.current > 0 || snapshots.length === 0) return;
      const last = localStorage.getItem(lastKey);
      const pick =
        snapshots.find((s) => s.name === last) ??
        snapshots.find((s) => !s.healthy) ??
        snapshots[0];
      openSaved(pick.name);
    },
    [openSaved],
  );

  return (
    <>
      <a className="skip" href="#main">
        Skip to the diagnosis
      </a>
      <header className="top">
        <div className="brand">
          Culprit <span>test bench</span>
        </div>
        <output className="conn">
          <span className={`dot ${cluster.state}`} aria-hidden="true" />
          <span>
            {cluster.state === "checking" && "Checking the cluster…"}
            {cluster.state === "off" && "Cluster offline"}
            {cluster.state === "on" &&
              `${cluster.info?.context} · Kubernetes ${cluster.info?.version}`}
          </span>
        </output>
      </header>

      <div className="layout">
        <nav className="side" aria-label="Pods and snapshots">
          <label htmlFor="filter" className="sr-only">
            Filter pods and snapshots
          </label>
          <input
            id="filter"
            className="field filter"
            type="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder="Filter pods and snapshots"
            spellCheck={false}
          />
          <LiveCluster cluster={cluster} selected={selected} filter={filter} onOpen={openLive} />
          <SavedSnapshots
            selected={selected}
            filter={filter}
            onOpen={openSaved}
            onLoaded={onSavedLoaded}
          />
          <FileDrop onFile={openFile} />
        </nav>

        {/* tabIndex -1: the skip link can move focus here. */}
        <main id="main" tabIndex={-1}>
          {/* Read out when a diagnosis loads, without moving focus. */}
          <output className="sr-only">{announcement(view)}</output>
          {view.kind === "empty" && (
            <div className="empty">
              <h1>Pick a pod to diagnose</h1>
              <p>
                Choose a pod from the live cluster, a saved snapshot, or drop a file made with{" "}
                <code>kubectl culprit POD -o snapshot</code>. The page runs the same collect and
                diagnose steps as the CLI, and only reads from the cluster.
              </p>
            </div>
          )}
          {view.kind === "loading" && (
            <div className="status">
              <span className="spinner" aria-hidden="true" />
              <span>{view.text}</span>
            </div>
          )}
          {view.kind === "error" && (
            <div className="error" role="alert">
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

// announcement is what a screen reader hears when the main area changes.
function announcement(view: View): string {
  switch (view.kind) {
    case "loading":
      return view.text;
    case "result": {
      const d = view.result.diagnosis;
      const root = d.findings.find((f) => f.kind === "rootCause");
      const finding = d.healthy ? "healthy" : root ? `root cause: ${root.summary}` : "no root cause found";
      return `${d.podName}, ${d.status}, ${finding}`;
    }
    default:
      return ""; // errors use role="alert", which is read on its own
  }
}
