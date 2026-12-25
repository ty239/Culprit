import { useState, type KeyboardEvent, type ReactNode } from "react";
import type { Diagnosis, Finding, Result } from "../api";
import { Badge } from "./Badge";

const tabs = [
  { id: "report", label: "Report" },
  { id: "chain", label: "Chain as text" },
  { id: "diagnosis", label: "Diagnosis JSON" },
  { id: "snapshot", label: "Snapshot JSON" },
] as const;
type Tab = (typeof tabs)[number]["id"];

interface Props {
  result: Result;
  onCollectAgain: () => void;
}

// ResultView leads with the finding, draws each chain as steps, then gives
// the diagnosis in every form the CLI can print it.
export function ResultView({ result, onCollectAgain }: Props) {
  const [tab, setTab] = useState<Tab>("report");
  const d = result.diagnosis;
  const chains = splitChains(d.findings);
  const source = {
    live: `Live from ${result.label}`,
    saved: `Saved snapshot ${result.label}`,
    file: `File ${result.label}`,
  }[result.source];
  const failed = d.incomplete?.length ?? 0;

  // ← → (and Home, End) switch tabs, as in the WAI-ARIA tabs pattern. Only
  // the open tab is in the Tab order, so Tab jumps straight to the panel.
  const onTabKey = (e: KeyboardEvent<HTMLButtonElement>) => {
    const i = tabs.findIndex((t) => t.id === tab);
    const jumps: Record<string, number> = {
      ArrowRight: i + 1,
      ArrowLeft: i - 1,
      Home: 0,
      End: tabs.length - 1,
    };
    const next = jumps[e.key];
    if (next === undefined) return;
    e.preventDefault();
    const t = tabs[(next + tabs.length) % tabs.length];
    setTab(t.id);
    document.getElementById(`tab-${t.id}`)?.focus();
  };

  return (
    <div className="result">
      <div className="where">
        <strong>
          {d.namespace}/{d.podName}
        </strong>
        <Badge status={d.status} healthy={d.healthy} big />
        <span>{source}</span>
      </div>

      <Headline d={d} chains={chains} />

      {chains.length > 0 && (
        <div className="chains">
          {chains.map((chain, i) => (
            <Chain
              key={chain[0].id}
              chain={chain}
              label={chains.length > 1 ? `Chain ${i + 1} of ${chains.length}` : "How it happened"}
            />
          ))}
        </div>
      )}

      <div className="meta">
        <span>
          {d.findings.length} {d.findings.length === 1 ? "finding" : "findings"} backed by{" "}
          {d.evidence.length} evidence {d.evidence.length === 1 ? "record" : "records"}
        </span>
        {result.snapshot.collectedAt && (
          <span>Collected {new Date(result.snapshot.collectedAt).toLocaleString()}</span>
        )}
        {failed > 0 && (
          <span className="warn">
            {failed} {failed === 1 ? "read" : "reads"} failed, so the cause may be in what
            couldn't be read
          </span>
        )}
      </div>

      <div className="actions">
        {result.source === "live" && (
          <button className="btn dark" onClick={onCollectAgain}>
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

      <div className="tabs" role="tablist" aria-label="Ways to view the diagnosis">
        {tabs.map((t) => (
          <button
            key={t.id}
            id={`tab-${t.id}`}
            className="tab"
            role="tab"
            aria-selected={tab === t.id}
            aria-controls="result-panel"
            tabIndex={tab === t.id ? 0 : -1}
            onKeyDown={onTabKey}
            onClick={() => setTab(t.id)}
          >
            {t.label}
          </button>
        ))}
      </div>

      {/* The panel takes focus (the WAI-ARIA tabs pattern), and for the text
          tabs it is the part that scrolls, so arrow keys scroll it. */}
      <div
        id="result-panel"
        className={`panel${tab === "report" ? "" : " text"}`}
        role="tabpanel"
        aria-labelledby={`tab-${tab}`}
        tabIndex={0}
      >
        {/* The CLI's own -o html page. sandbox: it runs no scripts. */}
        {tab === "report" && <iframe sandbox="" title="Diagnosis report" srcDoc={result.report} />}
        {tab === "chain" && <pre>{result.text}</pre>}
        {tab === "diagnosis" && <pre>{JSON.stringify(d, null, 2)}</pre>}
        {tab === "snapshot" && <pre>{JSON.stringify(result.snapshot, null, 2)}</pre>}
      </div>
    </div>
  );
}

// Headline states the finding: the root cause when there is one.
function Headline({ d, chains }: { d: Diagnosis; chains: Finding[][] }) {
  let title: ReactNode;
  let sub: ReactNode = null;
  const roots = d.findings.filter((f) => f.kind === "rootCause");

  if (d.healthy) {
    title = "Healthy: nothing to trace";
    sub = "The pod is running and ready, so no rule had anything to explain.";
  } else if (roots.length === 1) {
    title = roots[0].summary;
    sub = `Root cause of: ${chains.find((c) => c.includes(roots[0]))?.[0].summary ?? ""}`;
  } else if (roots.length > 1) {
    title = `${roots.length} root causes found`;
    sub = roots.map((r) => r.summary).join(" · ");
  } else {
    title = "No root cause found";
    const deepest = chains[0]?.[chains[0].length - 1];
    sub = deepest
      ? `The trail ends at: ${deepest.summary}. The snapshot doesn't say what's behind it.`
      : null;
  }

  return (
    <>
      <h1>{title}</h1>
      {sub && <p className="sub">{sub}</p>}
    </>
  );
}

// Chain is an ordered list, so a screen reader announces "1 of 3" and reads
// the steps in order; the arrows between them are drawn by CSS and hidden
// from it.
function Chain({ chain, label }: { chain: Finding[]; label: string }) {
  const last = chain[chain.length - 1];
  const open = last.kind !== "rootCause";
  return (
    <ol className="chain" aria-label={label}>
      {chain.map((f) => (
        <li key={f.id} className={`step${f.kind === "rootCause" ? " root" : ""}`}>
          <div className="kind">{kindLabel(f.kind)}</div>
          <div className="obj">{f.object}</div>
          <p>{f.summary}</p>
          {f.fix && <div className="fix">Fix: {codeSpans(f.fix)}</div>}
        </li>
      ))}
      {open && (
        <li className="step open">
          <div className="kind">Root cause</div>
          <p>Not found in this snapshot</p>
        </li>
      )}
    </ol>
  );
}

// splitChains turns the flat findings list into chains, each starting at
// its symptom (the order diagnose writes them in).
function splitChains(findings: Finding[]): Finding[][] {
  const chains: Finding[][] = [];
  for (const f of findings) {
    if (f.kind === "symptom" || chains.length === 0) chains.push([]);
    chains[chains.length - 1].push(f);
  }
  return chains;
}

function kindLabel(kind: Finding["kind"]) {
  return { symptom: "Symptom", cause: "Cause", rootCause: "Root cause" }[kind];
}

// codeSpans shows the parts of a fix between backticks as code, as the
// CLI's report does.
function codeSpans(text: string): ReactNode[] {
  return text
    .split("`")
    .map((part, i, parts) => {
      if (i % 2 === 0) return part;
      // An opening backtick that is never closed stays as written.
      return i < parts.length - 1 ? <code key={i}>{part}</code> : "`" + part;
    });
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
