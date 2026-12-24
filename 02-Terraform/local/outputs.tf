output "url" {
  description = "Application URL. Add '127.0.0.1 aegis.local' to the hosts file first."
  value       = "https://aegis.local:8443"
}

output "kubeconfig" {
  description = "Path of the kubeconfig of this cluster."
  value       = kind_cluster.this.kubeconfig_path
}
