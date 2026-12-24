package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"time"
)

const (
	modeEnforce   = "Enforce"
	resyncPeriod  = 5 * time.Minute
	maxInStatus   = 50 // keeps the object small; the count is always complete
	debounceDelay = 500 * time.Millisecond
)

// Controller compares the cluster with the SecurityBaseline objects. Each pass
// starts from the current state, so a missed event is caught by the next one.
type Controller struct {
	kube    *Kube
	metrics *Metrics
	log     *slog.Logger
}

func (c *Controller) run(ctx context.Context) {
	wake := make(chan struct{}, 1)
	notify := func() {
		select {
		case wake <- struct{}{}:
		default: // a pass is already pending
		}
	}
	for _, path := range []string{baselineAPI + "/securitybaselines", deploymentsAPI + "/deployments"} {
		go c.watchForever(ctx, path, notify)
	}

	resync := time.NewTicker(resyncPeriod)
	defer resync.Stop()
	notify()
	for {
		select {
		case <-ctx.Done():
			return
		case <-resync.C:
		case <-wake:
			// Group the burst of events produced by one rollout.
			time.Sleep(debounceDelay)
			select {
			case <-wake:
			default:
			}
		}
		if err := c.reconcileAll(ctx); err != nil {
			c.metrics.failed()
			c.log.Error("reconcile failed, will retry", "error", err)
			time.AfterFunc(10*time.Second, notify)
		}
	}
}

func (c *Controller) watchForever(ctx context.Context, path string, notify func()) {
	for ctx.Err() == nil {
		if err := c.kube.watch(ctx, path, notify); err != nil && ctx.Err() == nil {
			c.log.Warn("watch ended", "path", path, "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
			}
		}
	}
}

func (c *Controller) reconcileAll(ctx context.Context) error {
	baselines, err := c.kube.baselines(ctx)
	if err != nil {
		return err
	}
	var errs []error
	counts := map[string]map[string]int{}
	for _, b := range baselines {
		status, err := c.reconcile(ctx, b)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s/%s: %w", b.Metadata.Namespace, b.Metadata.Name, err))
			continue
		}
		counts[b.Metadata.Namespace] = countByRule(status)
	}
	c.metrics.set(counts, len(errs) == 0)
	return errors.Join(errs...)
}

// reconcile handles one baseline and returns every violation that remains.
func (c *Controller) reconcile(ctx context.Context, b SecurityBaseline) ([]Violation, error) {
	deployments, err := c.kube.deployments(ctx, b.Metadata.Namespace)
	if err != nil {
		return nil, err
	}

	var remaining []Violation
	var errs []error
	workloads, compliant := 0, 0
	for _, d := range deployments {
		if slices.Contains(b.Spec.Exclude, d.Metadata.Name) {
			continue
		}
		workloads++
		violations := evaluate(d)

		if b.Spec.Mode == modeEnforce {
			if patch := remediation(d, violations); patch != nil {
				if err := c.kube.patchDeployment(ctx, d, patch); err != nil {
					errs = append(errs, err)
				} else {
					fixed := fixedRules(violations)
					violations = slices.DeleteFunc(violations, func(v Violation) bool { return v.Fixable })
					c.metrics.remediated(d.Metadata.Namespace)
					c.log.Info("deployment remediated", "namespace", d.Metadata.Namespace, "deployment", d.Metadata.Name, "rules", fixed)
					if err := c.kube.event(ctx, d, "SecurityRemediated", "Corrected: "+strings.Join(fixed, ", ")); err != nil {
						c.log.Warn("event not recorded", "error", err)
					}
				}
			}
		}
		if len(violations) == 0 {
			compliant++
		}
		remaining = append(remaining, violations...)
	}

	status := buildStatus(b, workloads, compliant, remaining, time.Now())
	if !reflect.DeepEqual(status, b.Status) {
		if err := c.kube.patchStatus(ctx, b, status); err != nil {
			errs = append(errs, err)
		}
	}
	return remaining, errors.Join(errs...)
}

func buildStatus(b SecurityBaseline, workloads, compliant int, violations []Violation, now time.Time) BaselineStatus {
	cond := Condition{
		Type: "Compliant", Status: "True", Reason: "AllWorkloadsCompliant",
		Message:            fmt.Sprintf("%d/%d Deployments compliant", compliant, workloads),
		LastTransitionTime: now.UTC().Format(time.RFC3339),
		ObservedGeneration: b.Metadata.Generation,
	}
	if len(violations) > 0 {
		cond.Status, cond.Reason = "False", "ViolationsFound"
	}
	// The transition time only moves when the status really changes.
	for _, old := range b.Status.Conditions {
		if old.Type == cond.Type && old.Status == cond.Status {
			cond.LastTransitionTime = old.LastTransitionTime
		}
	}
	shown := violations[:min(len(violations), maxInStatus)]
	if shown == nil {
		shown = []Violation{}
	}
	return BaselineStatus{
		ObservedGeneration: b.Metadata.Generation,
		Workloads:          workloads,
		CompliantWorkloads: compliant,
		ViolationCount:     len(violations),
		Violations:         shown,
		Conditions:         []Condition{cond},
	}
}

func countByRule(violations []Violation) map[string]int {
	counts := map[string]int{}
	for _, v := range violations {
		counts[v.Rule]++
	}
	return counts
}

func fixedRules(violations []Violation) []string {
	var rules []string
	for _, v := range violations {
		if v.Fixable && !slices.Contains(rules, v.Rule) {
			rules = append(rules, v.Rule)
		}
	}
	return rules
}
