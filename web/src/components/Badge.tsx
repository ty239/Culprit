interface Props {
  status: string;
  healthy: boolean;
  big?: boolean;
}

// Badge shows a pod's status, green when diagnose calls it healthy.
export function Badge({ status, healthy, big }: Props) {
  return (
    <span className={`badge ${healthy ? "ok" : "bad"}${big ? " big" : ""}`}>
      {status || "Unknown"}
    </span>
  );
}
