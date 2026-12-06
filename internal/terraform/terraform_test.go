package terraform

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const fixtures = "../../testdata/plans/"

func load(t *testing.T, name string) ScanResult {
	t.Helper()
	data, err := os.ReadFile(fixtures + name)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ParsePlan(data)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestActionLabel(t *testing.T) {
	cases := map[string][]string{
		"no-op":   {"no-op"},
		"create":  {"create"},
		"update":  {"update"},
		"delete":  {"delete"},
		"replace": {"delete", "create"},
	}
	for want, in := range cases {
		if got := ActionLabel(in); got != want {
			t.Errorf("ActionLabel(%v) = %q, want %q", in, got, want)
		}
	}
	if ActionLabel([]string{"create", "delete"}) != "replace" {
		t.Error("create+delete must be a replace")
	}
}

func TestSeverity(t *testing.T) {
	for label, want := range map[string]string{"delete": SeverityHigh, "replace": SeverityHigh,
		"update": SeverityMedium, "create": SeverityLow, "read": SeverityInfo} {
		if got := SeverityFor(label); got != want {
			t.Errorf("SeverityFor(%q) = %q, want %q", label, got, want)
		}
	}
}

// Regression test: actions live under change.actions. A parser that reads
// them from the wrong place would count every resource as changed.
func TestNoOpIsNotAChange(t *testing.T) {
	res := load(t, "plan-clean.json")
	if res.HasChanges || res.Detected() {
		t.Fatalf("no-op plan must be clean, got %+v", res)
	}
}

func TestUpdateIsAChange(t *testing.T) {
	res := load(t, "plan-safe.json")
	if !res.HasChanges || len(res.Changes) != 1 || res.Changes[0].Action != "update" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Counts["update"] != 1 || res.Changes[0].Severity != SeverityMedium {
		t.Fatalf("bad counts/severity: %+v", res)
	}
}

func TestDriftIsParsedSeparately(t *testing.T) {
	res := load(t, "plan-drift.json")
	if len(res.Drift) != 1 || len(res.Changes) != 1 {
		t.Fatalf("want 1 drift + 1 change, got %d + %d", len(res.Drift), len(res.Changes))
	}
}

func TestReplaceIsHighSeverity(t *testing.T) {
	res := load(t, "plan-replace.json")
	if res.Changes[0].Action != "replace" || res.Changes[0].Severity != SeverityHigh {
		t.Fatalf("unexpected: %+v", res.Changes[0])
	}
}

func TestInvalidJSON(t *testing.T) {
	if _, err := ParsePlan([]byte("not json")); err == nil {
		t.Fatal("expected error")
	}
}

// fakeTerraform installs a tiny shell script that imitates the terraform CLI.
func fakeTerraform(t *testing.T) Client {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake needs a POSIX shell")
	}
	script := `#!/bin/sh
case "$1" in
  init) exit 0 ;;
  plan)
    for a in "$@"; do case "$a" in -out=*) out="${a#-out=}";; esac; done
    echo plan > "$out"
    echo "plan stderr noise" >&2
    exit ${FAKE_TF_PLAN_EXIT:-2} ;;
  show) cat "$FAKE_TF_SHOW_JSON" ;;
esac
`
	bin := filepath.Join(t.TempDir(), "terraform")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return Client{Bin: bin}
}

