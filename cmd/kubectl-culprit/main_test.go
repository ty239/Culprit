package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInputErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "diagnosis.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		hint string
	}{
		{[]string{}, "kubectl culprit --from FILE"},
		{[]string{"api", "--from", path}, "choose one input"},
		{[]string{"--from", filepath.Join(dir, "missing.json")}, "Check the path after --from"},
		{[]string{"--from", path}, "-o snapshot"},
	} {
		cmd := newRootCmd()
		var stdout, stderr bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs(tc.args)
		if err := cmd.Execute(); err == nil || !strings.Contains(stderr.String(), tc.hint) || stdout.Len() != 0 {
			t.Errorf("%v: expected %q on stderr only, got stderr %q, stdout %q", tc.args, tc.hint, stderr.String(), stdout.String())
		}
	}
}
