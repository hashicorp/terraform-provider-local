variable "kubeconfig" {
  type      = string
  ephemeral = true
}

# The kubeconfig is written when Terraform opens the ephemeral resource and
# deleted when Terraform closes it, so it is only on disk while the provider
# needs it.
ephemeral "local_file" "kubeconfig" {
  content  = var.kubeconfig
  filename = "${path.module}/kubeconfig"
}

provider "kubernetes" {
  config_path = ephemeral.local_file.kubeconfig.filename
}
