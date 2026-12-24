import { useEffect, useState } from "react";

interface Props {
  onFile: (file: File) => void;
}

// FileDrop takes a snapshot file, chosen or dropped anywhere on the page.
export function FileDrop({ onFile }: Props) {
  const [over, setOver] = useState(false);

  useEffect(() => {
    const enter = (e: DragEvent) => {
      e.preventDefault();
      setOver(true);
    };
    const leave = (e: DragEvent) => {
      if (!e.relatedTarget) setOver(false); // left the window
    };
    const drop = (e: DragEvent) => {
      e.preventDefault();
      setOver(false);
      const file = e.dataTransfer?.files[0];
      if (file) onFile(file);
    };
    document.addEventListener("dragenter", enter);
    document.addEventListener("dragover", enter);
    document.addEventListener("dragleave", leave);
    document.addEventListener("drop", drop);
    return () => {
      document.removeEventListener("dragenter", enter);
      document.removeEventListener("dragover", enter);
      document.removeEventListener("dragleave", leave);
      document.removeEventListener("drop", drop);
    };
  }, [onFile]);

  return (
    <section aria-labelledby="file-heading">
      <h2 id="file-heading">Snapshot file</h2>
      <label className={`drop${over ? " over" : ""}`}>
        Drop a snapshot <code>.json</code> here, or click to choose one.
        <input
          id="snapshot-file"
          type="file"
          accept=".json,application/json"
          className="sr-only"
          onChange={(e) => {
            const file = e.target.files?.[0];
            if (file) onFile(file);
            e.target.value = ""; // so the same file can be chosen again
          }}
        />
      </label>
    </section>
  );
}
