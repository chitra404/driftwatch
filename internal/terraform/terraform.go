// Package terraform runs Terraform without applying infrastructure changes
// and parses its plan output. It never invokes `terraform apply` or `destroy`.
package terraform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// DefaultTimeout bounds every Terraform/Conftest subprocess so a hung provider
// or backend cannot block a CI job forever. Override with DRIFTWATCH_TIMEOUT
// (a Go duration such as "45m").
const DefaultTimeout = 30 * time.Minute

// Timeout returns the subprocess timeout from DRIFTWATCH_TIMEOUT or the default.
func Timeout() time.Duration {
	if v := os.Getenv("DRIFTWATCH_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return DefaultTimeout
}

// Client wraps the Terraform executable.
type Client struct {
	Bin string
}

// NewClient returns a Client. The binary can be overridden with
// DRIFTWATCH_TERRAFORM_BIN (useful for tests and wrapper scripts).
func NewClient() Client {
	bin := os.Getenv("DRIFTWATCH_TERRAFORM_BIN")
	if bin == "" {
		bin = "terraform"
	}
	return Client{Bin: bin}
}

// Available checks that the Terraform executable can be found.
func (c Client) Available() error {
	if _, err := exec.LookPath(c.Bin); err != nil {
		return fmt.Errorf("terraform executable %q not found in PATH; install Terraform 1.5+ and retry", c.Bin)
	}
	return nil
}

type cmdResult struct {
	Stdout   []byte
	Stderr   string
	ExitCode int
}

// run executes terraform. A non-zero exit status is NOT returned as an error:
// callers decide what each exit code means (plan uses 2 for "changes present").
// An error is returned only if the process could not be started.
func (c Client) run(dir string, args ...string) (cmdResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout())
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Bin, args...)
	cmd.Dir = dir
	// Provider child processes can keep the pipes open after Terraform is
	// killed; WaitDelay makes sure we still return promptly after a timeout.
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = append(os.Environ(), "TF_IN_AUTOMATION=1", "TF_INPUT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	res := cmdResult{}
	err := cmd.Run()
	res.Stdout = stdout.Bytes()
	res.Stderr = stderr.String()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return res, fmt.Errorf("terraform %s timed out after %s (raise DRIFTWATCH_TIMEOUT if this is expected)", strings.Join(args[:1], ""), Timeout())
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
			return res, nil
		}
		return res, fmt.Errorf("run %s: %w", c.Bin, err)
	}
	return res, nil
}

func failure(op string, res cmdResult) error {
	msg := strings.TrimSpace(res.Stderr)
	if msg == "" {
		msg = strings.TrimSpace(string(res.Stdout))
	}
	return fmt.Errorf("terraform %s failed (exit code %d):\n%s", op, res.ExitCode, msg)
}

// IsInitialized reports whether dir has been through `terraform init`.
func IsInitialized(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".terraform"))
	return err == nil && info.IsDir()
}

// Init runs `terraform init` in dir.
func (c Client) Init(dir string) error {
	res, err := c.run(dir, "init", "-input=false", "-no-color")
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return failure("init", res)
	}
	return nil
}

// Scan creates a plan, exports its JSON, and returns a sanitized summary.
// It deliberately never runs terraform apply.
func (c Client) Scan(dir, outputDir string, parallelism int) (ScanResult, error) {
	if parallelism < 1 {
		return ScanResult{}, fmt.Errorf("parallelism must be at least 1")
	}
	// New output directories are private by default. Existing user-supplied
	// directories are left with their current permissions.
	if err := os.MkdirAll(outputDir, 0o700); err != nil {
		return ScanResult{}, err
	}
	planPath := filepath.Join(outputDir, "latest.tfplan")
	jsonPath := filepath.Join(outputDir, "latest-plan.json")
	scanPath := filepath.Join(outputDir, "latest-scan.json")
	// Remove previous results first so a failed scan cannot leave stale data
	// looking like the result of the latest run.
	_ = os.Remove(jsonPath)
	_ = os.Remove(scanPath)

	// Terraform plan files can contain sensitive values. Create the file with
	// owner-only permissions before Terraform writes to it; chmod afterwards
	// as an extra safeguard in case the CLI replaces the file.
	planFile, err := os.OpenFile(planPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return ScanResult{}, fmt.Errorf("prepare private plan file: %w", err)
	}
	if err := planFile.Close(); err != nil {
		_ = os.Remove(planPath)
		return ScanResult{}, fmt.Errorf("close private plan file: %w", err)
	}
	if err := os.Chmod(planPath, 0o600); err != nil {
		return ScanResult{}, fmt.Errorf("secure plan file: %w", err)
	}

	// -detailed-exitcode: 0 = no changes, 1 = error, 2 = changes present.
	res, err := c.run(dir, "plan", "-input=false", "-no-color", "-refresh=true",
		"-lock-timeout=5m", "-detailed-exitcode", fmt.Sprintf("-parallelism=%d", parallelism), "-out="+planPath)
	if err != nil {
		_ = os.Remove(planPath)
		return ScanResult{}, err
	}
	if err := os.Chmod(planPath, 0o600); err != nil {
		_ = os.Remove(planPath)
		return ScanResult{}, fmt.Errorf("secure saved plan: %w", err)
	}
	if res.ExitCode != 0 && res.ExitCode != 2 {
		_ = os.Remove(planPath)
		return ScanResult{}, failure("plan", res)
	}

	show, err := c.run(dir, "show", "-json", planPath)
	if err != nil {
		_ = os.Remove(planPath)
		return ScanResult{}, err
	}
	if show.ExitCode != 0 {
		_ = os.Remove(planPath)
		return ScanResult{}, failure("show", show)
	}
	// Plan JSON may contain sensitive values. Chmod after writing as well,
	// because WriteFile does not change permissions on an existing file.
	if err := os.WriteFile(jsonPath, show.Stdout, 0o600); err != nil {
		return ScanResult{}, err
	}
	if err := os.Chmod(jsonPath, 0o600); err != nil {
		_ = os.Remove(jsonPath)
		_ = os.Remove(planPath)
		return ScanResult{}, fmt.Errorf("secure plan JSON: %w", err)
	}

	result, err := ParsePlan(show.Stdout)
	if err != nil {
		_ = os.Remove(planPath)
		_ = os.Remove(jsonPath)
		return ScanResult{}, err
	}
	result.ScannedAt = time.Now().UTC()
	result.WorkingDir = dir
	result.PlanJSONPath = jsonPath

	status, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return ScanResult{}, err
	}
	if err := os.WriteFile(scanPath, append(status, '\n'), 0o644); err != nil {
		return ScanResult{}, err
	}
	return result, nil
}

// ReadPlan parses an existing plan JSON file. The scan time is the file's
// modification time, so a report always reflects when the plan was created.
func ReadPlan(path string) (ScanResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ScanResult{}, err
	}
	result, err := ParsePlan(data)
	if err != nil {
		return ScanResult{}, err
	}
	if info, err := os.Stat(path); err == nil {
		result.ScannedAt = info.ModTime().UTC()
	}
	result.PlanJSONPath = path
	return result, nil
}

// ReadScan loads a previously saved latest-scan.json.
func ReadScan(path string) (ScanResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ScanResult{}, err
	}
	var result ScanResult
	if err := json.Unmarshal(data, &result); err != nil {
		return ScanResult{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return result, nil
}
