package diagnose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/culprit/culprit/internal/snapshot"
)

func renderHTML(t *testing.T, d *Diagnosis, snap *snapshot.Snapshot) string {
	t.Helper()
	var sb strings.Builder
	if err := RenderHTML(&sb, d, snap); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

func TestRenderHTML_StorageAPI(t *testing.T) {
	snap := load(t, "storage-api")
	page := renderHTML(t, diagnosed(t, snap), snap)
	wantContains(t, "html", page,
		"<title>storage-api: Pending · Culprit</title>",
		`<span class="ns">default/</span>storage-api`,
		`<span class="badge bad">Pending</span>`,
		"What's broken",
		"Pod is Pending: the scheduler can&#39;t place it on any node",
		`<article class="finding symptom" id="f-1">`,
		`<article class="finding cause" id="f-2">`,
		`<article class="finding rootCause" id="f-3">`,
		`<span class="eid">ev-4</span>storageClasses[fast-ssd].state`,
		"<code>kubectl get storageclass</code>",
	)
	// Symptom first, root cause last, and one chain needs no numbering.
	if strings.Index(page, `id="f-1"`) > strings.Index(page, `id="f-3"`) {
		t.Error("the symptom should come before the root cause")
	}
	for _, unwanted := range []string{"chain 1 of", "Root cause not found"} {
		if strings.Contains(page, unwanted) {
			t.Errorf("html contains %q, want it not to", unwanted)
		}
	}
}

func TestRenderHTML_HealthyPod(t *testing.T) {
	snap := load(t, "my-app")
	page := renderHTML(t, diagnosed(t, snap), snap)
	wantContains(t, "html", page, `<span class="badge ok">Running</span>`, "Nothing to trace.")
	if strings.Contains(page, "At a glance") {
		t.Error("a healthy pod has nothing to summarise")
	}
}

func TestRenderHTML_IncompleteSnapshot(t *testing.T) {
	snap := load(t, "secret-api")
	snap.Secrets[0].State = snapshot.Unreadable
	snap.Errors = []snapshot.CollectError{{Step: "refs", Target: "secrets/db-credentials", Denied: true, Message: "forbidden"}}

	page := renderHTML(t, diagnosed(t, snap), snap)
	wantContains(t, "html", page,
		"The snapshot is incomplete",
		"could not read secrets/db-credentials (access denied)",
		"Root cause not found",
	)
}

// Everything in the page comes from the cluster, so none of it may be
// read as markup.
func TestRenderHTML_EscapesClusterText(t *testing.T) {
	d := &Diagnosis{
		Namespace: "default",
		PodName:   "<b>pod</b>",
		Status:    "Error",
		Findings: []Finding{
			{ID: "f-1", Kind: Symptom, Object: "Pod x", Summary: "<script>alert(1)</script>", CausedBy: "f-2", Evidence: []string{"ev-1"}},
			{ID: "f-2", Kind: RootCause, Object: "Pod x", Summary: "root", Evidence: []string{"ev-1"}, Fix: "run `rm <x>` & retry"},
		},
		Evidence:   []Evidence{{ID: "ev-1", Source: "pod.status", Value: `"><img src=x>`}},
		RootCauses: []string{"f-2"},
	}
	page := renderHTML(t, d, nil)
	for _, raw := range []string{"<script>", "<b>pod</b>", "<img", "<x>"} {
		if strings.Contains(page, raw) {
			t.Errorf("html contains %q unescaped", raw)
		}
	}
	wantContains(t, "html", page, "&lt;script&gt;", "<code>rm &lt;x&gt;</code> &amp; retry")
}

// Every test pod renders, and the page never loads anything from the
// network or runs a script: it must open the same way anywhere.
func TestRenderHTML_EveryTestPodIsSelfContained(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no testdata: %v", err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		t.Run(name, func(t *testing.T) {
			snap := load(t, name)
			page := renderHTML(t, diagnosed(t, snap), snap)
			for _, unwanted := range []string{"http://", "https://", "<script", "<link", "@import"} {
				if strings.Contains(page, unwanted) {
					t.Errorf("html contains %q", unwanted)
				}
			}
			if os.Getenv("CULPRIT_WRITE_HTML") != "" {
				out := filepath.Join(os.Getenv("CULPRIT_WRITE_HTML"), name+".html")
				if err := os.WriteFile(out, []byte(page), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestCodeSpans(t *testing.T) {
	for in, want := range map[string]string{
		"no code":              "no code",
		"run `kubectl get po`": "run <code>kubectl get po</code>",
		"`a` and `b`":          "<code>a</code> and <code>b</code>",
		"half `open":           "half `open",
		"`<tag>`":              "<code>&lt;tag&gt;</code>",
	} {
		if got := string(codeSpans(in)); got != want {
			t.Errorf("codeSpans(%q) = %q, want %q", in, got, want)
		}
	}
}
