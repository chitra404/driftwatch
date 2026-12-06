package main

import rego.v1

lab_file(actions, after) := {"resource_changes": [{
	"address": "local_file.baseline_config",
	"type": "local_file",
	"change": {"actions": actions, "after": after},
}]}

test_safe_update_passes if {
	count(deny) == 0 with input as lab_file(["update"], {"filename": "/w/examples/terraform/lab/a.txt"})
}

test_delete_is_denied if {
	count(deny) == 1 with input as lab_file(["delete"], null)
}

test_replace_is_denied if {
	count(deny) == 1 with input as lab_file(["delete", "create"], {"filename": "/w/lab/a.txt"})
}

test_path_outside_lab_is_denied if {
	count(deny) == 1 with input as lab_file(["create"], {"filename": "/etc/passwd"})
}

test_path_traversal_is_denied if {
	count(deny) == 1 with input as lab_file(["create"], {"filename": "/w/lab/../../etc/x"})
}

test_public_s3_acl_is_denied if {
	count(deny) == 1 with input as {"resource_changes": [{
		"address": "aws_s3_bucket_acl.b",
		"type": "aws_s3_bucket_acl",
		"change": {"actions": ["create"], "after": {"acl": "public-read"}},
	}]}
}

test_unencrypted_ebs_is_denied if {
	count(deny) == 1 with input as {"resource_changes": [{
		"address": "aws_ebs_volume.v",
		"type": "aws_ebs_volume",
		"change": {"actions": ["create"], "after": {"encrypted": false}},
	}]}
}

test_empty_plan_passes if {
	count(deny) == 0 with input as {"resource_changes": []}
}


test_unknown_local_file_path_is_denied if {
	count(deny) == 1 with input as lab_file(["create"], {})
}


test_unknown_s3_acl_is_denied if {
	count(deny) == 1 with input as {"resource_changes": [{
		"address": "aws_s3_bucket_acl.b",
		"type": "aws_s3_bucket_acl",
		"change": {"actions": ["create"], "after": {}}
	}]}
}

test_unknown_ebs_encryption_is_denied if {
	count(deny) == 1 with input as {"resource_changes": [{
		"address": "aws_ebs_volume.v",
		"type": "aws_ebs_volume",
		"change": {"actions": ["create"], "after": {}}
	}]}
}
