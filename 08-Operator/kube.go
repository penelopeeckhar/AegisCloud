package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Only the fields used by the operator are declared. Unknown fields are never
// written back: every change goes through a patch.

type Meta struct {
	Name            string `json:"name"`
	Namespace       string `json:"namespace"`
	UID             string `json:"uid"`
	Generation      int64  `json:"generation"`
	ResourceVersion string `json:"resourceVersion"`
}

type Deployment struct {
	Metadata Meta `json:"metadata"`
	Spec     struct {
		Template struct {
			Spec PodSpec `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
}

type PodSpec struct {
	SecurityContext *PodSecurity `json:"securityContext"`
	InitContainers  []Container  `json:"initContainers"`
	Containers      []Container  `json:"containers"`
}

type PodSecurity struct {
	RunAsNonRoot *bool    `json:"runAsNonRoot"`
	Seccomp      *Seccomp `json:"seccompProfile"`
}

type Container struct {
	Name            string             `json:"name"`
	Image           string             `json:"image"`
	SecurityContext *ContainerSecurity `json:"securityContext"`
	Resources       struct {
		Limits map[string]any `json:"limits"`
	} `json:"resources"`
}

type ContainerSecurity struct {
	Privileged               *bool    `json:"privileged"`
	AllowPrivilegeEscalation *bool    `json:"allowPrivilegeEscalation"`
	RunAsNonRoot             *bool    `json:"runAsNonRoot"`
	Seccomp                  *Seccomp `json:"seccompProfile"`
	Capabilities             *struct {
		Add  []string `json:"add"`
		Drop []string `json:"drop"`
	} `json:"capabilities"`
}

type Seccomp struct {
	Type string `json:"type"`
}

type SecurityBaseline struct {
	Metadata Meta `json:"metadata"`
	Spec     struct {
		Mode    string   `json:"mode"`
		Exclude []string `json:"exclude"`
	} `json:"spec"`
	Status BaselineStatus `json:"status"`
}

type BaselineStatus struct {
	ObservedGeneration int64       `json:"observedGeneration"`
	Workloads          int         `json:"workloads"`
	CompliantWorkloads int         `json:"compliantWorkloads"`
	ViolationCount     int         `json:"violationCount"`
	Violations         []Violation `json:"violations"`
	Conditions         []Condition `json:"conditions"`
}

type Condition struct {
	Type               string `json:"type"`
	Status             string `json:"status"`
	Reason             string `json:"reason"`
	Message            string `json:"message"`
	LastTransitionTime string `json:"lastTransitionTime"`
	ObservedGeneration int64  `json:"observedGeneration"`
}

const (
	baselineAPI    = "/apis/security.aegiscloud.dev/v1alpha1"
	deploymentsAPI = "/apis/apps/v1"
	saDir          = "/var/run/secrets/kubernetes.io/serviceaccount/"
)

var errConflict = errors.New("object changed since it was read")

// Kube is a minimal client for the Kubernetes REST API.
type Kube struct {
	base      string
	tokenFile string
	http      *http.Client
}

func inCluster() (*Kube, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("not running in a Kubernetes cluster")
	}
	ca, err := os.ReadFile(saDir + "ca.crt")
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("invalid cluster CA certificate")
	}
	return &Kube{
		base:      "https://" + net.JoinHostPort(host, port),
		tokenFile: saDir + "token",
		http: &http.Client{Transport: &http.Transport{
			TLSClientConfig:       &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
			ResponseHeaderTimeout: 30 * time.Second,
		}},
	}, nil
}

func (k *Kube) do(ctx context.Context, method, path, contentType string, body any) (*http.Response, error) {
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, k.base+path, payload)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if k.tokenFile != "" {
		// Read on every request: the kubelet rotates this token.
		token, err := os.ReadFile(k.tokenFile)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	}
	resp, err := k.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return nil, errConflict
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return nil, fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, msg)
}

func (k *Kube) call(ctx context.Context, method, path, contentType string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := k.do(ctx, method, path, contentType, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (k *Kube) baselines(ctx context.Context) ([]SecurityBaseline, error) {
	var list struct {
		Items []SecurityBaseline `json:"items"`
	}
	err := k.call(ctx, http.MethodGet, baselineAPI+"/securitybaselines", "", nil, &list)
	return list.Items, err
}

func (k *Kube) deployments(ctx context.Context, namespace string) ([]Deployment, error) {
	var list struct {
		Items []Deployment `json:"items"`
	}
	path := fmt.Sprintf("%s/namespaces/%s/deployments", deploymentsAPI, url.PathEscape(namespace))
	err := k.call(ctx, http.MethodGet, path, "", nil, &list)
	return list.Items, err
}

func (k *Kube) patchDeployment(ctx context.Context, d Deployment, patch any) error {
	path := fmt.Sprintf("%s/namespaces/%s/deployments/%s?fieldManager=aegis-operator",
		deploymentsAPI, url.PathEscape(d.Metadata.Namespace), url.PathEscape(d.Metadata.Name))
	return k.call(ctx, http.MethodPatch, path, "application/strategic-merge-patch+json", patch, nil)
}

func (k *Kube) patchStatus(ctx context.Context, b SecurityBaseline, s BaselineStatus) error {
	path := fmt.Sprintf("%s/namespaces/%s/securitybaselines/%s/status",
		baselineAPI, url.PathEscape(b.Metadata.Namespace), url.PathEscape(b.Metadata.Name))
	return k.call(ctx, http.MethodPatch, path, "application/merge-patch+json", map[string]any{"status": s}, nil)
}

func (k *Kube) event(ctx context.Context, d Deployment, reason, message string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	return k.call(ctx, http.MethodPost,
		"/api/v1/namespaces/"+url.PathEscape(d.Metadata.Namespace)+"/events", "application/json",
		map[string]any{
			"metadata": map[string]any{"generateName": d.Metadata.Name + "-", "namespace": d.Metadata.Namespace},
			"involvedObject": map[string]any{
				"apiVersion": "apps/v1", "kind": "Deployment", "name": d.Metadata.Name,
				"namespace": d.Metadata.Namespace, "uid": d.Metadata.UID,
			},
			"type": "Normal", "reason": reason, "message": message, "count": 1,
			"firstTimestamp": now, "lastTimestamp": now,
			"source": map[string]any{"component": "aegis-operator"},
		}, nil)
}

// watch calls notify for every change under path, until the stream ends.
func (k *Kube) watch(ctx context.Context, path string, notify func()) error {
	resp, err := k.do(ctx, http.MethodGet, path+"?watch=true&timeoutSeconds=300", "", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(resp.Body)
	for {
		var ev struct {
			Type string `json:"type"`
		}
		if err := dec.Decode(&ev); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		if ev.Type == "ERROR" {
			return errors.New("watch interrupted by the API server")
		}
		notify()
	}
}