func abs(t *testing.T, p string) string {
	t.Helper()
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestScanHandlesExitCodeTwo(t *testing.T) {
	c := fakeTerraform(t)
	t.Setenv("FAKE_TF_PLAN_EXIT", "2")
	t.Setenv("FAKE_TF_SHOW_JSON", abs(t, fixtures+"plan-safe.json"))
	out := filepath.Join(t.TempDir(), "private-output")
	res, err := c.Scan(t.TempDir(), out, 4)
	if err != nil {
		t.Fatalf("exit code 2 must not be an error: %v", err)
	}
	if !res.HasChanges {
		t.Fatal("expected changes")
	}
	for _, f := range []string{"latest.tfplan", "latest-plan.json", "latest-scan.json"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	dirInfo, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Errorf("output directory must be private, got %v", dirInfo.Mode().Perm())
	}
	for _, name := range []string{"latest.tfplan", "latest-plan.json"} {
		info, statErr := os.Stat(filepath.Join(out, name))
		if statErr != nil {
			t.Fatalf("stat %s: %v", name, statErr)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s must be owner-only, got %v", name, info.Mode().Perm())
		}
	}
	back, err := ReadScan(filepath.Join(out, "latest-scan.json"))
	if err != nil || len(back.Changes) != 1 {
		t.Fatalf("ReadScan: %v %+v", err, back)
	}
}

func TestScanCleanPlan(t *testing.T) {
	c := fakeTerraform(t)
	t.Setenv("FAKE_TF_PLAN_EXIT", "0")
	t.Setenv("FAKE_TF_SHOW_JSON", abs(t, fixtures+"plan-clean.json"))
	res, err := c.Scan(t.TempDir(), t.TempDir(), 4)
	if err != nil || res.Detected() {
		t.Fatalf("want clean scan, got err=%v res=%+v", err, res)
	}
}

func TestScanPlanFailureIsAnError(t *testing.T) {
	c := fakeTerraform(t)
	t.Setenv("FAKE_TF_PLAN_EXIT", "1")
	t.Setenv("FAKE_TF_SHOW_JSON", abs(t, fixtures+"plan-clean.json"))
	if _, err := c.Scan(t.TempDir(), t.TempDir(), 4); err == nil {
		t.Fatal("exit code 1 from plan must be an error")
	}
}

func TestScanRejectsBadParallelism(t *testing.T) {
	if _, err := (Client{Bin: "terraform"}).Scan(".", t.TempDir(), 0); err == nil {
		t.Fatal("expected error")
	}
}

func TestAvailableMissingBinary(t *testing.T) {
	if err := (Client{Bin: "definitely-not-terraform-xyz"}).Available(); err == nil {
		t.Fatal("expected error")
	}
}

func TestReadPlan(t *testing.T) {
	res, err := ReadPlan(fixtures + "plan-delete.json")
	if err != nil || res.Changes[0].Action != "delete" || res.ScannedAt.IsZero() {
		t.Fatalf("unexpected: %v %+v", err, res)
	}
}

func TestParsePlanRequiresFormatVersion(t *testing.T) {
	if _, err := ParsePlan([]byte(`{"terraform_version":"1.17.3","resource_changes":[]}`)); err == nil {
		t.Fatal("expected missing format_version to be rejected")
	}
}

func TestParsePlanRejectsUnsupportedFormatVersion(t *testing.T) {
	if _, err := ParsePlan([]byte(`{"format_version":"2.0","terraform_version":"1.17.3","resource_changes":[]}`)); err == nil {
		t.Fatal("expected unsupported format version to be rejected")
	}
}

func TestScanReplacesExistingSensitiveFilesWithPrivatePermissions(t *testing.T) {
	c := fakeTerraform(t)
	t.Setenv("FAKE_TF_PLAN_EXIT", "2")
	t.Setenv("FAKE_TF_SHOW_JSON", abs(t, fixtures+"plan-safe.json"))
	out := t.TempDir()
	for _, name := range []string{"latest.tfplan", "latest-plan.json", "latest-scan.json"} {
		if err := os.WriteFile(filepath.Join(out, name), []byte("old result"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Scan(t.TempDir(), out, 4); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"latest.tfplan", "latest-plan.json"} {
		info, err := os.Stat(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("%s permissions = %v, want 0600", name, got)
		}
	}
}

func TestTimeoutFromEnv(t *testing.T) {
	t.Setenv("DRIFTWATCH_TIMEOUT", "")
	if Timeout() != DefaultTimeout {
		t.Fatalf("default timeout wrong: %v", Timeout())
	}
	t.Setenv("DRIFTWATCH_TIMEOUT", "90s")
	if Timeout().Seconds() != 90 {
		t.Fatalf("env timeout not applied: %v", Timeout())
	}
	t.Setenv("DRIFTWATCH_TIMEOUT", "nonsense")
	if Timeout() != DefaultTimeout {
		t.Fatalf("bad value must fall back to default: %v", Timeout())
	}
}

func TestRunTimesOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "slow-terraform")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec sleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DRIFTWATCH_TIMEOUT", "200ms")
	_, err := Client{Bin: bin}.run(dir, "plan")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected a timeout error, got %v", err)
	}
}
