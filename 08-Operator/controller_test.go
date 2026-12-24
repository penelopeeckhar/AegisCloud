package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeAPI answers like the API server and records what the operator writes.
type fakeAPI struct {
	mode, exclude string
	patchCode     int
	patches       []string
	events        int
	status        BaselineStatus
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/securitybaselines"):
		fmt.Fprintf(w, `{"items":[{"metadata":{"name":"default","namespace":"demo","generation":3},"spec":{"mode":%q,"exclude":[%s]}}]}`, f.mode, f.exclude)
	case r.Method == http.MethodGet:
		fmt.Fprintf(w, `{"items":[
			{"metadata":{"name":"good","namespace":"demo"},"spec":{"template":{"spec":%s}}},
			{"metadata":{"name":"bad","namespace":"demo","resourceVersion":"7"},"spec":{"template":{"spec":{"containers":[{"name":"app","image":"nginx"}]}}}}]}`, compliantPod)
	case strings.HasSuffix(r.URL.Path, "/status"):
		var p struct{ Status BaselineStatus }
		_ = json.Unmarshal(body, &p)
		f.status = p.Status
	case r.Method == http.MethodPatch:
		if f.patchCode != 0 {
			w.WriteHeader(f.patchCode)
			return
		}
		f.patches = append(f.patches, r.URL.Path)
	case strings.HasSuffix(r.URL.Path, "/events"):
		f.events++
	}
}

func pass(t *testing.T, f *fakeAPI) (*Metrics, error) {
	t.Helper()
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := &Controller{kube: &Kube{base: srv.URL, http: srv.Client()}, metrics: newMetrics(), log: slog.New(slog.DiscardHandler)}
	return c.metrics, c.reconcileAll(context.Background())
}

func TestAuditOnlyReports(t *testing.T) {
	f := &fakeAPI{mode: "Audit"}
	if _, err := pass(t, f); err != nil {
		t.Fatal(err)
	}
	if len(f.patches) != 0 {
		t.Errorf("Audit mode changed %v", f.patches)
	}
	s := f.status
	if s.Workloads != 2 || s.CompliantWorkloads != 1 || s.ViolationCount != 6 || s.ObservedGeneration != 3 || s.Conditions[0].Status != "False" {
		t.Errorf("unexpected status: %+v", s)
	}
}

func TestEnforceFixesOnlySafeRules(t *testing.T) {
	f := &fakeAPI{mode: modeEnforce}
	m, err := pass(t, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.patches) != 1 || !strings.HasSuffix(f.patches[0], "/deployments/bad") || f.events != 1 {
		t.Errorf("patches %v, events %d", f.patches, f.events)
	}
	if f.status.ViolationCount != 4 {
		t.Errorf("4 violations need a human decision, got %d", f.status.ViolationCount)
	}
	rec := httptest.NewRecorder()
	m.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, line := range []string{
		`aegis_baseline_violations{workload_namespace="demo",rule="mutable-image-tag"} 1`,
		`aegis_baseline_violations{workload_namespace="demo",rule="seccomp-profile"} 0`,
		`aegis_baseline_remediations_total{workload_namespace="demo"} 1`,
	} {
		if !strings.Contains(rec.Body.String(), line) {
			t.Errorf("missing metric %s", line)
		}
	}
}

func TestExcludedDeploymentIsIgnored(t *testing.T) {
	f := &fakeAPI{mode: modeEnforce, exclude: `"bad"`}
	if _, err := pass(t, f); err != nil {
		t.Fatal(err)
	}
	if len(f.patches) != 0 || f.status.Workloads != 1 || f.status.Conditions[0].Status != "True" {
		t.Errorf("patches %v, status %+v", f.patches, f.status)
	}
}

func TestConflictIsRetriedNotHidden(t *testing.T) {
	f := &fakeAPI{mode: modeEnforce, patchCode: http.StatusConflict}
	m, err := pass(t, f)
	if err == nil || m.ready {
		t.Error("a failed patch must be reported so that the pass is retried")
	}
	if f.status.ViolationCount != 6 {
		t.Errorf("the violations are still there, got %d", f.status.ViolationCount)
	}
}

func TestTransitionTimeIsStable(t *testing.T) {
	var b SecurityBaseline
	b.Status = buildStatus(b, 1, 1, nil, time.Unix(0, 0))
	if s := buildStatus(b, 2, 2, nil, time.Now()); s.Conditions[0].LastTransitionTime != b.Status.Conditions[0].LastTransitionTime {
		t.Error("transition time moved although the status did not change")
	}
}
