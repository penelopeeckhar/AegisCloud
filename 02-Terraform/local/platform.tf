provider "kubernetes" {
  host                   = kind_cluster.this.endpoint
  client_certificate     = kind_cluster.this.client_certificate
  client_key             = kind_cluster.this.client_key
  cluster_ca_certificate = kind_cluster.this.cluster_ca_certificate
}

provider "kubectl" {
  host                   = kind_cluster.this.endpoint
  client_certificate     = kind_cluster.this.client_certificate
  client_key             = kind_cluster.this.client_key
  cluster_ca_certificate = kind_cluster.this.cluster_ca_certificate
  load_config_file       = false
}

# ------------------------------------------------------------------------------
# Flux controllers: official manifest, pinned and verified
# ------------------------------------------------------------------------------
data "http" "flux" {
  url = "https://github.com/fluxcd/flux2/releases/download/v2.6.4/install.yaml"

  lifecycle {
    postcondition {
      condition     = sha256(self.response_body) == "7cd043a823666727b4b9de408346148b28741b47eb0b3e4237ab7259d4ad3ab8"
      error_message = "The Flux manifest does not match the expected checksum."
    }
  }
}

data "kubectl_file_documents" "flux" {
  content = data.http.flux.response_body
}

locals {
  flux_first = {
    for id, doc in data.kubectl_file_documents.flux.manifests : id => doc
    if contains(["Namespace", "CustomResourceDefinition"], yamldecode(doc).kind)
  }
  flux_second = {
    for id, doc in data.kubectl_file_documents.flux.manifests : id => doc
    if !contains(["Namespace", "CustomResourceDefinition"], yamldecode(doc).kind)
  }
}

resource "kubectl_manifest" "flux_first" {
  for_each = local.flux_first

  yaml_body         = each.value
  server_side_apply = true
}

resource "kubectl_manifest" "flux_second" {
  for_each   = local.flux_second
  depends_on = [kubectl_manifest.flux_first]

  yaml_body         = each.value
  server_side_apply = true
}

# ------------------------------------------------------------------------------
# What Git must not contain: the secrets, and the settings of this environment
# ------------------------------------------------------------------------------
resource "random_password" "this" {
  for_each = toset(["mysql_root", "mysql_app", "session", "redis"])

  length  = 32
  special = false
}

resource "kubernetes_namespace" "app" {
  metadata {
    name   = "aegis-flux"
    labels = { "pod-security.kubernetes.io/enforce" = "restricted" }
  }
}

resource "kubernetes_secret" "app" {
  metadata {
    name      = "aegis-secret"
    namespace = kubernetes_namespace.app.metadata[0].name
  }

  data = {
    MYSQL_ROOT_PASSWORD = random_password.this["mysql_root"].result
    MYSQL_PASSWORD      = random_password.this["mysql_app"].result
    DB_PASSWORD         = random_password.this["mysql_app"].result
    SESSION_SECRET      = random_password.this["session"].result
    REDIS_PASSWORD      = random_password.this["redis"].result
  }
}

resource "kubernetes_config_map" "cluster_vars" {
  depends_on = [kubectl_manifest.flux_first]

  metadata {
    name      = "cluster-vars"
    namespace = "flux-system"
  }

  data = {
    app_host              = "aegis.local"
    mysql_storage         = local.env.mysql_storage
    frontend_min_replicas = tostring(local.env.min_replicas)
    frontend_max_replicas = tostring(local.env.max_replicas)
  }
}

# ------------------------------------------------------------------------------
# From here Flux takes over. The apply ends when the application is ready.
# ------------------------------------------------------------------------------
locals {
  git_ref = var.git_commit == "" ? "branch: main" : "commit: ${var.git_commit}"

  sync_file = replace(replace(replace(
    file("${local.repo_root}/10-Flux/sync.yaml"),
    "\r\n", "\n"),
    "branch: main", local.git_ref),
  "https://github.com/penelopeeckhar/AegisCloud", var.repository_url)

  sync = {
    for doc in split("\n---\n", local.sync_file) :
    "${yamldecode(doc).kind}/${yamldecode(doc).metadata.name}" => doc
  }
}

resource "kubectl_manifest" "sync" {
  for_each = { for key, doc in local.sync : key => doc if key != "Kustomization/aegis-app" }

  depends_on = [
    kubectl_manifest.flux_second,
    terraform_data.image,
    kubernetes_secret.app,
    kubernetes_config_map.cluster_vars,
  ]

  yaml_body = each.value
}

resource "kubectl_manifest" "app" {
  depends_on = [kubectl_manifest.sync]

  yaml_body = local.sync["Kustomization/aegis-app"]

  wait_for {
    condition {
      type   = "Ready"
      status = "True"
    }
  }

  timeouts {
    create = "20m"
  }
}
