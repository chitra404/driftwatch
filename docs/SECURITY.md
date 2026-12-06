# Security Notes

1. DriftWatch only runs `terraform init`, `plan` and `show`. It never runs `apply` or `destroy`; remediation is a separate, interactive script.
2. Plan JSON and saved plans can contain sensitive values. They are created and kept with `0600` permissions and `.driftwatch/` is git-ignored. Never upload them to public CI artifacts.
3. Reports do not include Terraform resource attribute values. History stores only scan counts, verdicts and policy status. CI uploads reports, not plans.
4. `terraform plan` refreshes state and may call provider APIs. Use least-privilege credentials.
5. Workflows default to `contents: read`; write permissions are granted per job only where needed. Conftest is installed with checksum verification. CI never touches real infrastructure: the end-to-end test applies only to a throwaway file in a temp directory on the runner.
   Real applies go through `deploy.yml`: `main` branch only, a GitHub Environment with required reviewers, a policy gate, and a fresh saved plan created after approval and checked in the same job before apply. Workflow inputs are passed through environment variables, not interpolated into shell commands.
   The example does not configure cloud authentication. For a real provider, add the correct authentication to both plan and apply jobs (prefer short-lived OIDC credentials), use a remote backend with locking and encryption, and keep apply permissions behind the protected Environment.
6. Treat policy changes like code changes: review them. Do not weaken a rule just to make a run green.
7. The Rego rules are teaching examples; a pass is not a complete security audit.
8. Never commit state files or credentials.
9. Before adding remediation or a cloud backend, design approvals, scoped credentials, audit logs, state storage, billing limits and rollback.
