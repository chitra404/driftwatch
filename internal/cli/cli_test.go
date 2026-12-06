package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestVersionAndHelp(t *testing.T) {
	if code, out, _ := run(t, "version"); code != 0 || !strings.Contains(out, "DriftWatch") {
		t.Fatalf("version: %d %q", code, out)
	}
	if code, out, _ := run(t); code != 0 || !strings.Contains(out, "check") {
		t.Fatalf("usage: %d %q", code, out)
	}
}

func TestUnknownCommand(t *testing.T) {
	if code, _, _ := run(t, "explode"); code != 3 {
		t.Fatalf("want exit 3, got %d", code)
	}
}

// setup runs in an empty temp project with a fake terraform that returns the
// given fixture. It returns the absolute policy directory.
func setup(t *testing.T, fixture string, planExit string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	if _, err := exec.LookPath("conftest"); err != nil {
		t.Skip("conftest not installed")
	}
	script := `#!/bin/sh
case "$1" in
  init) exit 0 ;;
  plan) for a in "$@"; do case "$a" in -out=*) out="${a#-out=}";; esac; done
        echo plan > "$out"; exit ` + planExit + ` ;;
  show) cat "$FAKE_TF_SHOW_JSON" ;;
esac
`
	bin := filepath.Join(t.TempDir(), "terraform")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DRIFTWATCH_TERRAFORM_BIN", bin)
	fx, _ := filepath.Abs("../../testdata/plans/" + fixture)
	t.Setenv("FAKE_TF_SHOW_JSON", fx)
	pol, _ := filepath.Abs("../../policy")

	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, "tf"), 0o755); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Getwd()
	if err := os.Chdir(proj); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	return pol
}

func TestCheckExitCodes(t *testing.T) {
	cases := []struct {
		name, fixture, planExit string
		want                    int
	}{
		{"clean", "plan-clean.json", "0", 0},
		{"changes", "plan-safe.json", "2", 2},
		{"drift", "plan-drift.json", "2", 2},
		{"denied", "plan-delete.json", "2", 1},
		{"path escape denied", "plan-path-escape.json", "2", 1},
		{"terraform failure", "plan-clean.json", "1", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pol := setup(t, c.fixture, c.planExit)
			code, out, errs := run(t, "check", "-dir", "tf", "-policy-dir", pol)
			if code != c.want {
				t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", code, c.want, out, errs)
			}
			if c.want != 3 {
				if _, err := os.Stat(".driftwatch/reports/driftwatch-report.html"); err != nil {
					t.Fatalf("report not written: %v", err)
				}
			}
		})
	}
}

func TestCheckThenStatusReportHistory(t *testing.T) {
	pol := setup(t, "plan-drift.json", "2")
	if code, _, errs := run(t, "check", "-dir", "tf", "-policy-dir", pol); code != 2 {
		t.Fatalf("check: %d %s", code, errs)
	}
	if code, out, _ := run(t, "status"); code != 0 || !strings.Contains(out, "Drifted resources: 1") {
		t.Fatalf("status: %d %q", code, out)
	}
	if code, out, _ := run(t, "history"); code != 0 || !strings.Contains(out, "changes_detected") {
		t.Fatalf("history: %d %q", code, out)
	}
	if code, out, errs := run(t, "report"); code != 0 || !strings.Contains(out, "HTML") {
		t.Fatalf("report: %d %q %q", code, out, errs)
	}
}

func TestSkipPolicy(t *testing.T) {
	setup(t, "plan-delete.json", "2")
	// With policy skipped, a delete is reported as changes (2), not denied (1).
	if code, _, errs := run(t, "check", "-dir", "tf", "-skip-policy"); code != 2 {
		t.Fatalf("exit %d: %s", code, errs)
	}
}

func TestPolicyCommandDeniedExitCode(t *testing.T) {
	pol := setup(t, "plan-delete.json", "2")
	if code, _, errs := run(t, "scan", "-dir", "tf"); code != 0 {
		t.Fatalf("scan: %d %s", code, errs)
	}
	if code, out, _ := run(t, "policy", "-policy-dir", pol); code != 1 || !strings.Contains(out, "DENY") {
		t.Fatalf("policy: %d %q", code, out)
	}
}

func TestInitWritesConfigOnce(t *testing.T) {
	proj := t.TempDir()
	if code, _, errs := run(t, "init", "-dir", proj); code != 0 {
		t.Fatalf("init: %d %s", code, errs)
	}
	if code, _, _ := run(t, "init", "-dir", proj); code == 0 {
		t.Fatal("second init must refuse to overwrite")
	}
	if code, _, _ := run(t, "init", "-dir", proj, "-force"); code != 0 {
		t.Fatal("init -force must succeed")
	}
}

func TestStatusWithoutScan(t *testing.T) {
	old, _ := os.Getwd()
	_ = os.Chdir(t.TempDir())
	defer os.Chdir(old)
	if code, _, _ := run(t, "status"); code != 3 {
		t.Fatalf("want 3, got %d", code)
	}
}
