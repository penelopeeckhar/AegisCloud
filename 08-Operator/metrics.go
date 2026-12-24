package main

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"
)

// Metrics are exposed in the Prometheus text format.
type Metrics struct {
	mu           sync.Mutex
	ready        bool
	violations   map[string]map[string]int // namespace -> rule -> count
	remediations map[string]int            // namespace -> total
	errors       int
}

func newMetrics() *Metrics {
	return &Metrics{violations: map[string]map[string]int{}, remediations: map[string]int{}}
}

func (m *Metrics) set(violations map[string]map[string]int, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.violations = violations
	m.ready = m.ready || ok
}

func (m *Metrics) remediated(namespace string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.remediations[namespace]++
}

func (m *Metrics) failed() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.errors++
}

func (m *Metrics) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if !m.ready {
			http.Error(w, "no successful pass yet", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprintln(w, "# HELP aegis_baseline_violations Security baseline violations per rule.")
		fmt.Fprintln(w, "# TYPE aegis_baseline_violations gauge")
		for _, ns := range slices.Sorted(maps.Keys(m.violations)) {
			for _, rule := range allRules { // zeros included, so an alert can resolve
				fmt.Fprintf(w, "aegis_baseline_violations{workload_namespace=%q,rule=%q} %d\n", ns, rule, m.violations[ns][rule])
			}
		}
		fmt.Fprintln(w, "# HELP aegis_baseline_remediations_total Deployments corrected by the operator.")
		fmt.Fprintln(w, "# TYPE aegis_baseline_remediations_total counter")
		for _, ns := range slices.Sorted(maps.Keys(m.violations)) {
			fmt.Fprintf(w, "aegis_baseline_remediations_total{workload_namespace=%q} %d\n", ns, m.remediations[ns])
		}
		fmt.Fprintln(w, "# HELP aegis_baseline_reconcile_errors_total Failed passes.")
		fmt.Fprintln(w, "# TYPE aegis_baseline_reconcile_errors_total counter")
		fmt.Fprintf(w, "aegis_baseline_reconcile_errors_total %d\n", m.errors)
	})
	return mux
}
