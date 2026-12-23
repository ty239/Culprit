import { useCallback, useEffect, useState, type FormEvent } from "react";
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
  const [note, setNote] = useState("");

  const list = useCallback(async (ns: string) => {
    setPods(null);
    setNote("Listing pods…");
    try {
      const r = await api.pods(ns);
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
      setNote((err as Error).message);
    }
  }, []);

  // List pods each time the cluster comes up, in the namespace already
  // chosen or else the kubeconfig's. `namespace` is left out of the
  // dependencies on purpose: typing shouldn't list, only (re)connecting.
  const defaultNamespace = cluster.info?.namespace ?? "";
  useEffect(() => {
    if (cluster.state === "on") list(namespace || defaultNamespace);
  }, [cluster.state, defaultNamespace, list]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    list(namespace.trim());
  };

  const shown = pods?.filter((p) => matches(p.name, filter)) ?? [];

  return (
    <section>
      <h2>
        Live cluster
        <button
          className="btn small"
          onClick={cluster.check}
          disabled={cluster.state === "checking"}
          title="Check the cluster and list its pods again"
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
            <input
              id="namespace"
              className="field"
              value={namespace}
              onChange={(e) => setNamespace(e.target.value)}
              placeholder="Namespace"
              aria-label="Namespace"
              spellCheck={false}
            />
            <button className="btn" type="submit">
              List
            </button>
          </form>
          {shown.length > 0 && (
            <ul className="list">
              {shown.map((p) => {
                const key = `live:${listed}/${p.name}`;
                return (
                  <li key={p.name}>
                    <button
                      className={`item${selected === key ? " active" : ""}`}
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
