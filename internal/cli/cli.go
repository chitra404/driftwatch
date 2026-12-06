// Package cli implements the driftwatch command-line interface.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chitra404/driftwatch/internal/config"
	"github.com/chitra404/driftwatch/internal/history"
	"github.com/chitra404/driftwatch/internal/policy"
	"github.com/chitra404/driftwatch/internal/report"
	"github.com/chitra404/driftwatch/internal/terraform"
)

// version is overridden at build time:
//
//	go build -ldflags "-X github.com/chitra404/driftwatch/internal/cli.version=v1"
var version = "v1"

// exitError carries a specific process exit code (and optional message).
type exitError struct {
	code int
	msg  string
}

func (e exitError) Error() string { return e.msg }

type app struct {
	out, err io.Writer
	root     string
	cfg      config.Config
}

const usageText = `DriftWatch - Terraform Drift & Policy Checker

Usage:
  driftwatch <command> [options]

Commands:
  check      Scan + policy + report in one step (exit codes: 0 clean, 1 denied, 2 changes, 3 error)
  scan       Run a read-only terraform plan and record detected changes/drift
  policy     Evaluate the latest plan with Conftest/OPA
  report     Generate JSON, HTML and Markdown reports from the latest results
  status     Show the latest scan summary
  history    Show past check results
  init       Write a .driftwatch/config.json with project defaults
  version    Print the version

DriftWatch never runs terraform apply or destroy.
Run "driftwatch <command> -h" for command options.
`

// Run executes the CLI and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, usageText)
		return 0
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "DriftWatch %s\n", version)
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usageText)
		return 0
	}

	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return report.ExitError
	}
	cfg, _, err := config.Load(root)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return report.ExitError
	}
	cfg, err = config.ApplyEnv(cfg, os.Getenv)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return report.ExitError
	}
	a := &app{out: stdout, err: stderr, root: root, cfg: cfg}

	var runErr error
	switch cmd {
	case "init":
		runErr = a.runInit(rest)
	case "scan":
		runErr = a.runScan(rest)
	case "policy":
		runErr = a.runPolicy(rest)
	case "report":
		runErr = a.runReport(rest)
	case "check":
		runErr = a.runCheck(rest)
	case "status":
		runErr = a.runStatus(rest)
	case "history":
		runErr = a.runHistory(rest)
	default:
		fmt.Fprint(stderr, usageText)
		fmt.Fprintf(stderr, "\nerror: unknown command %q\n", cmd)
		return report.ExitError
	}

	if runErr == nil {
		return 0
	}
	if errors.Is(runErr, flag.ErrHelp) {
		return 0
	}
	var ee exitError
	if errors.As(runErr, &ee) {
		if ee.msg != "" {
			fmt.Fprintf(stderr, "error: %s\n", ee.msg)
		}
		return ee.code
	}
	fmt.Fprintf(stderr, "error: %v\n", runErr)
	return report.ExitError
}

func (a *app) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(a.err)
	return fs
}

// abs resolves a path relative to the project root.
func (a *app) abs(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(a.root, p)
}

func (a *app) runInit(args []string) error {
	fs := a.flags("init")
	dir := fs.String("dir", ".", "project directory")
	force := fs.Bool("force", false, "overwrite an existing config")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}
	path, err := config.Save(root, config.Default(), *force)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Wrote %s\nNext: driftwatch check\n", path)
	return nil
}

// doScan runs terraform init (if needed) and a read-only plan.
func (a *app) doScan(tfDir, outDir string, parallelism int) (terraform.ScanResult, error) {
	// A new scan invalidates old results even if a required tool is missing.
	for _, name := range []string{"latest-policy.json", "latest-scan.json", "latest-plan.json", "latest.tfplan"} {
		_ = os.Remove(filepath.Join(outDir, name))
	}
	tf := terraform.NewClient()
	if err := tf.Available(); err != nil {
		return terraform.ScanResult{}, err
	}
	if !terraform.IsInitialized(tfDir) {
		fmt.Fprintln(a.out, "Terraform directory is not initialized; running terraform init...")
		if err := tf.Init(tfDir); err != nil {
			return terraform.ScanResult{}, err
		}
	}
	fmt.Fprintln(a.out, "Running terraform plan (read-only: nothing will be applied)...")
	res, err := tf.Scan(tfDir, outDir, parallelism)
	if err != nil {
		return terraform.ScanResult{}, err
	}
	return res, nil
}

