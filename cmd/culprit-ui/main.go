// Command culprit-ui opens a local web page for trying Culprit: diagnose
// pods in the live cluster, the saved test snapshots, or a snapshot file.
// It listens on localhost only and, like kubectl-culprit, only reads.
package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericclioptions"

	"github.com/culprit/culprit/internal/cluster"
	"github.com/culprit/culprit/internal/ui"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {

	// The same cluster flags as kubectl: --kubeconfig, --context, -n, ...

	configFlags := genericclioptions.NewConfigFlags(true)
	var (
		port      int
		timeout   = 3 * time.Second
		snapshots string
	)

	cmd := &cobra.Command{
		Use:   "culprit-ui",
		Short: "Open a local page for trying Culprit on live pods and saved snapshots",
		Example: `  culprit-ui                          # http://127.0.0.1:8080
  culprit-ui --port 9000 --context kind-culprit
  culprit-ui --snapshots ./my-snapshots`,
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			srv := &ui.Server{
				Connect: func() (*cluster.Connection, error) {
					return cluster.Connect(configFlags, timeout)
				},
				SnapshotDir: snapshots,
			}
			// Loopback only: the page shows pod logs and can read the cluster.
			ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				return fmt.Errorf("listen on port %d: %w", port, err)
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Culprit UI: http://%s  (Ctrl+C to stop)\n", ln.Addr())
			server := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
			return server.Serve(ln)
		},
	}

	configFlags.AddFlags(cmd.Flags())
	cmd.Flags().IntVar(&port, "port", 8080, "port to listen on (always on 127.0.0.1)")
	cmd.Flags().DurationVar(&timeout, "connect-timeout", timeout, "how long to wait for the cluster to answer")
	cmd.Flags().StringVar(&snapshots, "snapshots", "internal/diagnose/testdata", "folder of saved snapshots (*.json) to offer")
	return cmd
}
