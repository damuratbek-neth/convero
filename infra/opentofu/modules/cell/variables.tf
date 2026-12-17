variable "cell_name" {
  type        = string
  description = "Short cell name: us, eu, or mena."
}

variable "region_id" {
  type        = string
  description = "Product region_id stored on tenant rows and object prefixes."

  validation {
    condition     = contains(["us-east", "eu-central", "me-central"], var.region_id)
    error_message = "region_id must be us-east, eu-central, or me-central."
  }
}
