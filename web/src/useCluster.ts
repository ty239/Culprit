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

  const check = useCallback(async () => {
    setState("checking");
    try {
      const c = await api.cluster();
      setInfo(c);
      setState(c.connected ? "on" : "off");
    } catch (err) {
      setInfo({ connected: false, error: (err as Error).message });
      setState("off");
    }
  }, []);

  useEffect(() => {
    check();
  }, [check]);

  return { state, info, check };
}
