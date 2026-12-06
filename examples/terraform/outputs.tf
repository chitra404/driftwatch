output "managed_resource_path" {
  description = "Path of the local file managed by this example."
  value       = local_file.baseline_config.filename
}
