import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { api, type PodSummary } from "../api";
import type { Cluster } from "../useCluster";
import { Badge } from "./Badge";
import { matches } from "./SavedSnapshots";

interface Props {
  cluster: Cluster;
  selected: string;
  filter: string;
  onOpen: (namespace: string, pod: string) => void;
}

const nsKey = "culprit-ui.namespace";

// LiveCluster lists the pods of one namespace in the live cluster.
export function LiveCluster({ cluster, selected, filter, onOpen }: Props) {
  const [namespace, setNamespace] = useState(() => localStorage.getItem(nsKey) ?? "");
  const [listed, setListed] = useState(""); // the namespace the list is for
  const [pods, setPods] = useState<PodSummary[] | null>(null);
  const [note, setNote] = useState("Listing pods…");

  // The namespace typed so far, read when the cluster (re)connects. A ref,
  // so typing doesn't re-run the effect below and list on every keystroke.
  const typed = useRef(namespace);
  const type = (ns: string) => {
    typed.current = ns;
    setNamespace(ns);
  };

  // load only sets state after the answer arrives (safe to call from an effect).
  const load = useCallback(async (ns: string) => {
    try {
      const r = await api.pods(ns);
      typed.current = r.namespace;
      setNamespace(r.namespace);
      setListed(r.namespace);
      localStorage.setItem(nsKey, r.namespace);
      setPods(r.pods);
      setNote(
        r.pods.length === 0
          ? `No pods in ${r.namespace}. Create the test pods with kubectl apply -f broken-pods.yaml`
          : "",
      );
    } catch (err) {
      setPods(null);
      setNote((err as Error).message);
    }
  }, []);

  // List pods each time the cluster comes up.
  const defaultNamespace = cluster.info?.namespace ?? "";
  useEffect(() => {
    if (cluster.state === "on") load(typed.current || defaultNamespace);
  }, [cluster.state, defaultNamespace, load]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setPods(null);
    setNote("Listing pods…");
    load(namespace.trim());
  };

  const shown = pods?.filter((p) => matches(p.name, filter)) ?? [];

  return (
    <section aria-labelledby="live-heading">
      <h2 id="live-heading">
        Live cluster
        <button
          className="btn small"
          onClick={cluster.check}
          disabled={cluster.state === "checking"}
          aria-label="Refresh: check the cluster and list its pods again"
        >
          Refresh
        </button>
      </h2>

      {cluster.state === "checking" && <p className="hint">Connecting…</p>}

      {cluster.state === "off" && (
        <div className="offline">
          <p>
            <strong>The cluster isn't answering.</strong>
          </p>
          <p>
            Start it (for kind: <code>docker start culprit-control-plane</code>), then press
            Refresh. Saved snapshots below work without it.
          </p>
          {cluster.info?.error && <p className="err">{cluster.info.error}</p>}
        </div>
      )}

      {cluster.state === "on" && (
        <>
          <form className="ns" onSubmit={submit}>
            <label htmlFor="namespace" className="sr-only">
              Namespace
            </label>
            <input
              id="namespace"
              className="field"
              value={namespace}
              onChange={(e) => type(e.target.value)}
              placeholder="Namespace"
              spellCheck={false}
            />
            <button className="btn" type="submit">
              List
            </button>
          </form>
          {shown.length > 0 && (
            <ul className="list" aria-label={`Pods in ${listed}`}>
              {shown.map((p) => {
                const key = `live:${listed}/${p.name}`;
                return (
                  <li key={p.name}>
                    <button
                      className={`item${selected === key ? " active" : ""}`}
                      data-nav="live"
                      aria-current={selected === key ? "true" : undefined}
                      aria-label={`${p.name}, ${p.status}, ${p.ready} ready, ${p.restarts} restarts`}
                      title={`${p.name}\n${p.ready} ready · ${p.restarts} restarts`}
                      onClick={() => onOpen(listed, p.name)}
                    >
                      <span className="name">{p.name}</span>
                      <Badge status={p.status} healthy={p.healthy} />
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
          {pods && pods.length > 0 && shown.length === 0 && (
            <p className="hint">No pod matches “{filter}”.</p>
          )}
          {note && <p className="hint">{note}</p>}
        </>
      )}
    </section>
  );
}
