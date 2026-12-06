# DriftWatch Architecture

## Runtime flow

```text
Operator / CI
   |
   v
driftwatch check
   |-- doScan   : terraform init (if needed) -> plan -detailed-exitcode -> show -json
   |-- parse    : resource_changes (pending) + resource_drift (out-of-band)
   |-- policy   : conftest test --output json  -> structured findings
   |-- report   : verdict + JSON / HTML / Markdown
   |-- history  : sanitized entry appended
   '-- exit code: 0 clean | 1 denied | 2 changes | 3 error
```

## Delivery pipeline (CI/CD)

```text
developer --> push/PR --> CI  (gofmt, vet, race tests, Rego tests, terraform validate,
                               e2e drift test, docker build)
          --> tag vX.Y.Z --> Release (binaries + checksums + GitHub Release + ghcr.io image)

scheduler --> Drift Monitor (every 6h) --> driftwatch check --> issue opened / updated / closed

operator  --> Deploy (manual, main only)
                 plan job:   driftwatch check   (stop on denial/error)
                 apply job:  [Environment approval] -> fresh plan + policy check -> terraform apply <that plan>
```

The Go CLI stays read-only. The example workflow creates a new plan after the reviewer approves, checks that plan, and applies the same saved plan. The plan from before the approval wait is not reused. Cloud login is not included; the workflow uses the local Terraform example unless you configure a provider and credentials.

## Packages

| Package | Responsibility |
|---|---|
| `cmd/driftwatch` | Process entry point; passes the exit code from `cli.Run` |
| `internal/cli` | Flag parsing, orchestration, exit codes; `Run()` is testable (takes writers) |
| `internal/terraform` | Subprocess execution (init/plan/show only) and plan JSON parsing |
| `internal/policy` | Conftest invocation, JSON output parsing, saved results |
| `internal/report` | Verdict logic and report rendering (`html/template` auto-escapes) |
| `internal/history` | Timestamped, value-free scan summaries |
| `internal/config` | Optional `.driftwatch/config.json` defaults |

## Key design decisions

1. **Read-only by construction.** The `terraform` package exposes `Init` and `Scan` only.
2. **Exit codes are part of the API.** `terraform plan -detailed-exitcode` uses 2 for "changes"; DriftWatch keeps 2 for the same meaning and uses 1 for policy denial and 3 for errors, so CI can branch on the result.
3. **Drift vs. pending changes.** Terraform's JSON separates `resource_drift` (changed outside Terraform) from `resource_changes` (what a plan would do). DriftWatch reports both.
4. **Sanitized models.** Structs hold address/type/action/severity only. Attribute values never reach reports or history.
5. **Standard library only.** No third-party Go dependencies.
6. **Testable without the tools.** Tests use fake `terraform`/`conftest` scripts and fixtures; real Conftest tests run when it is installed.
7. **Policy denial outranks change detection**, and a new scan invalidates the previous policy result.

## Data layout

```text
.driftwatch/                  (git-ignored, 0700)
  latest.tfplan               saved plan (0600)
  latest-plan.json            plan JSON (0600)
  latest-scan.json            sanitized scan summary
  latest-policy.json          latest policy result
  reports/                    driftwatch-report.{json,html,md}
  history/                    <timestamp>.json per check
```
