package diagnose

import (
	_ "embed"
	"html/template"
	"io"
	"strings"

	"github.com/culprit/culprit/internal/snapshot"
)

//go:embed report.html.tmpl
var reportTemplate string

var reportPage = template.Must(template.New("report").Funcs(template.FuncMap{
	"code": codeSpans,
	"inc":  func(i int) int { return i + 1 },
}).Parse(reportTemplate))

// RenderHTML writes the diagnosis as one self-contained HTML page: what is
// broken, why, and how to fix it, with the evidence under every finding.
// The page loads nothing from the network, so it can be saved, attached to
// a ticket and opened anywhere. snap only supplies where and when the
// evidence was collected; it may be nil.
func RenderHTML(w io.Writer, d *Diagnosis, snap *snapshot.Snapshot) error {
	return reportPage.Execute(w, newReport(d, snap))
}

// report is what the HTML template reads.
type report struct {
	*Diagnosis
	Context     string
	CollectedAt string
	StatusClass string // "ok" or "bad", for the status badge
	Chains      []reportChain
}

// reportChain is one chain, from the symptom down to where it ends.
type reportChain struct {
	Findings []reportFinding
	Symptom  reportFinding
	Why      string // the root cause, or the deepest cause found
	Fix      string
	Rooted   bool // the chain ends in a known root cause
}

// reportFinding is a finding with its evidence records filled in.
type reportFinding struct {
	Finding
	Label    string
	Evidence []Evidence
}

func newReport(d *Diagnosis, snap *snapshot.Snapshot) report {
	r := report{Diagnosis: d, StatusClass: "bad"}
	if d.Healthy {
		r.StatusClass = "ok"
	}
	if snap != nil {
		r.Context = snap.Context
		if !snap.CollectedAt.IsZero() {
			r.CollectedAt = snap.CollectedAt.UTC().Format("2006-01-02 15:04 UTC")
		}
	}

	evidence := map[string]Evidence{}
	for _, e := range d.Evidence {
		evidence[e.ID] = e
	}
	for _, f := range d.Findings {
		rf := reportFinding{Finding: f, Label: label(f.Kind)}
		for _, id := range f.Evidence {
			rf.Evidence = append(rf.Evidence, evidence[id])
		}
		if f.Kind == Symptom || len(r.Chains) == 0 {
			r.Chains = append(r.Chains, reportChain{Symptom: rf})
		}
		c := &r.Chains[len(r.Chains)-1]
		c.Findings = append(c.Findings, rf)
		if f.Kind != Symptom {
			c.Why = f.Summary
		}
		if f.Kind == RootCause {
			c.Rooted = true
			c.Fix = f.Fix
		}
	}
	return r
}

// codeSpans escapes s and shows the parts between backticks as code, so a
// fix like "run `kubectl get storageclass`" reads as a command.
func codeSpans(s string) template.HTML {
	parts := strings.Split(s, "`")
	var b strings.Builder
	for i, p := range parts {
		p = template.HTMLEscapeString(p)
		switch {
		case i%2 == 0:
			b.WriteString(p)
		case i == len(parts)-1: // an opening backtick that is never closed
			b.WriteString("`")
			b.WriteString(p)
		default:
			b.WriteString("<code>")
			b.WriteString(p)
			b.WriteString("</code>")
		}
	}
	return template.HTML(b.String())
}
