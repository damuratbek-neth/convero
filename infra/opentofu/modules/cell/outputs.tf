output "cell_name" {
  value       = var.cell_name
  description = "Short cell name."
}

output "region_id" {
  value       = var.region_id
  description = "Product region_id for this cell."
}

output "object_prefix" {
  value       = local.object_prefix
  description = "Required prefix for objects stored in this cell."
}
