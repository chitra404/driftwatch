package main

import rego.v1

# DriftWatch guardrails, evaluated by Conftest against Terraform plan JSON.
# These are teaching examples, not a complete compliance framework.

# 1. Destructive actions (delete, or replace = delete+create) are denied by default.
deny contains msg if {
	some rc in input.resource_changes
	"delete" in rc.change.actions
	msg := sprintf("Destructive action denied: %s has actions %v", [rc.address, rc.change.actions])
}

# 2. Managed local files must stay inside a lab/ directory and must not use "..".
# Unknown paths are denied because the policy cannot prove they are safe.
# Deletes are already denied by rule 1, so they do not need a second finding.
deny contains msg if {
	some rc in input.resource_changes
	rc.type == "local_file"
	not ("delete" in rc.change.actions)
	after := object.get(rc.change, "after", null)
	not is_object(after)
	msg := sprintf("%s has an unknown or missing filename; cannot verify the lab path", [rc.address])
}

deny contains msg if {
	some rc in input.resource_changes
	rc.type == "local_file"
	not ("delete" in rc.change.actions)
	after := object.get(rc.change, "after", {})
	is_object(after)
	filename := object.get(after, "filename", null)
	not is_string(filename)
	msg := sprintf("%s has an unknown or missing filename; cannot verify the lab path", [rc.address])
}

deny contains msg if {
	some rc in input.resource_changes
	rc.type == "local_file"
	filename := rc.change.after.filename
	is_string(filename)
	not inside_lab(filename)
	msg := sprintf("%s must stay inside a lab/ directory", [rc.address])
}

inside_lab(filename) if {
	segments := split(filename, "/")
	"lab" in segments
	not (".." in segments)
}

# 3. Public S3 ACLs are denied. Unknown ACL values are denied as well.
deny contains msg if {
	some rc in input.resource_changes
	rc.type == "aws_s3_bucket_acl"
	not ("delete" in rc.change.actions)
	after := object.get(rc.change, "after", {})
	is_object(after)
	acl := object.get(after, "acl", null)
	not is_string(acl)
	msg := sprintf("%s has an unknown ACL; cannot verify that it is private", [rc.address])
}

deny contains msg if {
	some rc in input.resource_changes
	rc.type == "aws_s3_bucket_acl"
	rc.change.after.acl in {"public-read", "public-read-write"}
	msg := sprintf("%s must not use a public ACL", [rc.address])
}

# 4. Unencrypted EBS volumes are denied. Unknown values are denied too.
deny contains msg if {
	some rc in input.resource_changes
	rc.type == "aws_ebs_volume"
	not ("delete" in rc.change.actions)
	after := object.get(rc.change, "after", {})
	is_object(after)
	encrypted := object.get(after, "encrypted", null)
	not is_boolean(encrypted)
	msg := sprintf("%s has an unknown encryption setting; cannot verify encryption", [rc.address])
}

deny contains msg if {
	some rc in input.resource_changes
	rc.type == "aws_ebs_volume"
	rc.change.after.encrypted == false
	msg := sprintf("%s must use EBS encryption", [rc.address])
}
