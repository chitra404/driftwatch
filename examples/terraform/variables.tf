variable "expected_content" {
  description = "Expected content of the managed lab file."
  type        = string
  default     = "managed-by=driftwatch\ncompliance=baseline\nowner=platform\n"
}
