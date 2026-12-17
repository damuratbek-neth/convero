# Cell module. Genesis declares no cloud resources.
# Residency is the region_id output, which callers prefix onto objects.

locals {
  object_prefix = "${var.region_id}/"
}

check "region_prefix" {
  assert {
    condition     = startswith(local.object_prefix, var.region_id)
    error_message = "Object prefixes start with region_id."
  }
}
