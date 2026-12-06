package report

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chitra404/driftwatch/internal/policy"
	"github.com/chitra404/driftwatch/internal/terraform"
)

func scanWith(changes ...terraform.ResourceChange) terraform.ScanResult {
	return terraform.ScanResult{ScannedAt: time.Now(), TerraformVersion: "1.17.3",
		HasChanges: len(changes) > 0, Changes: changes, Counts: map[string]int{}}
}

func TestEvaluate(t *testing.T) {
	change := terraform.ResourceChange{Address: "a.b", Action: "update", Severity: "medium"}
	pass := policy.Result{Status: policy.StatusPass}
	fail := policy.Result{Status: policy.StatusFail}
	skipped := policy.Skipped("x")

	cases := []struct {
		name string
		scan terraform.ScanResult
		pol  policy.Result
		want string
		code int
	}{
		{"clean", scanWith(), pass, VerdictClean, ExitClean},
		{"clean+skipped", scanWith(), skipped, VerdictClean, ExitClean},
		{"changes", scanWith(change), pass, VerdictChanges, ExitChanges},
		{"denied", scanWith(), fail, VerdictDenied, ExitDenied},
		{"denied outranks changes", scanWith(change), fail, VerdictDenied, ExitDenied},
		{"drift only", terraform.ScanResult{Drift: []terraform.ResourceChange{change}}, pass, VerdictChanges, ExitChanges},
	}
	for _, c := range cases {
		v, code := Evaluate(c.scan, c.pol)
		if v != c.want || code != c.code {
			t.Errorf("%s: got %s/%d, want %s/%d", c.name, v, code, c.want, c.code)
		}
	}
}

func TestWriteProducesAllFormatsAndEscapesHTML(t *testing.T) {
	evil := terraform.ResourceChange{Address: `x.<script>alert(1)</script>`, Type: "t", Action: "create", Severity: "low"}
	r := Build("test", scanWith(evil), policy.Result{Status: policy.StatusFail,
		Failures: []policy.Finding{{Message: "nope | pipe"}}})
	dir := t.TempDir()
	p, err := Write(r, dir)
	if err != nil {
		t.Fatal(err)
	}
	html, _ := os.ReadFile(p.HTML)
	if strings.Contains(string(html), "<script>alert(1)") {
		t.Fatal("HTML report must escape resource addresses")
	}
	if !strings.Contains(string(html), "POLICY DENIED") {
		t.Fatal("verdict missing from HTML")
	}
	md, _ := os.ReadFile(p.Markdown)
	if !strings.Contains(string(md), "Policy denials") {
		t.Fatal("markdown missing denials")
	}
	if _, err := os.Stat(p.JSON); err != nil {
		t.Fatal(err)
	}
}
