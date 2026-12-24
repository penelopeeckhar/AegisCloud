variable "environment" {
  description = "Environment to create: dev (one node) or prod (one control plane, two workers, more replicas). One Terraform workspace per environment."
  type        = string
  default     = "dev"

  validation {
    condition     = contains(["dev", "prod"], var.environment)
    error_message = "environment must be dev or prod."
  }
}

variable "repository_url" {
  description = "Public Git repository followed by Flux."
  type        = string
  default     = "https://github.com/penelopeeckhar/AegisCloud"
}

variable "git_commit" {
  description = "Deploy this exact commit instead of following the main branch. Used by CI."
  type        = string
  default     = ""
}

variable "http_port" {
  description = "Host port for HTTP. Always redirected to HTTPS on 8443."
  type        = number
  default     = 8080
}
