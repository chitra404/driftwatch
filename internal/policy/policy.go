// Package policy evaluates Terraform plan JSON against Rego policies by
// invoking Conftest, and turns its JSON output into structured findings.
package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/chitra404/driftwatch/internal/terraform"
)

// Policy evaluation statuses.
const (
	StatusPass    = "pass"
	StatusFail    = "fail"
	StatusSkipped = "skipped"
)

// Finding is a single policy message (a denial or a warning).
type Finding struct {
	Namespace string `json:"namespace"`
	Message   string `json:"message"`
}

// Result is the outcome of one policy evaluation.
type Result struct {
	Status      string    `json:"status"`
	Passed      int       `json:"passed"`
	Failures    []Finding `json:"failures"`
	Warnings    []Finding `json:"warnings"`
	PolicyDir   string    `json:"policy_dir"`
	Note        string    `json:"note,omitempty"`
	EvaluatedAt time.Time `json:"evaluated_at"`
}

// Skipped returns a Result for when policy evaluation did not run.
func Skipped(note string) Result {
	return Result{Status: StatusSkipped, Note: note, Failures: []Finding{}, Warnings: []Finding{}}
}

// Bin returns the Conftest executable name. Override with DRIFTWATCH_CONFTEST_BIN.
func Bin() string {
	if b := os.Getenv("DRIFTWATCH_CONFTEST_BIN"); b != "" {
		return b
	}
	return "conftest"
}

// Available checks that Conftest can be found.
func Available() error {
	if _, err := exec.LookPath(Bin()); err != nil {
		return fmt.Errorf("conftest executable %q not found in PATH; install Conftest (https://www.conftest.dev/install/) or use -skip-policy", Bin())
	}
	return nil
}

// conftestFile mirrors one element of `conftest test --output json`.
type conftestFile struct {
	Filename  string          `json:"filename"`
	Namespace string          `json:"namespace"`
	Successes json.RawMessage `json:"successes"`
	Failures  []conftestMsg   `json:"failures"`
	Warnings  []conftestMsg   `json:"warnings"`
}

type conftestMsg struct {
	Msg string `json:"msg"`
}

// successCount tolerates both an integer and a list, which differ across Conftest versions.
func successCount(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n
	}
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err == nil {
		return len(list)
	}
	return 0
}

// Parse converts Conftest JSON output into a Result.
func Parse(data []byte) (Result, error) {
	var files []conftestFile
	if err := json.Unmarshal(data, &files); err != nil {
		return Result{}, fmt.Errorf("decode conftest output: %w", err)
	}
	res := Result{Failures: []Finding{}, Warnings: []Finding{}}
	for _, f := range files {
		res.Passed += successCount(f.Successes)
		for _, m := range f.Failures {
			res.Failures = append(res.Failures, Finding{Namespace: f.Namespace, Message: m.Msg})
		}
		for _, m := range f.Warnings {
			res.Warnings = append(res.Warnings, Finding{Namespace: f.Namespace, Message: m.Msg})
		}
	}
	res.Status = StatusPass
	if len(res.Failures) > 0 {
		res.Status = StatusFail
	}
	return res, nil
}

// Evaluate runs `conftest test` against planPath using the Rego files in policyDir.
// A policy denial is reported in the Result (Status == fail), not as an error;
// an error means the evaluation itself could not be completed.
func Evaluate(planPath, policyDir string) (Result, error) {
	if err := Available(); err != nil {
		return Result{}, err
	}
	if info, err := os.Stat(policyDir); err != nil || !info.IsDir() {
		return Result{}, fmt.Errorf("policy directory %q not found", policyDir)
	}
	if _, err := os.Stat(planPath); err != nil {
		return Result{}, fmt.Errorf("plan JSON not found at %s; run driftwatch scan first", planPath)
	}

	ctx, cancel := context.WithTimeout(context.Background(), terraform.Timeout())
	defer cancel()
	cmd := exec.CommandContext(ctx, Bin(), "test", planPath, "--policy", policyDir, "--output", "json", "--no-color")
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if runErr != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Result{}, fmt.Errorf("conftest timed out after %s (raise DRIFTWATCH_TIMEOUT if this is expected)", terraform.Timeout())
	}

	exitCode := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return Result{}, fmt.Errorf("run conftest: %w", runErr)
		}
		exitCode = exitErr.ExitCode()
	}

	res, parseErr := Parse(stdout.Bytes())
	if parseErr != nil {
		return Result{}, fmt.Errorf("conftest exited with code %d and produced no usable output: %s",
			exitCode, strings.TrimSpace(stderr.String()))
	}
	// Non-zero exit with no failures parsed means something other than a denial went wrong.
	if exitCode != 0 && len(res.Failures) == 0 {
		return Result{}, fmt.Errorf("conftest exited with code %d: %s", exitCode, strings.TrimSpace(stderr.String()))
	}
	res.PolicyDir = policyDir
	res.EvaluatedAt = time.Now().UTC()
	return res, nil
}

// Save writes a Result as JSON.
func Save(path string, r Result) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// Load reads a Result saved by Save.
func Load(path string) (Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	var r Result
	if err := json.Unmarshal(data, &r); err != nil {
		return Result{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return r, nil
}
