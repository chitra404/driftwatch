# DriftWatch

**Terraform Drift & Policy Checker** — a Go command-line project I built to practise working with Terraform plans, policy checks, reporting, and CI/CD. It runs a *read-only* `terraform plan`, checks for pending changes and drift, evaluates the plan with OPA/Rego through Conftest, and creates JSON, HTML and Markdown reports.

> The Go CLI does not run `terraform apply` or `destroy`. Applying is kept separate so a person has to review the plan first.

## Why I built it

I wanted a project that connects Go programming with tools used in DevOps. Infrastructure can change outside Terraform, and a plan can also include risky actions. DriftWatch gives me a way to inspect a plan, run a few policy checks, and review a report before deciding what to do next.

## How it works

```text
Terraform HCL (expected state)
        |
        v
terraform plan -refresh=true -detailed-exitcode   (read-only)
        |
        v
terraform show -json  -->  .driftwatch/latest-plan.json (0600)
        |
        +--> parse: resource_changes (pending)  +  resource_drift (changed outside Terraform)
        |
        v
Conftest + Rego policy  -->  pass / deny
        |
        v
Reports (JSON, HTML, Markdown) + scan history
        |
        v
Human review  -->  manual terraform apply (scripts/apply-reviewed-plan.sh)
```

## Exit codes (`driftwatch check`)

| Code | Meaning |
|---|---|
| 0 | Clean: no changes, policy passed |
| 1 | Policy **denied** the plan (outranks everything else) |
| 2 | Changes or drift detected, policy passed |
| 3 | Tool/runtime error (missing Terraform/Conftest, plan failed, ...) |

## Requirements

- Go 1.23+ (the CI and container build use Go 1.27)
- Terraform 1.5+ (CI currently tests Terraform 1.17.3)
- Conftest 0.71.1 (not needed if you pass `-skip-policy`)

The example uses Terraform's `local` provider: **no cloud account, credentials or payment card needed.**

## Quick start

```bash
scripts/check-prerequisites.sh          # verify tools are installed
scripts/setup-lab.sh            # build + create the baseline lab file (you type "yes")
./driftwatch check              # expect: clean (exit 0)

scripts/simulate-drift.sh       # delete the lab file outside Terraform
./driftwatch check              # expect: drift detected (exit 2)
xdg-open .driftwatch/reports/driftwatch-report.html

scripts/apply-reviewed-plan.sh            # review the plan, approve the fix yourself
./driftwatch check              # clean again
```

Optional: `scripts/simulate-drift.sh edit` changes the file content. Depending on the provider behavior, Terraform may propose an update or replacement. A replacement is denied by the default policy.

Show a policy denial: change the `filename` in `examples/terraform/main.tf` to `/tmp/outside.txt` and run `./driftwatch check`. Exit code 1.

## Commands

```text
driftwatch check   [-dir DIR] [-out DIR] [-policy-dir DIR] [-parallelism N] [-skip-policy] [-reports DIR]
driftwatch scan    [-dir DIR] [-out DIR] [-parallelism N]
driftwatch policy  [-plan FILE] [-policy-dir DIR] [-out DIR]
driftwatch report  [-plan FILE] [-out DIR] [-reports DIR]
driftwatch status  [-out DIR]
driftwatch history [-n 10]
driftwatch init    [-dir DIR] [-force]       # optional .driftwatch/config.json
driftwatch version
```

Defaults come from `.driftwatch/config.json` when present; flags always override.

## Policies (`policy/main.rego`)

1. Destructive actions (`delete`, or `replace`) are denied.
2. Managed `local_file` paths must stay inside a `lab/` directory (parent-directory traversal is blocked, and unknown paths are denied).
3. Public S3 ACLs are denied; unknown ACL values are also denied (illustrative).
4. Unencrypted EBS volumes are denied; unknown encryption values are also denied (illustrative).

Rego unit tests live in `policy/main_test.rego` (`make policy-test`).

## Container image (Docker / Podman)

```bash
make image
docker run --rm -v "$PWD":/work -w /work --user "$(id -u):$(id -g)" driftwatch:v1 \
  check -dir examples/terraform

# Rocky Linux with Podman:
make image CONTAINER_ENGINE=podman
podman run --rm -v "$PWD:/work:Z" -w /work --user "$(id -u):$(id -g)" driftwatch:v1 \
  check -dir examples/terraform
```

The image sets `DRIFTWATCH_POLICY_DIR=/opt/driftwatch/policy`, so no `-policy-dir` flag is needed. Other environment overrides: `DRIFTWATCH_TERRAFORM_DIR`, `DRIFTWATCH_OUTPUT_DIR`, `DRIFTWATCH_PARALLELISM`, and `DRIFTWATCH_TIMEOUT` (subprocess timeout, default `30m`).

