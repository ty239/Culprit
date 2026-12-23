import { useEffect, useState } from "react";
import { api, type SavedSnapshot } from "../api";
import { Badge } from "./Badge";

interface Props {
  selected: string;
  onOpen: (name: string) => void;
}

// SavedSnapshots lists the snapshot files in the server's --snapshots folder.
export function SavedSnapshots({ selected, onOpen }: Props) {
  const [snapshots, setSnapshots] = useState<SavedSnapshot[]>([]);
  const [note, setNote] = useState("Loading…");

  useEffect(() => {
    api
      .snapshots()
      .then((r) => {
        setSnapshots(r.snapshots);
        if (r.snapshots.length > 0) setNote("");
        else if (r.dir) setNote(`No snapshots in ${r.dir}`);
        else setNote("No snapshot folder set (start culprit-ui with --snapshots DIR).");
      })
      .catch((err: Error) => setNote(err.message));
  }, []);

  return (
    <section>
      <h2>Saved snapshots</h2>
      {snapshots.length > 0 && (
        <ul className="list">
          {snapshots.map((s) => {
            const key = `saved:${s.name}`;
            return (
              <li key={s.name}>
                <button
                  className={`item${selected === key ? " active" : ""}`}
                  title={`${s.name}.json`}
                  onClick={() => onOpen(s.name)}
                >
                  <span className="name">{s.name}</span>
                  <Badge status={s.status} healthy={s.healthy} />
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {note && <p className="hint">{note}</p>}
    </section>
  );
}
