variable "tfstate_passphrase" {
  type        = string
  sensitive   = true
  description = "OpenTofu state encryption passphrase. Inject at plan time. Minimum 16 characters. Do not commit a value."

  validation {
    condition     = length(var.tfstate_passphrase) >= 16
    error_message = "State passphrase must be at least 16 characters."
  }
}

terraform {
  required_version = ">= 1.13.11"

  backend "s3" {
    encrypt = true
  }

  encryption {
    key_provider "pbkdf2" "cell" {
      passphrase = var.tfstate_passphrase
    }

    method "aes_gcm" "cell" {
      keys = key_provider.pbkdf2.cell
    }

    state {
      method   = method.aes_gcm.cell
      enforced = true
    }

    plan {
      method   = method.aes_gcm.cell
      enforced = true
    }
  }
}

module "cell" {
  source          = "../../modules/cell"
  cell_name       = "us"
  region_id       = "us-east"
  first_ten_offer = true
}
