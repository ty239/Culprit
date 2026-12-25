package ui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/culprit/culprit/internal/cluster"
	"github.com/culprit/culprit/internal/collect"
	"github.com/culprit/culprit/internal/snapshot"
)

// The diagnose package's fixtures double as the saved snapshots.
const fixtures = "../diagnose/testdata"

func offline() (*cluster.Connection, error) {
	return nil, errors.New("connection refused")
}

// liveWith returns a Connect func for a fake cluster holding the pods of
// the named fixtures.
func liveWith(t *testing.T, names ...string) func() (*cluster.Connection, error) {
	t.Helper()
	var pods []runtime.Object
	for _, name := range names {
		snap, err := readSnapshot(fixtures + "/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		pods = append(pods, snap.Pod)
	}
	client := fake.NewSimpleClientset(pods...)
	return func() (*cluster.Connection, error) {
		return &cluster.Connection{
			Client:        client,
			Context:       "kind-test",
			Server:        "https://127.0.0.1:6443",
			Namespace:     "default",
			ServerVersion: "v1.33.0",
		}, nil
	}
}

func do(t *testing.T, s *Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = "127.0.0.1:8080"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func TestSavedSnapshots_List(t *testing.T) {
	s := &Server{Connect: offline, SnapshotDir: fixtures}
	rec := do(t, s, "GET", "/api/snapshots", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	got := decode[struct{ Snapshots []SavedSnapshot }](t, rec)
	byName := map[string]SavedSnapshot{}
	for _, s := range got.Snapshots {
		byName[s.Name] = s
	}
	if s := byName["storage-api"]; s.Status != "Pending" || s.Healthy {
		t.Errorf("storage-api = %+v, want Pending and not healthy", s)
	}
	if s := byName["my-app"]; !s.Healthy {
		t.Errorf("my-app = %+v, want healthy", s)
	}
}

func TestSavedSnapshot_Diagnosed(t *testing.T) {
	s := &Server{Connect: offline, SnapshotDir: fixtures}
	rec := do(t, s, "GET", "/api/snapshots/storage-api", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	r := decode[Result](t, rec)
	if r.Source != "saved" || r.Label != "storage-api.json" {
		t.Errorf("source, label = %q, %q", r.Source, r.Label)
	}
	if len(r.Diagnosis.RootCauses) != 1 {
		t.Errorf("root causes = %v, want one", r.Diagnosis.RootCauses)
	}
	if !strings.Contains(r.Report, "<title>storage-api: Pending · Culprit</title>") {
		t.Error("report is not the CLI's HTML page")
	}
	if !strings.HasPrefix(r.Text, "Pod default/storage-api: Pending") {
		t.Errorf("text starts %q", r.Text[:min(len(r.Text), 60)])
	}
}

func TestSavedSnapshot_OnlyNamesFromTheFolder(t *testing.T) {
	s := &Server{Connect: offline, SnapshotDir: fixtures}
	for _, name := range []string{"..%2Fdiagnose_test", "..", "no-such-pod", ".hidden", "C:%5Cwindows"} {
		// 404 from the handler, or a redirect from the router cleaning
		// the path; never a file.
		rec := do(t, s, "GET", "/api/snapshots/"+name, "")
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusTemporaryRedirect {
			t.Errorf("%s: status %d, want 404 or a redirect", name, rec.Code)
		}
	}
}

func TestDiagnoseFile(t *testing.T) {
	s := &Server{Connect: offline}
	b, err := os.ReadFile(fixtures + "/crash-api.json")
	if err != nil {
		t.Fatal(err)
	}
	rec := do(t, s, "POST", "/api/diagnose?name=crash.json", string(b))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	r := decode[Result](t, rec)
	if r.Source != "file" || r.Label != "crash.json" || r.Diagnosis.Status != "CrashLoopBackOff" {
		t.Errorf("got %s %s %s", r.Source, r.Label, r.Diagnosis.Status)
	}

	for _, bad := range []string{"{}", "not json"} {
		if rec := do(t, s, "POST", "/api/diagnose", bad); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%q: status %d, want 422", bad, rec.Code)
		}
	}
}

func TestCluster_Offline(t *testing.T) {
	s := &Server{Connect: offline}
	rec := do(t, s, "GET", "/api/cluster", "")
	info := decode[ClusterInfo](t, rec)
	if rec.Code != http.StatusOK || info.Connected || !strings.Contains(info.Error, "refused") {
		t.Errorf("status %d, info %+v", rec.Code, info)
	}
	if rec := do(t, s, "GET", "/api/pods", ""); rec.Code != http.StatusBadGateway {
		t.Errorf("pods: status %d, want 502", rec.Code)
	}
	if rec := do(t, s, "POST", "/api/collect", `{"pod":"crash-api"}`); rec.Code != http.StatusBadGateway {
		t.Errorf("collect: status %d, want 502", rec.Code)
	}
}

func TestLive_PodsAndCollect(t *testing.T) {
	s := &Server{
		Connect: liveWith(t, "crash-api", "my-app"),
		Collector: func(conn *cluster.Connection) *collect.Collector {
			c := collect.New(conn.Client)
			c.FetchLogs = func(context.Context, string, string, *corev1.PodLogOptions) (string, error) {
				return "ModuleNotFoundError: No module named 'uvicorn'", nil
			}
			return c
		},
	}

	info := decode[ClusterInfo](t, do(t, s, "GET", "/api/cluster", ""))
	if !info.Connected || info.Context != "kind-test" || info.Namespace != "default" {
		t.Errorf("cluster = %+v", info)
	}

	pods := decode[struct {
		Namespace string
		Pods      []PodSummary
	}](t, do(t, s, "GET", "/api/pods", ""))
	if pods.Namespace != "default" || len(pods.Pods) != 2 {
		t.Fatalf("pods = %+v", pods)
	}
	if p := pods.Pods[0]; p.Name != "crash-api" || p.Status != "CrashLoopBackOff" || p.Healthy {
		t.Errorf("first pod = %+v", p)
	}
	if p := pods.Pods[1]; !strings.HasPrefix(p.Name, "my-app-") || !p.Healthy || p.Ready != "1/1" {
		t.Errorf("second pod = %+v", p)
	}

	rec := do(t, s, "POST", "/api/collect", `{"namespace":"default","pod":"crash-api"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("collect: status %d: %s", rec.Code, rec.Body)
	}
	r := decode[Result](t, rec)
	if r.Source != "live" || r.Snapshot.Context != "kind-test" || len(r.Diagnosis.Findings) == 0 {
		t.Errorf("got %s %q, %d findings", r.Source, r.Snapshot.Context, len(r.Diagnosis.Findings))
	}

	// A saved live snapshot must load in the CLI with --from.
	b, _ := json.Marshal(r.Snapshot)
	if _, err := snapshot.Parse(b); err != nil {
		t.Errorf("snapshot from the page doesn't parse: %v", err)
	}

	if rec := do(t, s, "POST", "/api/collect", `{"pod":"nope"}`); rec.Code != http.StatusBadGateway ||
		!strings.Contains(rec.Body.String(), "not found") {
		t.Errorf("missing pod: status %d, body %s", rec.Code, rec.Body)
	}
	if rec := do(t, s, "POST", "/api/collect", `{}`); rec.Code != http.StatusBadRequest {
		t.Errorf("no pod: status %d, want 400", rec.Code)
	}
}

func TestLocalOnly(t *testing.T) {
	s := &Server{Connect: offline}
	for host, want := range map[string]int{
		"127.0.0.1:8080":   http.StatusOK,
		"localhost:8080":   http.StatusOK,
		"[::1]:8080":       http.StatusOK,
		"evil.example":     http.StatusForbidden,
		"192.168.1.5:8080": http.StatusForbidden,
	} {
		req := httptest.NewRequest("GET", "/api/cluster", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("Host %s: status %d, want %d", host, rec.Code, want)
		}
	}
}

func TestIndex(t *testing.T) {
	rec := do(t, &Server{Connect: offline}, "GET", "/", "")
	// Built or not, the root answers with a page.
	if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Errorf("content type %q", rec.Header().Get("Content-Type"))
	}
	if rec.Code != http.StatusOK && rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d", rec.Code)
	}
}
