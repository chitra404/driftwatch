# Implementation Guide — Rocky Linux 10

This guide uses **Rocky Linux 10** and the project repository `chitra404/driftwatch`.
DriftWatch is a Go command-line project, not a website. The local example uses Terraform's
`local` provider, so you do not need a cloud account, cloud credentials, or a payment card.

## 1. Extract the project

Open a terminal in the directory where the ZIP was downloaded:

```bash
unzip DriftWatch_v1.zip
cd DriftWatch_v1
```

If you extracted it somewhere else, `cd` to the extracted `DriftWatch_v1` folder.
Keep the project in a normal user-owned directory, such as `~/Projects/`.

## 2. Check the required tools

The project needs:

- Go 1.23 or newer (the CI workflow currently uses Go 1.27)
- Terraform 1.5 or newer (CI currently tests 1.17.3)
- Conftest 0.71.1 for policy checks
- Git and Make

Install the basic command-line utilities used in this guide:

```bash
sudo dnf install -y make git curl tar
```

Check what is already installed:

```bash
go version
terraform version
conftest --version
git --version
make --version
```

Run the project's helper too:

```bash
chmod +x scripts/*.sh
scripts/check-prerequisites.sh
```

The helper reports missing tools; it does not install them.

### Install Terraform on Rocky Linux 10

Use HashiCorp's RHEL-family repository:

```bash
sudo dnf install -y dnf-plugins-core
sudo dnf config-manager --add-repo https://rpm.releases.hashicorp.com/RHEL/hashicorp.repo
sudo dnf install -y terraform
terraform version
```

### Install Conftest 0.71.1

For an x86_64 machine:

```bash
cd /tmp
curl -fLO https://github.com/open-policy-agent/conftest/releases/download/v0.71.1/conftest_0.71.1_Linux_x86_64.tar.gz
tar -xzf conftest_0.71.1_Linux_x86_64.tar.gz conftest
sudo install -m 0755 conftest /usr/local/bin/conftest
conftest --version
```

If the download URL or asset name has changed, use the Conftest 0.71.1 release page:
https://github.com/open-policy-agent/conftest/releases/tag/v0.71.1

### Go and Make

Go is already available on this workstation. Confirm it with `go version`.
If Go is missing or too old, install a current Linux release from https://go.dev/dl/.
The `make` and `git` commands should now be available. Re-run
`scripts/check-prerequisites.sh` after installing the other tools.

## 3. Review the project before running it

Read these files first:

1. `README.md` — what the project does and its commands
2. `docs/ARCHITECTURE.md` — how the components connect
3. `docs/SECURITY.md` — safety boundaries and limitations
4. `policy/main.rego` — the example policy rules

Important: the Go CLI performs Terraform `init`, `plan`, and `show`. It does not run
`terraform apply` or `terraform destroy`. The separate lab script asks Terraform to apply
the local example and requires your approval.

## 4. Run the Go checks

From the project root:

```bash
make all
```

This checks formatting, runs `go vet`, runs Go tests with the race detector, and builds
the `driftwatch` executable.

Then run the policy tests:

```bash
make policy-test
```

This requires Conftest. The command tests both the Rego rules and the supplied plan fixtures.

## 5. Create the local lab baseline

Run:

```bash
scripts/setup-lab.sh
```

The script initializes the example Terraform directory, checks formatting and validation,
then displays the plan. Read the plan before typing `yes` when Terraform asks for approval.

The script creates a local file at:

```text
examples/terraform/lab/generated-config.txt
```

It does not create cloud infrastructure.

## 6. Run the first DriftWatch check

```bash
./driftwatch check
echo "Exit code: $?"
```

Expected result: clean, with exit code `0`.

DriftWatch writes its working data and reports under `.driftwatch/`. The directory is
excluded by `.gitignore`; do not commit saved plans or plan JSON.

## 7. Simulate infrastructure drift

Run:

```bash
scripts/simulate-drift.sh
./driftwatch check
echo "Exit code: $?"
```

The helper deletes the generated local file outside Terraform. DriftWatch should detect
that Terraform wants to recreate it. The expected exit code is `2`.

Open the HTML report:

```bash
xdg-open .driftwatch/reports/driftwatch-report.html
```

Optional: run `scripts/simulate-drift.sh edit`. Depending on how the local provider
represents the content change, Terraform may propose a replacement. The example policy
denies replacement actions, so an exit code of `1` is a valid result.

## 8. Apply the reviewed correction

Run:

```bash
scripts/apply-reviewed-plan.sh
```

Read the Terraform plan. Only approve it if it matches the expected local lab correction.
The script blocks if the policy denies the plan. After Terraform finishes, verify:

```bash
./driftwatch check
```

Expected result: clean, exit code `0`.

## 9. Demonstrate a policy denial

Open `examples/terraform/main.tf` and temporarily change the managed file path to:

```hcl
filename = "/tmp/outside.txt"
```

