import { useState } from "react";
import type { Result } from "../api";
import { Badge } from "./Badge";

const tabs = [
  { id: "report", label: "Report" },
  { id: "chain", label: "Chain (text)" },
  { id: "diagnosis", label: "Diagnosis JSON" },
  { id: "snapshot", label: "Snapshot JSON" },
] as const;
type Tab = (typeof tabs)[number]["id"];

interface Props {
  result: Result;
  onCollectAgain: () => void;
}

// ResultView shows one diagnosis in every form the CLI can print it.
export function ResultView({ result, onCollectAgain }: Props) {
  const [tab, setTab] = useState<Tab>("report");
  const d = result.diagnosis;

  const source = {
    live: `Live · ${result.label}`,
    saved: `Saved snapshot · ${result.label}`,
    file: `File · ${result.label}`,
  }[result.source];

  return (
    <div>
      <div className="vhead">
        <div>
          <div className="eyebrow">{source}</div>
          <h1>
            <span className="nsname">{d.namespace}/</span>
            {d.podName}
          </h1>
        </div>
        <Badge status={d.status} healthy={d.healthy} big />
        <div className="actions">
          {result.source === "live" && (
            <button className="btn" onClick={onCollectAgain}>
              Collect again
            </button>
          )}
          <button
            className="btn"
            title="Diagnose it later with kubectl culprit --from FILE"
            onClick={() =>
              download(
                `${d.podName}.snapshot.json`,
                "application/json",
                JSON.stringify(result.snapshot, null, 2) + "\n",
              )
            }
          >
            Save snapshot
          </button>
          <button
            className="btn"
            onClick={() => download(`${d.podName}.report.html`, "text/html", result.report)}
          >
            Save report
          </button>
        </div>
      </div>

      <Stats result={result} />

      <div className="tabs" role="tablist">
        {tabs.map((t) => (
          <button
            key={t.id}
            className="tab"
            role="tab"
            aria-selected={tab === t.id}
            onClick={() => setTab(t.id)}
          >
            {t.label}
          </button>
        ))}
      </div>

      <div className="panel">
        {/* The report is the CLI's own -o html page. sandbox: it runs no scripts. */}
        {tab === "report" && <iframe sandbox="" title="Diagnosis report" srcDoc={result.report} />}
        {tab === "chain" && <pre>{result.text}</pre>}
        {tab === "diagnosis" && <pre>{JSON.stringify(d, null, 2)}</pre>}
        {tab === "snapshot" && <pre>{JSON.stringify(result.snapshot, null, 2)}</pre>}
      </div>
    </div>
  );
}

// Stats is the one-line summary that tells at a glance whether a rule fired.
function Stats({ result }: { result: Result }) {
  const d = result.diagnosis;
  const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
  const stats: [string, string][] = [];

  if (d.healthy) {
    stats.push(["Healthy: nothing to trace", "ok"]);
  } else {
    const chains = d.findings.filter((f) => f.kind === "symptom").length;
    stats.push([plural(chains, "chain", "chains"), ""]);
    stats.push([plural(d.findings.length, "finding", "findings"), ""]);
    stats.push(
      d.rootCauses.length > 0
        ? [plural(d.rootCauses.length, "root cause found", "root causes found"), "ok"]
        : ["No root cause found", "bad"],
    );
  }
  stats.push([plural(d.evidence.length, "evidence record", "evidence records"), ""]);
  const failed = d.incomplete?.length ?? 0;
  if (failed > 0) {
    stats.push([`${plural(failed, "read", "reads")} failed: diagnosis may be incomplete`, "warn"]);
  }
  if (result.snapshot.collectedAt) {
    stats.push([`Collected ${new Date(result.snapshot.collectedAt).toLocaleString()}`, ""]);
  }

  return (
    <div className="stats">
      {stats.map(([text, tone]) => (
        <span key={text} className={`stat ${tone}`}>
          {text}
        </span>
      ))}
    </div>
  );
}

function download(name: string, type: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
