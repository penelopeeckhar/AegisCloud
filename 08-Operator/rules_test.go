package main

import (
	"encoding/json"
	"slices"
	"testing"
)

const compliantPod = `{"securityContext":{"runAsNonRoot":true,"seccompProfile":{"type":"RuntimeDefault"}},
  "containers":[{"name":"app","image":"localhost:5001/app:1.2","resources":{"limits":{"memory":"64Mi"}},
  "securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}`

func deployment(t *testing.T, pod string) Deployment {
	t.Helper()
	var d Deployment
	raw := `{"metadata":{"name":"web","namespace":"demo","resourceVersion":"7"},"spec":{"template":{"spec":` + pod + `}}}`
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func rulesOf(vs []Violation) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Rule)
	}
	return out
}

func TestEvaluate(t *testing.T) {
	cases := map[string]struct {
		pod  string
		want []string
	}{
		"compliant": {compliantPod, nil},
		"nothing set": {`{"containers":[{"name":"app","image":"nginx"}]}`,
			[]string{ruleEscalation, ruleSeccomp, ruleNonRoot, ruleDropAll, ruleMutableTag, ruleMemoryLimit}},
		"container overrides pod": {`{"securityContext":{"runAsNonRoot":true,"seccompProfile":{"type":"RuntimeDefault"}},
			"containers":[{"name":"app","image":"app:1","resources":{"limits":{"memory":"1Gi"}},"securityContext":{
			"allowPrivilegeEscalation":false,"runAsNonRoot":false,"seccompProfile":{"type":"Unconfined"},"capabilities":{"drop":["all"]}}}]}`,
			[]string{ruleSeccomp, ruleNonRoot}},
		"init container is checked": {`{"initContainers":[{"name":"init","image":"busybox:latest"}],` + compliantPod[1:],
			[]string{ruleEscalation, ruleDropAll, ruleMutableTag, ruleMemoryLimit}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := rulesOf(evaluate(deployment(t, c.pod))); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestMutableTag(t *testing.T) {
	for image, want := range map[string]bool{
		"nginx": true, "nginx:latest": true, "nginx:1.27": false,
		"localhost:5001/app": true, "localhost:5001/app:2": false,
		"nginx@sha256:abc": false, "nginx:latest@sha256:abc": false,
	} {
		if got := mutableTag(image); got != want {
			t.Errorf("mutableTag(%q) = %v, want %v", image, got, want)
		}
	}
}

func TestRemediation(t *testing.T) {
	d := deployment(t, `{"containers":[{"name":"app","image":"nginx"}]}`)
	got, _ := json.Marshal(remediation(d, evaluate(d)))
	want := `{"metadata":{"resourceVersion":"7"},"spec":{"template":{"spec":{` +
		`"containers":[{"name":"app","securityContext":{"allowPrivilegeEscalation":false}}],` +
		`"securityContext":{"seccompProfile":{"type":"RuntimeDefault"}}}}}}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if ok := deployment(t, compliantPod); remediation(ok, evaluate(ok)) != nil {
		t.Error("a compliant Deployment must not be patched")
	}
}

// Fixing these would be refused by the API server or override a choice.
func TestNotFixable(t *testing.T) {
	d := deployment(t, `{"securityContext":{"seccompProfile":{"type":"Unconfined"}},
		"containers":[{"name":"a","image":"a:1","securityContext":{"privileged":true}},
		{"name":"b","image":"b:1","securityContext":{"capabilities":{"add":["CAP_SYS_ADMIN"]}}}]}`)
	if patch := remediation(d, evaluate(d)); patch != nil {
		t.Errorf("unexpected patch: %v", patch)
	}
}
