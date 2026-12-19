variable "deploy_config" {
  type      = string
  ephemeral = true
}

locals {
  deploy_config_path = "${path.module}/deploy-config.json"
}

ephemeral "local_file" "deploy_config" {
  content  = var.deploy_config
  filename = local.deploy_config_path
}

# The provisioner refers to the path through the local value, which is not
# ephemeral, so its output is shown. `depends_on` makes sure the file exists
# while the provisioner runs.
resource "terraform_data" "deploy" {
  depends_on = [ephemeral.local_file.deploy_config]

  provisioner "local-exec" {
    command = "./deploy.sh --config ${local.deploy_config_path}"
  }
}
