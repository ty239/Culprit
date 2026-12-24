import { useCallback, useEffect, useState } from "react";
import { api, type ClusterInfo } from "./api";

export type ClusterState = "checking" | "on" | "off";

export interface Cluster {
  state: ClusterState;
  info: ClusterInfo | null;
  // check asks the server whether the cluster answers, e.g. after it was started.
  check: () => void;
}

// useCluster tracks whether the live cluster answers. It checks once on load
// and again whenever check() is called.
export function useCluster(): Cluster {
  const [state, setState] = useState<ClusterState>("checking");
  const [info, setInfo] = useState<ClusterInfo | null>(null);

  const apply = useCallback((r: Answer) => {
    setInfo(r.info);
    setState(r.info.connected ? "on" : "off");
  }, []);

  useEffect(() => {
    let live = true; // ignore an answer that arrives after unmount
    askCluster().then((r) => live && apply(r));
    return () => {
      live = false;
    };
  }, [apply]);

  const check = useCallback(() => {
    setState("checking");
    askCluster().then(apply);
  }, [apply]);

  return { state, info, check };
}

interface Answer {
  info: ClusterInfo;
}

// askCluster never rejects: a failed request means the cluster is offline.
async function askCluster(): Promise<Answer> {
  try {
    return { info: await api.cluster() };
  } catch (err) {
    return { info: { connected: false, error: (err as Error).message } };
  }
}
