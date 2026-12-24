package main

import "strings"

// Rule names, used in the status, the events and the metrics.
const (
	rulePrivileged  = "privileged-container"
	ruleEscalation  = "privilege-escalation"
	ruleSeccomp     = "seccomp-profile"
	ruleNonRoot     = "run-as-non-root"
	ruleDropAll     = "drop-all-capabilities"
	ruleMutableTag  = "mutable-image-tag"
	ruleMemoryLimit = "memory-limit"
)

var allRules = []string{
	rulePrivileged, ruleEscalation, ruleSeccomp, ruleNonRoot,
	ruleDropAll, ruleMutableTag, ruleMemoryLimit,
}

// Violation is one rule broken by one container of one Deployment.
type Violation struct {
	Deployment string `json:"deployment"`
	Container  string `json:"container"`
	Rule       string `json:"rule"`
	// Fixable is true when the operator can correct the field without risking
	// to break the application (see remediation).
	Fixable bool `json:"fixable"`
}

// evaluate checks a Deployment against the baseline. It has no side effect.
func evaluate(d Deployment) []Violation {
	var out []Violation
	pod := d.Spec.Template.Spec

	check := func(c Container) {
		add := func(rule string, fixable bool) {
			out = append(out, Violation{d.Metadata.Name, c.Name, rule, fixable})
		}
		sc := c.SecurityContext
		if sc == nil {
			sc = &ContainerSecurity{}
		}

		if isTrue(sc.Privileged) {
			add(rulePrivileged, false)
		}
		if sc.AllowPrivilegeEscalation == nil || *sc.AllowPrivilegeEscalation {
			// The API server rejects allowPrivilegeEscalation=false on a
			// container that is privileged or adds SYS_ADMIN.
			add(ruleEscalation, !isTrue(sc.Privileged) && !addsSysAdmin(sc))
		}
		if !seccompOK(sc.Seccomp) && (sc.Seccomp != nil || !seccompOK(podSeccomp(pod))) {
			// Only an absent profile is filled in. An explicit "Unconfined" is a
			// decision somebody made: report it, do not override it.
			add(ruleSeccomp, sc.Seccomp == nil && podSeccomp(pod) == nil)
		}
		if !nonRoot(pod, sc) {
			add(ruleNonRoot, false)
		}
		if !dropsAll(sc) {
			add(ruleDropAll, false)
		}
		if mutableTag(c.Image) {
			add(ruleMutableTag, false)
		}
		if c.Resources.Limits["memory"] == nil {
			add(ruleMemoryLimit, false)
		}
	}
	for _, c := range pod.InitContainers {
		check(c)
	}
	for _, c := range pod.Containers {
		check(c)
	}
	return out
}

// remediation builds the strategic merge patch that corrects the fixable
// violations, or returns nil when there is nothing to correct.
func remediation(d Deployment, violations []Violation) map[string]any {
	noEscalation := map[string]bool{}
	seccomp := false
	for _, v := range violations {
		if !v.Fixable {
			continue
		}
		switch v.Rule {
		case ruleEscalation:
			noEscalation[v.Container] = true
		case ruleSeccomp:
			seccomp = true
		}
	}
	if len(noEscalation) == 0 && !seccomp {
		return nil
	}

	spec := map[string]any{}
	if seccomp {
		spec["securityContext"] = map[string]any{
			"seccompProfile": map[string]any{"type": "RuntimeDefault"},
		}
	}
	patchContainers := func(key string, containers []Container) {
		var list []any
		for _, c := range containers {
			if noEscalation[c.Name] {
				list = append(list, map[string]any{
					"name":            c.Name,
					"securityContext": map[string]any{"allowPrivilegeEscalation": false},
				})
			}
		}
		if list != nil {
			spec[key] = list
		}
	}
	patchContainers("initContainers", d.Spec.Template.Spec.InitContainers)
	patchContainers("containers", d.Spec.Template.Spec.Containers)

	return map[string]any{
		// The API server refuses the patch if the object changed since we read it.
		"metadata": map[string]any{"resourceVersion": d.Metadata.ResourceVersion},
		"spec":     map[string]any{"template": map[string]any{"spec": spec}},
	}
}

func isTrue(b *bool) bool { return b != nil && *b }

func podSeccomp(p PodSpec) *Seccomp {
	if p.SecurityContext == nil {
		return nil
	}
	return p.SecurityContext.Seccomp
}

func seccompOK(s *Seccomp) bool {
	return s != nil && (s.Type == "RuntimeDefault" || s.Type == "Localhost")
}

// nonRoot: the container setting wins over the pod setting, as in Kubernetes.
func nonRoot(p PodSpec, sc *ContainerSecurity) bool {
	if sc.RunAsNonRoot != nil {
		return *sc.RunAsNonRoot
	}
	return p.SecurityContext != nil && isTrue(p.SecurityContext.RunAsNonRoot)
}

func dropsAll(sc *ContainerSecurity) bool {
	if sc.Capabilities == nil {
		return false
	}
	for _, c := range sc.Capabilities.Drop {
		if strings.EqualFold(c, "ALL") {
			return true
		}
	}
	return false
}

func addsSysAdmin(sc *ContainerSecurity) bool {
	if sc.Capabilities == nil {
		return false
	}
	for _, c := range sc.Capabilities.Add {
		if strings.TrimPrefix(strings.ToUpper(c), "CAP_") == "SYS_ADMIN" {
			return true
		}
	}
	return false
}

// mutableTag: no tag or "latest", unless the image is pinned by digest.
func mutableTag(image string) bool {
	if strings.Contains(image, "@sha256:") {
		return false
	}
	// Look after the last "/": a ":" before it is a registry port.
	name := image[strings.LastIndex(image, "/")+1:]
	_, tag, found := strings.Cut(name, ":")
	return !found || tag == "latest"
}
