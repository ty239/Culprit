// Command kubectl-culprit traces a failing pod back to its root cause.
// Installed on PATH, it also runs as `kubectl culprit`.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericclioptions"

	"github.com/culprit/culprit/internal/cluster"
	"github.com/culprit/culprit/internal/collect"
	"github.com/culprit/culprit/internal/diagnose"
	"github.com/culprit/culprit/internal/snapshot"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	// Gives us the standard kubectl flags for free:
	// --kubeconfig, --context, --namespace/-n, --server, --token, ...
	configFlags := genericclioptions.NewConfigFlags(true)
	var (
		timeout = cluster.DefaultTimeout
		output  string
		from    string
		verbose bool
	)

	cmd := &cobra.Command{
		Use:   "kubectl-culprit POD",
		Short: "Trace a failing pod back to its root cause",
		Example: `  kubectl culprit crash-api                  # the chain, symptom to root cause
  kubectl culprit crash-api -o json          # the diagnosis as JSON
  kubectl culprit crash-api -o html > report.html     # a page to open in a browser or share
  kubectl culprit crash-api -o snapshot > snap.json   # only collect the evidence
  kubectl culprit --from snap.json           # diagnose a saved snapshot, no cluster needed`,
		Args:         cobra.MaximumNArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			switch output {
			case "text", "json", "html", "snapshot":
			default:
				return fmt.Errorf("unknown output %q: use text, json, html or snapshot", output)
			}

			var snap *snapshot.Snapshot
			switch {
			case from != "" && len(args) > 0:
				return errors.New("give a pod name or --from, not both")
			case from != "":
				if verbose {
					fmt.Fprintf(cmd.ErrOrStderr(), "Reading snapshot %q\n", from)
				}
				s, err := readSnapshot(from)
				if err != nil {
					return err
				}
				snap = s
			case len(args) == 0:
				return errors.New("which pod? usage: kubectl culprit POD")
			default:
				if verbose {
					fmt.Fprintf(cmd.ErrOrStderr(), "Connecting to Kubernetes for pod %q\n", args[0])
				}
				conn, err := cluster.Connect(configFlags, timeout)
				if err != nil {
					return err
				}
				// Status goes to stderr so stdout is only the answer
				// (safe to redirect: kubectl-culprit crash-api -o snapshot > snap.json).
				fmt.Fprintf(cmd.ErrOrStderr(), "connected to %s (%s, Kubernetes %s), namespace %q, pod %q\n",
					conn.Context, conn.Server, conn.ServerVersion, conn.Namespace, args[0])

				if verbose {
					fmt.Fprintf(cmd.ErrOrStderr(), "Collecting evidence for %s/%s\n", conn.Namespace, args[0])
				}
				snap, err = collect.New(conn.Client).Collect(cmd.Context(), conn.Namespace, args[0])
				if err != nil {
					return err
				}
				snap.Context = conn.Context
				if n := len(snap.Errors); n > 0 {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d read(s) failed, see \"errors\" in the snapshot\n", n)
				}
			}

			if verbose {
				fmt.Fprintf(cmd.ErrOrStderr(), "Snapshot for %s/%s: events=%d, nodes=%d, failed reads=%d\n",
					snap.Namespace, snap.PodName, len(snap.Events), len(snap.Nodes), len(snap.Errors))
			}
			if output == "snapshot" {
				return writeJSON(cmd, snap)
			}

			if verbose {
				fmt.Fprintf(cmd.ErrOrStderr(), "Diagnosing %s/%s\n", snap.Namespace, snap.PodName)
			}
			d := diagnose.Diagnose(snap)
			if verbose {
				fmt.Fprintf(cmd.ErrOrStderr(), "Diagnosis complete: findings=%d, root causes=%d\n", len(d.Findings), len(d.RootCauses))
			}
			switch output {
			case "json":
				return writeJSON(cmd, d)
			case "html":
				return diagnose.RenderHTML(cmd.OutOrStdout(), d, snap)
			}
			diagnose.Render(cmd.OutOrStdout(), d)
			return nil
		},
	}

	configFlags.AddFlags(cmd.Flags())
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "Show detailed progress on stderr")
	cmd.Flags().DurationVar(&timeout, "connect-timeout", cluster.DefaultTimeout, "how long to wait for the cluster to answer")
	cmd.Flags().StringVarP(&output, "output", "o", "text", "what to print: text (the chain), json (the diagnosis), html (a report page) or snapshot (the collected evidence)")
	cmd.Flags().StringVar(&from, "from", "", "diagnose a saved snapshot file instead of a live pod")
	return cmd
}

func readSnapshot(path string) (*snapshot.Snapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	snap, err := snapshot.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s is %w", path, err)
	}
	return snap, nil
}

func writeJSON(cmd *cobra.Command, v any) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