Run:

```bash
./driftwatch check
echo "Exit code: $?"
```

The policy should deny a path outside the allowed `lab/` directory (exit code `1`).
Restore the original path in `main.tf` after the demonstration.

## 10. Run the full end-to-end test

This test uses a temporary copy of the local example and removes it when finished:

```bash
make e2e
```

It checks the baseline, drift detection, remediation, clean state, and policy denial.
It needs Go, Terraform, and Conftest. It does not use your actual cloud infrastructure.

## 11. Publish the project to GitHub

The project is configured for the GitHub account `chitra404`.

If the repository does not exist yet:

1. Sign in to GitHub.
2. Create a **public** repository named `driftwatch`.
3. Do not initialize it with a README, license, or `.gitignore` because those files are
   already in this project.

Then, from the project root:

```bash
git init
git add .
git status
git commit -m "Add DriftWatch infrastructure drift checker"
git branch -M main
git remote add origin https://github.com/chitra404/driftwatch.git
git push -u origin main
```

If you already have a repository with this project, do not repeat `git init` or add a
second `origin`. Check it first:

```bash
git remote -v
git status
```

After pushing, open the repository's **Actions** tab and wait for the `DriftWatch CI`
workflow to finish. Fix any failed check before creating a release.

## 12. Publish a versioned release

After CI passes on `main`, create and push the version tag:

```bash
git tag v1
git push origin v1
```

The Release workflow verifies the project and then publishes:

- Linux amd64 and arm64 binary archives
- SHA-256 checksums
- A GitHub Release
- A container image in GitHub Container Registry (GHCR)

The image name will be:

```text
ghcr.io/chitra404/driftwatch:v1
```

If the package is private, change its visibility in GitHub Packages before expecting other
people to pull it anonymously.

## 13. Optional: build and run the container on Rocky Linux

This workstation uses Podman. Build the image with:

```bash
make image CONTAINER_ENGINE=podman
```

Run a check against the local Terraform example:

```bash
podman run --rm \
  -v "$PWD:/work:Z" \
  -w /work \
  --user "$(id -u):$(id -g)" \
  driftwatch:v1 \
  check -dir examples/terraform
```

The `:Z` volume option lets Podman apply the SELinux label needed for the mounted project
directory. The container includes DriftWatch, Terraform, and Conftest. It still needs the
Terraform example's initialized state and local files to be present in the mounted project.

## 14. Optional GitHub workflows

The other workflows are examples and should only be enabled after you understand their
requirements:

- **Drift Monitor:** disabled until the repository variable
  `DRIFT_MONITOR_ENABLED` is set to `true`. Meaningful recurring checks require persistent
  Terraform state, normally through a remote backend. The local example is not persistent
  between GitHub-hosted runner jobs.
- **Deploy (approval required):** manual trigger from `main`. It expects a GitHub Environment
  named `production` with required reviewers. The included Terraform example only manages
  a local file; this is not a cloud deployment template.
- **Release:** triggered by pushing a version tag such as `v1`.

Do not add real cloud credentials or enable automatic applies just to make the demo look
more complete. For real infrastructure, first configure a remote backend with locking,
appropriate provider authentication (prefer short-lived OIDC credentials), least-privilege
permissions, and an approval process.

## 15. Understand your role in the project

Your role is to build, run, test, explain, and maintain the tool:

1. Explain how DriftWatch reads Terraform plans and separates planned changes from drift.
2. Show how Rego policies block risky actions and unsafe paths.
3. Demonstrate the exit codes and generated reports.
4. Explain how GitHub Actions runs tests and publishes releases.
5. Explain why the CLI is read-only and why applying changes requires a separate approval.
6. Be honest that the supplied example is a local lab, not a production cloud deployment.

You should be able to explain the code in this order:

1. `cmd/driftwatch/main.go`
2. `internal/cli/cli.go`
3. `internal/terraform/terraform.go` and `internal/terraform/plan.go`
4. `internal/policy/policy.go`
5. `internal/report/report.go`
6. `internal/history/history.go` and `internal/config/config.go`
7. `policy/main.rego` and `policy/main_test.rego`

## Troubleshooting

| Problem | What to check |
|---|---|
| `terraform: command not found` | Install Terraform and check `terraform version`. |
| `conftest: command not found` | Install Conftest 0.71.1; policy checks need it unless you deliberately use `-skip-policy`. |
| Provider download fails | Check network access to `registry.terraform.io`, then retry `terraform init`. |
| First check reports changes | Confirm you ran `scripts/setup-lab.sh` and approved the baseline apply. |
| Policy denies a plan | Read the policy finding and correct the Terraform change; do not weaken the policy just to get a pass. |
| Exit code `3` | This is a tooling/runtime error. Read stderr and verify the required binaries and Terraform directory. |
| Container cannot write reports | Keep the `--user` option and mount the project with `:Z`; check ownership and SELinux labels. |