func (a *app) printScan(s terraform.ScanResult) {
	fmt.Fprintf(a.out, "Scan complete: %d pending change(s), %d drifted resource(s)\n", len(s.Changes), len(s.Drift))
	for _, d := range s.Drift {
		fmt.Fprintf(a.out, "  DRIFT   [%s] %s (%s)\n", d.Severity, d.Address, d.Action)
	}
	for _, c := range s.Changes {
		fmt.Fprintf(a.out, "  CHANGE  [%s] %s (%s)\n", c.Severity, c.Address, c.Action)
	}
}

func (a *app) runScan(args []string) error {
	fs := a.flags("scan")
	dir := fs.String("dir", a.cfg.TerraformDir, "Terraform working directory")
	out := fs.String("out", a.cfg.OutputDir, "DriftWatch output directory")
	par := fs.Int("parallelism", a.cfg.Parallelism, "Terraform parallelism")
	if err := fs.Parse(args); err != nil {
		return err
	}
	res, err := a.doScan(a.abs(*dir), a.abs(*out), *par)
	if err != nil {
		return err
	}
	a.printScan(res)
	if res.Detected() {
		fmt.Fprintln(a.out, "Review with: driftwatch policy && driftwatch report")
	}
	return nil
}

func (a *app) printPolicy(r policy.Result) {
	switch r.Status {
	case policy.StatusSkipped:
		fmt.Fprintf(a.out, "Policy: skipped (%s)\n", r.Note)
	case policy.StatusFail:
		fmt.Fprintf(a.out, "Policy: DENIED (%d finding(s))\n", len(r.Failures))
		for _, f := range r.Failures {
			fmt.Fprintf(a.out, "  DENY  %s\n", f.Message)
		}
	default:
		fmt.Fprintf(a.out, "Policy: passed (%d check(s))\n", r.Passed)
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(a.out, "  WARN  %s\n", w.Message)
	}
}

func (a *app) runPolicy(args []string) error {
	fs := a.flags("policy")
	plan := fs.String("plan", "", "Terraform plan JSON file (default: <out>/latest-plan.json)")
	pdir := fs.String("policy-dir", a.cfg.PolicyDir, "directory containing Rego policies")
	out := fs.String("out", a.cfg.OutputDir, "DriftWatch output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	outDir := a.abs(*out)
	planPath := *plan
	if planPath == "" {
		planPath = filepath.Join(outDir, "latest-plan.json")
	}
	res, err := policy.Evaluate(a.abs(planPath), a.abs(*pdir))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return err
	}
	if err := policy.Save(filepath.Join(outDir, "latest-policy.json"), res); err != nil {
		return err
	}
	a.printPolicy(res)
	if res.Status == policy.StatusFail {
		return exitError{code: report.ExitDenied}
	}
	return nil
}

// loadForReport reads the latest plan and (optional) policy result.
func (a *app) loadForReport(plan, outDir string) (terraform.ScanResult, policy.Result, error) {
	if plan == "" {
		plan = filepath.Join(outDir, "latest-plan.json")
	}
	scan, err := terraform.ReadPlan(a.abs(plan))
	if err != nil {
		return terraform.ScanResult{}, policy.Result{}, fmt.Errorf("cannot read plan (%v); run driftwatch scan first", err)
	}
	if latest, err := terraform.ReadScan(filepath.Join(outDir, "latest-scan.json")); err == nil {
		scan.WorkingDir = latest.WorkingDir
	}
	pol, err := policy.Load(filepath.Join(outDir, "latest-policy.json"))
	if err != nil {
		pol = policy.Skipped("policy has not been evaluated; run driftwatch policy")
	}
	return scan, pol, nil
}

