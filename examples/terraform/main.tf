terraform {
  required_version = ">= 1.5.0"

  required_providers {
    local = {
      source  = "hashicorp/local"
      version = "~> 2.5.0"
    }
  }
}

# A local-only resource: no cloud account, credentials or payment card needed.
resource "local_file" "baseline_config" {
  filename = "${path.module}/lab/generated-config.txt"
  content  = var.expected_content

  file_permission      = "0644"
  directory_permission = "0755"
}
