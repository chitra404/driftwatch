package policy

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const (
	fixtures  = "../../testdata/plans/"
	policyDir = "../../policy"
)

func TestParseIntSuccesses(t *testing.T) {
	r, err := Parse([]byte(`[{"filename":"p.json","namespace":"main","successes":4,"failures":[{"msg":"bad thing"}],"warnings":[{"msg":"careful"}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != StatusFail || r.Passed != 4 || len(r.Failures) != 1 || len(r.Warnings) != 1 {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestParseListSuccessesAndPass(t *testing.T) {
	r, err := Parse([]byte(`[{"filename":"p.json","namespace":"main","successes":[{"msg":"a"},{"msg":"b"}]}]`))
	if err != nil || r.Status != StatusPass || r.Passed != 2 {
		t.Fatalf("unexpected: %v %+v", err, r)
	}
}

func TestParseGarbage(t *testing.T) {
	if _, err := Parse([]byte("oops")); err == nil {
		t.Fatal("expected error")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.json")
	in := Skipped("because")
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil || out.Status != StatusSkipped || out.Note != "because" {
		t.Fatalf("unexpected: %v %+v", err, out)
	}
}

func TestEvaluateMissingConftest(t *testing.T) {
	t.Setenv("DRIFTWATCH_CONFTEST_BIN", "no-such-conftest-xyz")
	if _, err := Evaluate(fixtures+"plan-safe.json", policyDir); err == nil {
		t.Fatal("expected error when conftest is missing")
	}
}

// These run against the REAL conftest when it is installed (as in CI).
func TestEvaluateWithRealConftest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	if _, err := exec.LookPath("conftest"); err != nil {
		t.Skip("conftest not installed")
	}
	cases := map[string]string{
		"plan-clean.json":       StatusPass,
		"plan-safe.json":        StatusPass,
		"plan-drift.json":       StatusPass,
		"plan-delete.json":      StatusFail,
		"plan-replace.json":     StatusFail,
		"plan-path-escape.json": StatusFail,
	}
	for file, want := range cases {
		res, err := Evaluate(fixtures+file, policyDir)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if res.Status != want {
			t.Errorf("%s: status %s, want %s (%+v)", file, res.Status, want, res.Failures)
		}
	}
}

func TestEvaluateBadPolicyDir(t *testing.T) {
	if _, err := os.Stat(fixtures); err != nil {
		t.Skip()
	}
	t.Setenv("DRIFTWATCH_CONFTEST_BIN", "sh") // exists, so we reach the dir check
	if _, err := Evaluate(fixtures+"plan-safe.json", "/no/such/dir"); err == nil {
		t.Fatal("expected error")
	}
}
