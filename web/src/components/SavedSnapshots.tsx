import { useEffect, useState } from "react";
import { api, type SavedSnapshot } from "../api";
import { Badge } from "./Badge";

interface Props {
  selected: string;
  filter: string;
  onOpen: (name: string) => void;
  // onLoaded hands the list up once, so the page can open one at start.
  onLoaded: (snapshots: SavedSnapshot[]) => void;
}

// SavedSnapshots lists the snapshot files in the server's --snapshots folder.
export function SavedSnapshots({ selected, filter, onOpen, onLoaded }: Props) {
  const [snapshots, setSnapshots] = useState<SavedSnapshot[]>([]);
  const [note, setNote] = useState("Loading…");

  useEffect(() => {
    api
      .snapshots()
      .then((r) => {
        setSnapshots(r.snapshots);
        onLoaded(r.snapshots);
        if (r.snapshots.length > 0) setNote("");
        else if (r.dir) setNote(`No snapshots in ${r.dir}`);
        else setNote("No snapshot folder set. Start culprit-ui with --snapshots DIR.");
      })
      .catch((err: Error) => setNote(err.message));
  }, [onLoaded]);

  const shown = snapshots.filter((s) => matches(s.name, filter));

  return (
    <section aria-labelledby="saved-heading">
      <h2 id="saved-heading">Saved snapshots</h2>
      {shown.length > 0 && (
        <ul className="list" aria-label="Saved snapshots">
          {shown.map((s) => {
            const key = `saved:${s.name}`;
            return (
              <li key={s.name}>
                <button
                  className={`item${selected === key ? " active" : ""}`}
                  data-nav="saved"
                  aria-current={selected === key ? "true" : undefined}
                  aria-label={`${s.name}, ${s.status}`}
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
      {snapshots.length > 0 && shown.length === 0 && (
        <p className="hint">No saved snapshot matches “{filter}”.</p>
      )}
      {note && <p className="hint">{note}</p>}
    </section>
  );
}

export function matches(name: string, filter: string) {
  return name.toLowerCase().includes(filter.trim().toLowerCase());
}