func (a *app) runReport(args []string) error {
	fs := a.flags("report")
	plan := fs.String("plan", "", "Terraform plan JSON file (default: <out>/latest-plan.json)")
	out := fs.String("out", a.cfg.OutputDir, "DriftWatch output directory")
	reports := fs.String("reports", "", "report directory (default: <out>/reports)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	outDir := a.abs(*out)
	repDir := *reports
	if repDir == "" {
		repDir = filepath.Join(outDir, "reports")
	}
	scan, pol, err := a.loadForReport(*plan, outDir)
	if err != nil {
		return err
	}
	r := report.Build(version, scan, pol)
	p, err := report.Write(r, a.abs(repDir))
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Reports written:\n  JSON: %s\n  HTML: %s\n  MD:   %s\n", p.JSON, p.HTML, p.Markdown)
	return nil
}

func (a *app) runCheck(args []string) error {
	fs := a.flags("check")
	dir := fs.String("dir", a.cfg.TerraformDir, "Terraform working directory")
	out := fs.String("out", a.cfg.OutputDir, "DriftWatch output directory")
	pdir := fs.String("policy-dir", a.cfg.PolicyDir, "directory containing Rego policies")
	par := fs.Int("parallelism", a.cfg.Parallelism, "Terraform parallelism")
	skip := fs.Bool("skip-policy", false, "do not run Conftest (report will show policy as skipped)")
	reports := fs.String("reports", "", "report directory (default: <out>/reports)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	outDir := a.abs(*out)

	scan, err := a.doScan(a.abs(*dir), outDir, *par)
	if err != nil {
		return err
	}
	a.printScan(scan)

	var pol policy.Result
	if *skip {
		pol = policy.Skipped("skipped by -skip-policy")
	} else {
		pol, err = policy.Evaluate(scan.PlanJSONPath, a.abs(*pdir))
		if err != nil {
			return err
		}
		if err := policy.Save(filepath.Join(outDir, "latest-policy.json"), pol); err != nil {
			return err
		}
	}
	a.printPolicy(pol)

	r := report.Build(version, scan, pol)
	repDir := *reports
	if repDir == "" {
		repDir = filepath.Join(outDir, "reports")
	}
	p, err := report.Write(r, a.abs(repDir))
	if err != nil {
		return err
	}
	if _, err := history.Append(filepath.Join(outDir, "history"), history.Entry{
		Time: time.Now().UTC(), Verdict: r.Verdict, Changes: len(scan.Changes),
		Drift: len(scan.Drift), Policy: pol.Status, Counts: scan.Counts,
	}); err != nil {
		fmt.Fprintf(a.err, "warning: could not save scan history: %v\n", err)
	}
	// In GitHub Actions, show the report on the run's summary page.
	if sum := os.Getenv("GITHUB_STEP_SUMMARY"); sum != "" {
		if f, err := os.OpenFile(sum, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644); err == nil {
			_, _ = f.WriteString(r.Markdown())
			_ = f.Close()
		}
	}

	fmt.Fprintf(a.out, "\nResult: %s\nReport: %s\n", r.VerdictText(), p.HTML)
	if r.ExitCode != report.ExitClean {
		return exitError{code: r.ExitCode}
	}
	return nil
}

func (a *app) runStatus(args []string) error {
	fs := a.flags("status")
	out := fs.String("out", a.cfg.OutputDir, "DriftWatch output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	outDir := a.abs(*out)
	scan, err := terraform.ReadScan(filepath.Join(outDir, "latest-scan.json"))
	if err != nil {
		return errors.New("no scan found; run driftwatch scan (or check) first")
	}
	state := "clean"
	if scan.Detected() {
		state = "changes detected"
	}
	fmt.Fprintf(a.out, "Latest scan: %s\nStatus: %s\nPending changes: %d\nDrifted resources: %d\n",
		scan.ScannedAt.Format("2006-01-02 15:04:05 MST"), state, len(scan.Changes), len(scan.Drift))
	if strings.TrimSpace(scan.WorkingDir) != "" {
		fmt.Fprintf(a.out, "Terraform directory: %s\n", scan.WorkingDir)
	}
	if pol, err := policy.Load(filepath.Join(outDir, "latest-policy.json")); err == nil {
		fmt.Fprintf(a.out, "Policy: %s\n", pol.Status)
	}
	return nil
}

func (a *app) runHistory(args []string) error {
	fs := a.flags("history")
	out := fs.String("out", a.cfg.OutputDir, "DriftWatch output directory")
	n := fs.Int("n", 10, "number of entries to show")
	if err := fs.Parse(args); err != nil {
		return err
	}
	entries, err := history.List(filepath.Join(a.abs(*out), "history"), *n)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		fmt.Fprintln(a.out, "No history yet; run driftwatch check.")
		return nil
	}
	fmt.Fprintf(a.out, "%-21s %-18s %-8s %-6s %s\n", "TIME (UTC)", "VERDICT", "CHANGES", "DRIFT", "POLICY")
	for _, e := range entries {
		fmt.Fprintf(a.out, "%-21s %-18s %-8d %-6d %s\n",
			e.Time.Format("2006-01-02 15:04:05"), e.Verdict, e.Changes, e.Drift, e.Policy)
	}
	return nil
}
