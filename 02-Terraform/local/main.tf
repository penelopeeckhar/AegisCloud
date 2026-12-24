# Local equivalent of the AWS root module: the same platform on the workstation,
# free of charge.
#
#   AWS module        Local replacement
#   network, eks      kind cluster
#   ecr               images loaded into the nodes
#   ALB, ACM          Traefik, cert-manager (deployed by Flux)

locals {
  repo_root = abspath("${path.module}/../..")

  settings = {
    dev  = { workers = 0, min_replicas = 1, max_replicas = 3, mysql_storage = "2Gi" }
    prod = { workers = 2, min_replicas = 2, max_replicas = 6, mysql_storage = "10Gi" }
  }
  env = local.settings[var.environment]

  images = {
    "aegis-operator:0.1.0"        = "08-Operator"
    "aegis-auth-service:1.0.0"    = "src/auth-service"
    "aegis-roadmap-service:1.0.0" = "src/roadmap-service"
    "aegis-frontend:1.0.0"        = "src/frontend"
  }
}

# ------------------------------------------------------------------------------
# Cluster
# ------------------------------------------------------------------------------
resource "kind_cluster" "this" {
  name            = "aegis-${var.environment}"
  kubeconfig_path = abspath("${path.module}/kubeconfig-${var.environment}")
  wait_for_ready  = true

  kind_config {
    kind        = "Cluster"
    api_version = "kind.x-k8s.io/v1alpha4"

    node {
      role = "control-plane"

      extra_port_mappings {
        container_port = 30080
        host_port      = var.http_port
        listen_address = "127.0.0.1"
      }
      extra_port_mappings {
        container_port = 30443
        host_port      = 8443
        listen_address = "127.0.0.1"
      }
    }

    dynamic "node" {
      for_each = range(local.env.workers)
      content {
        role = "worker"
      }
    }
  }
}

# ------------------------------------------------------------------------------
# Images: rebuilt when a source file changes, then loaded into every node
# ------------------------------------------------------------------------------
resource "terraform_data" "image" {
  for_each = local.images

  triggers_replace = [
    kind_cluster.this.id,
    sha1(join("", [
      for f in sort(fileset("${local.repo_root}/${each.value}", "**")) :
      filesha1("${local.repo_root}/${each.value}/${f}")
      if !startswith(f, "node_modules/") && !startswith(f, "target/")
    ])),
  ]

  provisioner "local-exec" {
    working_dir = local.repo_root
    command     = "docker build -t localhost:5001/${each.key} ${each.value} && kind load docker-image localhost:5001/${each.key} --name ${kind_cluster.this.name}"
  }
}
