// Package ui serves a local web page for trying Culprit: diagnose a pod in
// the live cluster, a saved snapshot from a folder, or a snapshot file you
// drop on the page. It is a thin layer over collect and diagnose and draws
// no conclusions of its own; like the CLI, it only ever reads the cluster.
package ui

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/culprit/culprit/internal/cluster"
	"github.com/culprit/culprit/internal/collect"
	"github.com/culprit/culprit/internal/diagnose"
	"github.com/culprit/culprit/internal/snapshot"
)

// dist holds the built web app (web/, built with `npm run build`) in
// dist/app. Before the first build only dist/README.txt is there, and the
// page says how to build it.
//
//go:embed all:dist
var dist embed.FS

// maxUpload caps a dropped snapshot file. Real snapshots are well under 1 MiB.
const maxUpload = 32 << 20

// requestTimeout bounds every read the page asks the cluster for.
const requestTimeout = 30 * time.Second

// Server answers the page's requests.
type Server struct {
	// Connect returns a checked connection to the cluster. It is called on
	// every live request, so a cluster started after the page was opened
	// is picked up without a restart.
	Connect func() (*cluster.Connection, error)

	// SnapshotDir is the folder of saved snapshots (*.json) the page
	// offers. Empty means none.
	SnapshotDir string

	// Collector, if set, replaces collect.New for live pods. Tests use it
	// to supply logs.
	Collector func(conn *cluster.Connection) *collect.Collector
}

// Handler returns the page and its API. It only answers requests addressed
// to localhost, so another website can't reach it through DNS rebinding.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", app())
	mux.HandleFunc("GET /api/cluster", s.clusterInfo)
	mux.HandleFunc("GET /api/pods", s.pods)
	mux.HandleFunc("POST /api/collect", s.collect)
	mux.HandleFunc("GET /api/snapshots", s.snapshots)
	mux.HandleFunc("GET /api/snapshots/{name}", s.savedSnapshot)
	mux.HandleFunc("POST /api/diagnose", s.diagnoseFile)
	return localOnly(mux)
}

// Result is one diagnosis with every way the CLI can show it.
type Result struct {
	Source    string              `json:"source"` // "live", "saved" or "file"
	Label     string              `json:"label"`  // the context, or the file name
	Snapshot  *snapshot.Snapshot  `json:"snapshot"`
	Diagnosis *diagnose.Diagnosis `json:"diagnosis"`
	Text      string              `json:"text"`   // what `-o text` prints
	Report    string              `json:"report"` // what `-o html` prints
}

func newResult(source, label string, snap *snapshot.Snapshot) (*Result, error) {
	d := diagnose.Diagnose(snap)
	var page strings.Builder
	if err := diagnose.RenderHTML(&page, d, snap); err != nil {
		return nil, fmt.Errorf("render report: %w", err)
	}
	return &Result{
		Source:    source,
		Label:     label,
		Snapshot:  snap,
		Diagnosis: d,
		Text:      d.String(),
		Report:    page.String(),
	}, nil
}

// app serves the built web app, or a page saying how to build it.
func app() http.Handler {
	files, err := fs.Sub(dist, "dist/app")
	if err == nil {
		_, err = fs.Stat(files, "index.html")
	}
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, notBuiltPage)
		})
	}
	static := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The asset names carry a content hash; index.html doesn't, so it
		// must never be cached or a rebuilt app wouldn't show.
		if !strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		static.ServeHTTP(w, r)
	})
}

const notBuiltPage = `<!doctype html><meta charset="utf-8"><title>Culprit UI not built</title>
<body style="font:15px/1.6 system-ui,sans-serif;max-width:560px;margin:10vh auto;padding:0 24px">
<h1 style="font-size:22px">The web app hasn't been built yet</h1>
<p>Build it once, then build culprit-ui again so it's embedded:</p>
<pre style="background:#eef0f3;padding:12px 16px;border-radius:8px">cd web
npm install
npm run build
cd ..
go build -o culprit-ui.exe ./cmd/culprit-ui</pre>
<p>The API is already running: try <a href="/api/cluster">/api/cluster</a>.</p>`