The image bundles DriftWatch, Terraform 1.17.3 and Conftest 0.71.1 and runs as a non-root user.

## CI/CD (GitHub Actions)

```text
push / PR --> CI (go, policy, terraform, docker, e2e drift test)
tag v*.*.* -> Release: binaries (linux amd64/arm64) + checksums + GitHub Release + image on ghcr.io
every 6h ---> Drift Monitor: driftwatch check -> opens/updates/closes a "drift" issue
manual -----> Deploy: initial check -> [human approval] -> fresh plan + policy check -> apply that plan
```

| Workflow | Trigger | What it does |
|---|---|---|
| `ci.yml` | push, PR | gofmt, vet, race tests, Rego tests + fixtures, Terraform fmt/validate, real end-to-end drift test, Docker build |
| `release.yml` | tag `v*.*.*` | verifies, builds binaries, publishes a GitHub Release with checksums, pushes `ghcr.io/<owner>/driftwatch:<version>` and `:latest` |
| `drift-monitor.yml` | every 6 hours, manual | runs `driftwatch check`; opens/updates a GitHub issue on drift or denial, closes it when clean. **Off until you set repo variable `DRIFT_MONITOR_ENABLED=true`** |
| `deploy.yml` | manual only, `main` only | check and policy gate, then the `production` Environment pauses for a reviewer, then it creates a fresh plan after approval, evaluates that plan, and applies that exact saved plan |

Notes:
- Read-only permissions by default; only the jobs that need `contents: write`, `packages: write` or `issues: write` get them.
- The end-to-end test uses a temporary local file on the runner. The default deploy example also uses the local Terraform provider; it does not provision cloud resources. Cloud credentials and provider login are not preconfigured in these workflows.
- Drift monitoring needs **persisted Terraform state** (a remote backend) to be meaningful. Set repo variable `TERRAFORM_DIR` to your real Terraform directory. Against the local example, every fresh runner looks like "never applied".
- Release: `git tag v1 && git push origin v1`.
- Dependabot keeps Go modules, Actions and Docker bases current.

## Project layout

```text
cmd/driftwatch/        entry point
internal/cli/          commands and exit codes
internal/terraform/    read-only Terraform execution + plan parsing
internal/policy/       Conftest integration (JSON results)
internal/report/       verdict logic + JSON/HTML/Markdown reports
internal/history/      sanitized scan history
internal/config/       optional project config
policy/                Rego policies + Rego tests
testdata/plans/        plan fixtures (clean, safe, drift, delete, replace, path-escape)
examples/terraform/    safe local example
scripts/               prerequisite check, lab setup, drift simulation, reviewed apply, e2e test
docs/                  architecture, implementation guide, security notes and specification
```

## Safety model

- The Go CLI only runs `init`, `plan` and `show`. There is no code path to `apply`/`destroy` in the Go code. Terraform plan uses a five-minute state-lock wait.
- For the local example, `scripts/apply-reviewed-plan.sh` asks for Terraform approval. The GitHub deploy workflow is a separate example that needs a protected Environment and a required reviewer.
- `terraform plan` can still refresh and contact providers; use least-privilege credentials.
- Plan JSON and saved plans are written `0600`; `.driftwatch/` is git-ignored.
- Reports do not include Terraform resource attribute values; policy messages are kept short and do not print the rejected value.
- A policy pass is not a security audit.

## Limitations / roadmap

- Not a continuous monitor: it detects what Terraform's refresh and plan can see, on demand or in CI.
- Next: history diffing, Slack/email alerts, remote backend guidance, more policy packs, signed reports.
- Unattended remediation is out of scope. The included examples require a person to approve the local Terraform apply or the protected GitHub deployment job.


## Publishing the project

DriftWatch is a command-line tool, not a web server. Its deployment target is a GitHub Release and a container image in GitHub Container Registry (GHCR).

1. Push the project to a GitHub repository with the default branch named `main`.
2. Wait for the `DriftWatch CI` workflow to pass.
3. To publish binaries and a container image, create and push a version tag, for example `git tag v1 && git push origin v1`.
4. The Release workflow publishes Linux amd64/arm64 archives, checksums, a GitHub Release, and `ghcr.io/<owner>/driftwatch:<version>`.
5. To use the approval-gated example deploy, create a GitHub Environment named `production` and add at least one required reviewer before running the workflow from `main`.

The included Terraform example only manages a local file. It is a safe demonstration, not a production cloud deployment. For real infrastructure, configure a remote backend and state locking, add the correct cloud authentication (prefer short-lived OIDC credentials), and review the workflow before enabling it. The example workflow is not a ready-made cloud deployment.
