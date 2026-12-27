package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(args ...string) (string, string, error) {
	cmd := newRootCmd()
	var out, progress bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&progress)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), progress.String(), err
}

func TestVerboseSnapshot(t *testing.T) {
	const sample = "../../internal/diagnose/testdata/storage-api.json"
	for _, format := range []string{"text", "json", "html", "snapshot"} {
		t.Run(format, func(t *testing.T) {
			want, stderr, err := runCLI("--from", sample, "-o", format)
			if err != nil || stderr != "" || want == "" {
				t.Fatalf("default command: %v, stderr: %q", err, stderr)
			}
			for _, flag := range []string{"--verbose", "-v"} {
				got, progress, err := runCLI("--from", sample, "-o", format, flag)
				if err != nil || got != want {
					t.Fatalf("%s changed stdout or failed: %v", flag, err)
				}
				if !strings.Contains(progress, "Snapshot for default/storage-api") ||
					strings.Contains(progress, "Connecting") {
					t.Fatalf("unexpected snapshot progress: %q", progress)
				}
				if format == "snapshot" {
					if strings.Contains(progress, "Diagnos") {
						t.Fatalf("collection only: %q", progress)
					}
				} else if !strings.Contains(progress, "findings=3, root causes=1") {
					t.Fatalf("missing diagnosis counts: %q", progress)
				}
			}
		})
	}
}

func TestVerboseConnectionFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-config")
	out, progress, err := runCLI("storage-api", "--verbose", "--kubeconfig", missing)
	if err == nil || out != "" || !strings.Contains(progress, "Connecting to Kubernetes") ||
		strings.Contains(progress, "Collecting evidence") {
		t.Fatalf("unexpected connection failure: %v, stdout: %q, stderr: %q", err, out, progress)
	}
}