// ClusterInfo says whether the cluster answered, and which one it is.
type ClusterInfo struct {
	Connected bool   `json:"connected"`
	Context   string `json:"context,omitempty"`
	Server    string `json:"server,omitempty"`
	Version   string `json:"version,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Error     string `json:"error,omitempty"`
}

func (s *Server) clusterInfo(w http.ResponseWriter, _ *http.Request) {
	conn, err := s.Connect()
	if err != nil {
		// Not a failed request: "the cluster is down" is the answer.
		writeJSON(w, http.StatusOK, ClusterInfo{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ClusterInfo{
		Connected: true,
		Context:   conn.Context,
		Server:    conn.Server,
		Version:   conn.ServerVersion,
		Namespace: conn.Namespace,
	})
}

// PodSummary is one row of the pod list.
type PodSummary struct {
	Name     string    `json:"name"`
	Status   string    `json:"status"`  // as diagnose names it, e.g. "CrashLoopBackOff"
	Healthy  bool      `json:"healthy"` // as diagnose judges it from the pod alone
	Ready    string    `json:"ready"`   // e.g. "0/1"
	Restarts int32     `json:"restarts"`
	Created  time.Time `json:"created"`
}

func (s *Server) pods(w http.ResponseWriter, r *http.Request) {
	conn, err := s.Connect()
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	ns := r.URL.Query().Get("namespace")
	if ns == "" {
		ns = conn.Namespace
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	list, err := conn.Client.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Errorf("list pods in %q: %w", ns, err))
		return
	}

	now := time.Now().UTC()
	pods := make([]PodSummary, 0, len(list.Items))
	for i := range list.Items {
		pods = append(pods, summarize(&list.Items[i], now))
	}
	sort.Slice(pods, func(i, j int) bool { return pods[i].Name < pods[j].Name })
	writeJSON(w, http.StatusOK, map[string]any{"namespace": ns, "pods": pods})
}

// summarize describes a pod for the list. Status and health come from
// diagnosing the pod on its own, so the list agrees with what a full
// diagnosis will say about it.
func summarize(pod *corev1.Pod, now time.Time) PodSummary {
	d := diagnose.Diagnose(&snapshot.Snapshot{
		CollectedAt: now,
		Namespace:   pod.Namespace,
		PodName:     pod.Name,
		Pod:         pod,
	})
	ready, restarts := 0, int32(0)
	for _, st := range pod.Status.ContainerStatuses {
		if st.Ready {
			ready++
		}
		restarts += st.RestartCount
	}
	return PodSummary{
		Name:     pod.Name,
		Status:   d.Status,
		Healthy:  d.Healthy,
		Ready:    fmt.Sprintf("%d/%d", ready, len(pod.Spec.Containers)),
		Restarts: restarts,
		Created:  pod.CreationTimestamp.UTC(),
	}
}

func (s *Server) collect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Namespace string `json:"namespace"`
		Pod       string `json:"pod"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("read request: %w", err))
		return
	}
	if req.Pod == "" {
		writeError(w, http.StatusBadRequest, errors.New("select a pod or enter its name before starting a diagnosis"))
		return
	}
	conn, err := s.Connect()
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	ns := req.Namespace
	if ns == "" {
		ns = conn.Namespace
	}

	c := collect.New(conn.Client)
	if s.Collector != nil {
		c = s.Collector(conn)
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	snap, err := c.Collect(ctx, ns, req.Pod)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	snap.Context = conn.Context
	s.writeResult(w, "live", conn.Context, snap)
}

// SavedSnapshot is one file in SnapshotDir.
type SavedSnapshot struct {
	Name    string `json:"name"` // file name without .json
	Pod     string `json:"pod"`
	Status  string `json:"status"`
	Healthy bool   `json:"healthy"`
}

func (s *Server) snapshots(w http.ResponseWriter, _ *http.Request) {
	out := []SavedSnapshot{}
	if s.SnapshotDir == "" {
		writeJSON(w, http.StatusOK, map[string]any{"dir": "", "snapshots": out})
		return
	}
	files, err := filepath.Glob(filepath.Join(s.SnapshotDir, "*.json"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for _, f := range files {
		snap, err := readSnapshot(f)
		if err != nil {
			continue // not every JSON file is a snapshot
		}
		d := diagnose.Diagnose(snap)
		out = append(out, SavedSnapshot{
			Name:    strings.TrimSuffix(filepath.Base(f), ".json"),
			Pod:     snap.PodName,
			Status:  d.Status,
			Healthy: d.Healthy,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"dir": s.SnapshotDir, "snapshots": out})
}

func (s *Server) savedSnapshot(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	// Only plain names from the folder: no paths, no climbing out of it.
	if s.SnapshotDir == "" || name == "" || name != filepath.Base(name) ||
		strings.ContainsAny(name, `/\:`) || strings.HasPrefix(name, ".") {
		writeError(w, http.StatusNotFound, fmt.Errorf("no saved snapshot %q", name))
		return
	}
	snap, err := readSnapshot(filepath.Join(s.SnapshotDir, name+".json"))
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, fmt.Errorf("no saved snapshot %q", name))
		return
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	s.writeResult(w, "saved", name+".json", snap)
}

func (s *Server) diagnoseFile(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpload))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("read file: %w", err))
		return
	}
	snap, err := snapshot.Parse(b)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, fmt.Errorf("cannot diagnose this file: %w", err))
		return
	}
	label := r.URL.Query().Get("name")
	if label == "" {
		label = "dropped file"
	}
	s.writeResult(w, "file", label, snap)
}

func (s *Server) writeResult(w http.ResponseWriter, source, label string, snap *snapshot.Snapshot) {
	res, err := newResult(source, label, snap)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func readSnapshot(path string) (*snapshot.Snapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	snap, err := snapshot.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return snap, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// localOnly refuses requests whose Host isn't localhost or a loopback
// address. The server only listens on loopback, but a browser can still be
// tricked into sending a page's requests to it under another name.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "the Culprit UI only answers on localhost", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
