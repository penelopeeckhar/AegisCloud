# AegisCloud — Cloud-Native DevSecOps & GitOps Laboratory

> A local, cost-free DevSecOps laboratory running a complete delivery chain: source control, CI with quality and security gates, container registry, Kubernetes deployment, GitOps synchronization and observability.

[![Docker](https://img.shields.io/badge/Docker-Containerization-2496ED?logo=docker&logoColor=white)](https://www.docker.com/)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-k3s-326CE5?logo=kubernetes&logoColor=white)](https://k3s.io/)
[![Jenkins](https://img.shields.io/badge/Jenkins-CI-D24939?logo=jenkins&logoColor=white)](https://www.jenkins.io/)
[![ArgoCD](https://img.shields.io/badge/ArgoCD-GitOps-EF7B4D?logo=argo&logoColor=white)](https://argo-cd.readthedocs.io/)
[![Terraform](https://img.shields.io/badge/Terraform-validated-844FBA?logo=terraform&logoColor=white)](https://www.terraform.io/)
[![Ansible](https://img.shields.io/badge/Ansible-Automation-EE0000?logo=ansible&logoColor=white)](https://www.ansible.com/)
[![Prometheus](https://img.shields.io/badge/Prometheus-Monitoring-E6522C?logo=prometheus&logoColor=white)](https://prometheus.io/)
[![Grafana](https://img.shields.io/badge/Grafana-Dashboards-F46800?logo=grafana&logoColor=white)](https://grafana.com/)
[![Trivy](https://img.shields.io/badge/Trivy-Image_scan-1904DA)](https://trivy.dev/)
[![Platform](https://github.com/penelopeeckhar/AegisCloud/actions/workflows/platform.yml/badge.svg)](https://github.com/penelopeeckhar/AegisCloud/actions/workflows/platform.yml)
[![Vulnerability remediation](https://github.com/penelopeeckhar/AegisCloud/actions/workflows/remediate.yml/badge.svg)](https://github.com/penelopeeckhar/AegisCloud/actions/workflows/remediate.yml)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

---

## Attribution

**AegisCloud is built on top of [CloudDevOpsProject](https://github.com/Waleeddarwesh/CloudDevOpsProject) by Waleed Darwesh (MIT License).**
The application code (originally from [`Ibrahim-Adel15/iVolveFinalProject`](https://github.com/Ibrahim-Adel15/iVolveFinalProject)), the Terraform modules, the Ansible roles, the Kubernetes manifests, the Jenkins shared library and the monitoring configuration come from that project. The original copyright notice is preserved in [`LICENSE`](LICENSE).

**My contribution** is making this platform run end to end on a local, free environment (no paid AWS resources), fixing what broke on the way, validating the whole chain, and documenting it. Everything I changed is listed in [What I adapted](#what-i-adapted).

---

## Table of Contents

* [Overview](#overview)
* [Key Results](#key-results)
* [Architecture](#architecture)
* [Delivery Workflow](#delivery-workflow)
* [Technology Stack](#technology-stack)
* [What I adapted](#what-i-adapted)
* [Evidence](#evidence)
* [Security](#security)
* [Project Structure](#project-structure)
* [Quick Start](#quick-start)
* [Troubleshooting](#troubleshooting)
* [Platform Extensions](#platform-extensions)
* [Limitations and Next Steps](#limitations-and-next-steps)
* [Author](#author)
* [License](#license)

---

## Overview

AegisCloud reproduces a modern software delivery lifecycle on a single Debian VM:

* **Jenkins** builds, tests and scans three microservices (`auth-service`, `frontend`, `roadmap-service`).
* **SonarQube** enforces a quality gate; **Trivy** blocks any image that has a fixable CRITICAL vulnerability.
* Images are published to a **local registry** (`localhost:5001`).
* Jenkins commits the new image tag to Git; **ArgoCD** reconciles the **k3s** cluster to that state.
* **Prometheus, Grafana and Alertmanager** observe the result.
* **Alertmanager** sends alerts to Slack: run `SLACK_WEBHOOK_URL=<webhook> make mon-install`; the webhook stays in a Kubernetes Secret, never in Git.

The goal is not to install tools side by side, but to make them work together as one delivery platform.

---

## Key Results

| Area | Validated result |
| --- | --- |
| CI | 3 Jenkins pipelines green end to end (9 stages each) |
| Code quality | SonarQube quality gate passed on the 3 projects |
| Image security | Trivy gate enforced; real findings fixed (see [Security](#security)) |
| Registry | 3 images published to `localhost:5001` |
| Kubernetes | k3s cluster running the 3 services and MySQL |
| GitOps | ArgoCD in auto-sync, `Synced` and `Healthy` (48 resources) |
| Monitoring | 16 / 16 Prometheus targets up; Grafana and Alertmanager reachable |
| Terraform (local) | `02-Terraform/local` creates the cluster and the platform; applied by the `Platform` workflow |
| Terraform (AWS) | Validated (`init -backend=false`, `validate`); **not deployed**, to avoid any cost |
| Ansible | Playbook completes with `failed=0` |
| Cost | No paid cloud resource used |

---

## Architecture

The full description, with component tables, is in **[docs/architecture/README.md](docs/architecture/README.md)**.

```mermaid
flowchart TB
    DEV["Developer"] -->|git push| GH[("GitHub")]
    GH --> JK["Jenkins"]
    JK --> SQ["SonarQube"]
    JK --> TR["Trivy"]
    JK -->|push image| REG[("Registry localhost:5001")]
    JK -->|commit manifests| GH
    GH --> ARGO["ArgoCD"]
    ARGO --> K3S["k3s cluster - frontend, auth-service, roadmap-service, mysql"]
    REG -->|pull image| K3S
    K3S -.->|metrics| PROM["Prometheus"]
    PROM --> GRAF["Grafana"]
    PROM --> ALERT["Alertmanager"]
```

![AegisCloud Architecture](docs/architecture/aegiscloud-architecture.png)

> Gitleaks, Hadolint and Checkov shown in this illustration belong to the workflow inherited from the original project (`.github/workflows/ci.yml`), not to the local Jenkins pipeline described below.

---

## Delivery Workflow

```mermaid
flowchart LR
    A["git push"] --> B["Checkout"]
    B --> C["Unit tests"]
    C --> D["SonarQube + quality gate"]
    D --> E["Build image"]
    E --> F{"Trivy scan"}
    F -->|fixable CRITICAL| X["Build fails"]
    F -->|clean| G["Push to registry"]
    G --> H["kustomize set image"]
    H --> I["Commit manifests"]
    I --> J["ArgoCD sync"]
    J --> K["Pods updated"]
```

![AegisCloud DevSecOps Workflow](docs/architecture/aegiscloud-devsecops-workflow.png)

---

## Technology Stack

| Layer | Technology | Role |
| --- | --- | --- |
| Source control | Git, GitHub | Code and desired state |
| CI | Jenkins (Groovy shared library) | Pipeline orchestration |
| Code quality | SonarQube | Static analysis, quality gate |
| Image security | Trivy | Vulnerability scan, blocking gate |
| Containers | Docker, Registry v2 | Packaging and local image storage |
| Orchestration | k3s, Kustomize | Local Kubernetes and configuration overlays |
| GitOps | ArgoCD | Desired-state reconciliation |
| IaC | Terraform | Local platform (applied), original AWS infrastructure (validated only) |
| Automation | Ansible | Provisioning of the Jenkins host |
| Observability | Prometheus, Grafana, Alertmanager | Metrics, dashboards, alerts |

---

## What I adapted

| Topic | Original project | AegisCloud |
| --- | --- | --- |
| Cluster | EKS | k3s, `local-path` storage (overlay in `aegiscloud-local/k8s`) |
| Registry | ECR | Local registry `localhost:5001` (`ecrPush` step adapted in my shared library) |
| Pipelines | Original repository | Jenkinsfiles pointed to this repository, write-enabled GitHub credential for manifest commits |
| Jenkins proxy | Pointed to a private AWS IP | Pointed to the k3s node (overlay patch) |
| Host tooling | EC2 instance | Debian 13 VM; `kustomize` installed; Ansible fixes for SonarQube on Debian 13 |
| Findings | n/a | Vulnerable dependencies upgraded after Trivy reported them |
| ArgoCD | n/a | `ignoreDifferences` rule for the MySQL StatefulSet so the application reports `Synced` |

Changes are kept in the overlay or in targeted commits; resources were renamed to the AegisCloud naming. The screenshots below were taken before that renaming.

---

## Evidence

### Docker registry

![Registry](docs/screenshots/01-docker/01-registry-images.png)

### Terraform validation

![Terraform](docs/screenshots/02-terraform/01-terraform-validate.png)

### Ansible

![Ansible](docs/screenshots/03-ansible/01-ansible-play-recap.png)

### Kubernetes workloads and application

![Pods and services](docs/screenshots/04-kubernetes/01-pods-services.png)

![Application](docs/screenshots/04-kubernetes/02-application-frontend.png)

### Jenkins

![Jenkins dashboard](docs/screenshots/05-jenkins/01-dashboard-3-pipelines.png)

![auth-service pipeline](docs/screenshots/05-jenkins/02-pipeline-auth-service.png)

![frontend pipeline](docs/screenshots/05-jenkins/03-pipeline-frontend.png)

![roadmap-service pipeline](docs/screenshots/05-jenkins/04-pipeline-roadmap-service.png)

![SonarQube](docs/screenshots/05-jenkins/05-sonarqube-quality-gate.png)

### ArgoCD

![ArgoCD resource tree](docs/screenshots/06-argocd/01-argocd-tree-synced.png)

![ArgoCD network view](docs/screenshots/06-argocd/02-argocd-network-synced.png)

### Monitoring

![Prometheus targets](docs/screenshots/07-monitoring/01-prometheus-targets.png)

![Grafana](docs/screenshots/07-monitoring/02-grafana-compute-resources.png)

### End to end

![End to end](docs/screenshots/08-end-to-end/01-chaine-complete.png)

---

## Security

### Controls running in the local Jenkins pipeline

| Control | Behaviour |
| --- | --- |
| SonarQube quality gate | Pipeline waits for the gate; the 3 projects pass |
| Trivy image scan | Reports HIGH/CRITICAL, then **fails the build on any CRITICAL with an available fix** |

### Findings handled during the project

| Finding | Action |
| --- | --- |
| `proxy-addr` (frontend), CVE-2026-90711, CRITICAL | Upgraded to 2.0.8 in `package-lock.json` |
| Tomcat embedded (roadmap-service), 3 CRITICAL CVEs | Upgraded through the Spring Boot parent and `tomcat.version` |
| `spring-webmvc`, CVE-2026-47884, CRITICAL | **Documented exception** in [`.trivyignore`](.trivyignore): the fix exists only in Spring Framework 7 (Spring Boot 4), the service does not use XSLT, and the exception expires on 2027-01-31 |
| Gitleaks, 1 result in an upstream documentation example | **False positive** (`CHANGE_ME` in base64), documented in [`.gitleaksignore`](.gitleaksignore) |

A security exception is explicit, justified and time-limited rather than silently ignored.

### Not part of the local pipeline

Gitleaks, Hadolint and Checkov are referenced by the GitHub Actions workflow inherited from the original project (`.github/workflows/ci.yml`). They are **not** executed by the local Jenkins pipeline. Gitleaks was run manually on the full repository history.

---

## Platform Extensions

Modules written for AegisCloud, on top of the original project:

| Module | Content |
| --- | --- |
| [`08-Operator`](08-Operator/README.md) | Kubernetes operator in Go: audits Deployments against a security baseline, corrects the safe settings, exposes metrics |
| [`09-Helm/aegis`](09-Helm/aegis) | Helm chart of the application: hardened pods, autoscaling, NetworkPolicies, smoke test (`helm test`) |
| [`10-Flux`](10-Flux) | Flux CD delivery of the operator, the observability stack and the chart, with drift correction and rollback |
| [`07-Monitoring/opentelemetry`](07-Monitoring/opentelemetry) | OpenTelemetry Collector and VictoriaMetrics, with a Grafana data source and dashboard |
| [`remediate.yml`](.github/workflows/remediate.yml) | Weekly Trivy scan that updates dependencies and base images, rebuilds, scans again and opens a pull request |

```mermaid
flowchart LR
    G[Git repository] --> F[Flux CD]
    F --> O[Security operator]
    F --> C[Helm chart: application]
    O -->|audits and corrects| C
    C -->|OTLP metrics| T[OpenTelemetry Collector]
    O -->|metrics| T
    T --> V[VictoriaMetrics] --> R[Grafana]
    S[Weekly Trivy scan] -->|pull request| G
```

The [`Platform`](.github/workflows/platform.yml) workflow creates everything with Terraform in a temporary kind cluster and checks the result: HTTPS, login, shared sessions, backup and restore, security baseline, metrics.

### Deploy everything with Terraform, without AWS

Prerequisites: Docker, [kind](https://kind.sigs.k8s.io), Terraform.

```bash
cd 02-Terraform/local
terraform init
terraform apply                                  # dev: one node
terraform workspace new prod                     # prod: three nodes, more replicas
terraform apply -var environment=prod            # destroy dev first: same host ports
terraform destroy
```

Add `127.0.0.1 aegis.local` to the hosts file, then open <https://aegis.local:8443>.

| AWS design | Local equivalent |
| --- | --- |
| VPC, EKS | kind cluster created by Terraform |
| ECR | Images built and loaded into the nodes by Terraform |
| ALB and ACM certificate | Traefik and cert-manager, HTTP redirected to HTTPS |
| Dev and prod VPCs | `environment` variable, one Terraform workspace each |
| Secrets in KMS | Random passwords generated by Terraform, never in Git. They are in the Terraform state, which is git-ignored |

Two gaps of the original design are also closed: sessions are stored in Valkey (Redis), so the frontend can really run several replicas, and MySQL has a daily backup with a [restore procedure](docs/RUNBOOK.md), both checked by the workflow.

### Deploy with Flux only

On an existing cluster (images available as `localhost:5001/...`, [Flux](https://fluxcd.io) controllers installed):

```bash
kubectl apply -f 10-Flux/namespace.yaml
kubectl -n aegis-flux create secret generic aegis-secret \
  --from-literal=MYSQL_ROOT_PASSWORD=... --from-literal=MYSQL_PASSWORD=... \
  --from-literal=DB_PASSWORD=... --from-literal=SESSION_SECRET=... \
  --from-literal=REDIS_PASSWORD=...                                  # DB_PASSWORD = MYSQL_PASSWORD
kubectl apply -f 10-Flux/sync.yaml
kubectl apply -k 07-Monitoring/opentelemetry/grafana   # needs kube-prometheus-stack
```

Flux deploys to `aegis-flux`, separate from the `aegis` namespace managed by ArgoCD.

### Results

The `Platform` workflow, green end to end:

![Platform workflow](docs/screenshots/09-platform/01-platform-green.png)

Flux resources, pods and autoscaling in the temporary cluster:

![Flux deployment](docs/screenshots/09-platform/02-flux-deployment.png)

Pull request opened by the automated remediation:

![Remediation pull request](docs/screenshots/09-platform/03-remediation-pull-request.png)

The operator, chart and metrics results below come from a local k3s test cluster, where the application images were rebuilt on an Ubuntu base and `roadmap-service` was replaced by a stub. The `Platform` workflow deploys the real images with Flux.

**Security operator.** A Deployment created without any security setting, before and after `Enforce` mode. The two fixable rules are corrected; the three others need a decision from the owner:

```text
$ kubectl get securitybaselines -A
NAMESPACE   NAME      MODE    WORKLOADS   COMPLIANT   VIOLATIONS
demo        default   Audit   1           0           5

$ kubectl -n demo patch securitybaseline default --type merge -p '{"spec":{"mode":"Enforce"}}'
$ kubectl get securitybaselines -A
NAMESPACE    NAME      MODE      WORKLOADS   COMPLIANT   VIOLATIONS
aegis-flux   aegis     Audit     3           3           0
demo         default   Enforce   1           0           3

$ kubectl -n demo get events --field-selector reason=SecurityRemediated
TYPE     REASON               OBJECT             MESSAGE
Normal   SecurityRemediated   deployment/naive   Corrected: privilege-escalation, seccomp-profile
```

**Helm chart.** `helm test aegis` checks that the services answer and that the frontend cannot reach MySQL. It passes with the NetworkPolicies and fails without them.

**OpenTelemetry and VictoriaMetrics.** The request rate and latency of `auth-service`, by route and status code, and the baseline violations exported by the operator are stored in VictoriaMetrics:

| Query | Result during a series of failed logins |
| --- | --- |
| `rate(http_server_request_duration_seconds_count[2m])`, login route | About 1 request per second, status 401 |
| `aegis_baseline_violations > 0` | `drop-all-capabilities`, `memory-limit`, `run-as-non-root` (namespace `demo`) |

**Automated remediation.** [Pull request #22](https://github.com/penelopeeckhar/AegisCloud/pull/22), opened by the first run: 53 fixable HIGH or CRITICAL findings in the frontend image reduced to 39. Many of the remaining ones come from npm itself, which is now removed from the final image.

---

## Project Structure

```text
AegisCloud/
├── 01-Docker/            Docker Compose stack (local)
├── 02-Terraform/         AWS infrastructure (validated, not deployed)
│   └── local/            Local platform: kind, images, secrets, Flux (applied)
├── 03-Ansible/           Provisioning of the Jenkins host
├── 04-Kubernetes/        Base Kubernetes manifests (Kustomize)
├── 05-Jenkins/           Jenkinsfiles and Groovy shared library
├── 06-ArgoCD/            AppProject and Application
├── 07-Monitoring/        Prometheus / Grafana / Alertmanager, OpenTelemetry / VictoriaMetrics
├── 08-Operator/          Security operator (Go)
├── 09-Helm/              Helm chart of the application
├── 10-Flux/              Flux CD delivery
├── aegiscloud-local/     Local overlay (k3s storage, local images, proxy patch)
├── docs/
│   ├── architecture/     Architecture documentation
│   └── screenshots/      Validation evidence
├── scripts/              Utility scripts
├── src/                  Application source (3 microservices)
├── .github/workflows/    CI (inherited), platform tests, vulnerability remediation
├── .gitleaksignore
├── .trivyignore
├── LICENSE
├── Makefile
└── README.md
```

---

## Quick Start

Prerequisites: a Debian host with Docker, Git, `kubectl`, Terraform and Ansible.

```bash
git clone https://github.com/penelopeeckhar/AegisCloud.git
cd AegisCloud
```

| Step | Command or location |
| --- | --- |
| Terraform check (no AWS needed) | `cd 02-Terraform && terraform init -backend=false && terraform validate` |
| Provision the CI host | `cd 03-Ansible && ansible-playbook -i <inventory> playbook.yml -K --skip-tags aws,kubectl,helm` |
| Cluster | k3s; the application is deployed by ArgoCD from `aegiscloud-local/k8s` |
| Pipelines | Jenkins jobs use `05-Jenkins/Jenkinsfiles/<service>.Jenkinsfile` |
| Registry | `registry:2` published on `localhost:5001` |

The Jenkins host needs `kustomize` on its `PATH`, and a GitHub credential (`github-token`) with **Contents: Read and write** on this repository.

---

## Troubleshooting

Problems met while building this lab, with their fixes:

| Symptom | Cause | Fix |
| --- | --- | --- |
| `kustomize: not found` in Update Manifests (exit 127) | Binary not installed on the Jenkins host | Install `kustomize` in `/usr/local/bin` |
| `403` / `Write access to repository not granted` on Push Manifests | Token with read-only Contents permission | Grant **Contents: Read and write** |
| `SECURITY GATE FAILED` | Fixable CRITICAL vulnerability | Upgrade the dependency, or document a justified exception |
| Trivy `FATAL ... timeout` on a Java image | First run downloads the 900 MB Java database | Re-run once the cache is populated |
| `jenkins-proxy` in a restart loop | Proxy pointed to the original private AWS IP | Overlay patch to the k3s node, then recreate the pod |
| ArgoCD `OutOfSync` on the MySQL StatefulSet | Cluster adds `apiVersion` / `kind` to `volumeClaimTemplates` | `ignoreDifferences` rule on those two fields |
| `apt update` fails on the Kubernetes repository (Debian 13) | Key rejected by the new signature policy | Not needed here: `kubectl` comes with k3s |

---

## Limitations and Next Steps

* Single-node local cluster; Jenkins and SonarQube run on the host, not in the cluster.
* The AWS Terraform code is validated but never applied; the local code is.
* The lab certificate authority is private: browsers show a warning unless it is imported.
* Backups stay on the same node as the database.
* Gitleaks, Hadolint and Checkov are not yet integrated into the Jenkins pipeline.
* Secrets management, RBAC and NetworkPolicies are inherited as-is and not yet hardened.

Planned security work, tracked as separate commits so that it stays distinguishable from the reproduced baseline (tag `phase-stable-reproduction`):

* Kubernetes: RBAC least privilege, NetworkPolicies, pod hardening
* Secrets: improved management, no plaintext configuration
* Supply chain: SBOM, image signing and verification
* CI/CD: Gitleaks, Hadolint and Checkov as pipeline stages, policy as code
* Runtime security

---

## Author

**Abir Majdi** — Engineering student, Digital Development & Cybersecurity, ENSA Fès (Morocco).
Interests: DevSecOps, Cloud Security, Kubernetes Security, Detection Engineering.

[GitHub — AegisCloud](https://github.com/penelopeeckhar/AegisCloud)

---

## License

Distributed under the MIT License. The original copyright notice (Waleed Darwesh) is preserved, with additional copyright for the modifications made in AegisCloud. See [`LICENSE`](LICENSE).
