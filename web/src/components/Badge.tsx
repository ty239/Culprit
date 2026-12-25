interface Props {
  status: string;
  healthy: boolean;
  big?: boolean;
}

// Badge shows a pod's status: red when broken, slate when diagnose calls it
// healthy.
export function Badge({ status, healthy, big }: Props) {
  return (
    <span className={`state${healthy ? " ok" : ""}${big ? " big" : ""}`}>
      {status || "Unknown"}
    </span>
  );
}
