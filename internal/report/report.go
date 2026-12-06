// Package report combines scan and policy results into a verdict and renders
// JSON, HTML and Markdown reports. Reports contain resource addresses and
// actions only, never attribute values.
package report

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/chitra404/driftwatch/internal/policy"
	"github.com/chitra404/driftwatch/internal/terraform"
)

// Verdicts.
const (
	VerdictClean   = "clean"
	VerdictChanges = "changes_detected"
	VerdictDenied  = "policy_denied"
)

// Process exit codes used by `driftwatch check`.
const (
	ExitClean   = 0 // no changes, policy passed
	ExitDenied  = 1 // policy denied the plan
	ExitChanges = 2 // changes or drift detected, policy passed
	ExitError   = 3 // tooling or runtime error
)

// Report is the full, serializable result of a check.
type Report struct {
	Tool        string               `json:"tool"`
	Version     string               `json:"version"`
	GeneratedAt time.Time            `json:"generated_at"`
	Verdict     string               `json:"verdict"`
	ExitCode    int                  `json:"exit_code"`
	Scan        terraform.ScanResult `json:"scan"`
	Policy      policy.Result        `json:"policy"`
}

// Paths lists the files written by Write.
type Paths struct {
	JSON     string
	HTML     string
	Markdown string
}

// Evaluate decides the verdict. A policy denial outranks detected changes.
func Evaluate(scan terraform.ScanResult, pol policy.Result) (string, int) {
	switch {
	case pol.Status == policy.StatusFail:
		return VerdictDenied, ExitDenied
	case scan.Detected():
		return VerdictChanges, ExitChanges
	default:
		return VerdictClean, ExitClean
	}
}

// Build assembles a Report.
func Build(version string, scan terraform.ScanResult, pol policy.Result) Report {
	v, code := Evaluate(scan, pol)
	return Report{Tool: "DriftWatch", Version: version, GeneratedAt: time.Now().UTC(),
		Verdict: v, ExitCode: code, Scan: scan, Policy: pol}
}

// VerdictText returns a human-readable verdict.
func (r Report) VerdictText() string {
	switch r.Verdict {
	case VerdictDenied:
		return "POLICY DENIED - do not apply"
	case VerdictChanges:
		return "CHANGES / DRIFT DETECTED - review before acting"
	default:
		return "CLEAN - no pending changes"
	}
}

// CountLines returns "action: n" pairs in stable order.
func (r Report) CountLines() []string {
	keys := make([]string, 0, len(r.Scan.Counts))
	for k := range r.Scan.Counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, fmt.Sprintf("%s: %d", k, r.Scan.Counts[k]))
	}
	return out
}

const page = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>DriftWatch Report</title>
<style>
body{font:16px system-ui,sans-serif;max-width:1000px;margin:40px auto;padding:0 20px;color:#172033}
header{border-bottom:1px solid #ddd;padding-bottom:18px}
.pill{display:inline-block;padding:6px 12px;border-radius:20px;font-weight:600}
.clean{background:#e8f5e9;color:#1b5e20}.changes_detected{background:#fff1dc;color:#8a4b00}.policy_denied{background:#fde7e7;color:#a11}
.muted{color:#667085}table{width:100%;border-collapse:collapse;margin:12px 0 24px}
th,td{text-align:left;padding:10px;border-bottom:1px solid #eee}code{font-family:monospace}
.sev{padding:2px 8px;border-radius:10px;font-size:13px;background:#eef}.high{background:#fde7e7}.medium{background:#fff1dc}.low{background:#e8f5e9}
</style></head><body>
<header><h1>DriftWatch</h1>
<p><span class="pill {{.Verdict}}">{{.VerdictText}}</span></p>
<p class="muted">Scanned: {{.Scan.ScannedAt.Format "2006-01-02 15:04:05 MST"}} | Terraform: {{.Scan.TerraformVersion}} | DriftWatch {{.Version}}</p></header>

<h2>Drift detected outside Terraform ({{len .Scan.Drift}})</h2>
{{if .Scan.Drift}}<table><thead><tr><th>Resource</th><th>Type</th><th>Action</th><th>Severity</th></tr></thead><tbody>
{{range .Scan.Drift}}<tr><td><code>{{.Address}}</code></td><td>{{.Type}}</td><td>{{.Action}}</td><td><span class="sev {{.Severity}}">{{.Severity}}</span></td></tr>{{end}}
</tbody></table>{{else}}<p>No out-of-band changes were reported by Terraform.</p>{{end}}

<h2>Pending changes ({{len .Scan.Changes}})</h2>
{{if .Scan.Changes}}<table><thead><tr><th>Resource</th><th>Type</th><th>Action</th><th>Severity</th></tr></thead><tbody>
{{range .Scan.Changes}}<tr><td><code>{{.Address}}</code></td><td>{{.Type}}</td><td>{{.Action}}</td><td><span class="sev {{.Severity}}">{{.Severity}}</span></td></tr>{{end}}
</tbody></table>{{else}}<p>No resource changes were reported by Terraform.</p>{{end}}

<h2>Policy: {{.Policy.Status}}</h2>
{{if .Policy.Note}}<p class="muted">{{.Policy.Note}}</p>{{end}}
{{if .Policy.Failures}}<table><thead><tr><th>Denied</th></tr></thead><tbody>{{range .Policy.Failures}}<tr><td>{{.Message}}</td></tr>{{end}}</tbody></table>{{end}}
{{if .Policy.Warnings}}<table><thead><tr><th>Warnings</th></tr></thead><tbody>{{range .Policy.Warnings}}<tr><td>{{.Message}}</td></tr>{{end}}</tbody></table>{{end}}
{{if eq .Policy.Status "pass"}}<p>{{.Policy.Passed}} policy check(s) passed.</p>{{end}}

<p class="muted">DriftWatch reports proposed Terraform changes. It never applies changes. Review plans and policies before any manual apply.</p>
</body></html>`

var pageTemplate = template.Must(template.New("report").Parse(page))

func (r Report) markdown() string {
	esc := func(s string) string { return strings.ReplaceAll(s, "|", "\\|") }
	var b strings.Builder
	fmt.Fprintf(&b, "## DriftWatch: %s\n\n", r.VerdictText())
	fmt.Fprintf(&b, "Scanned %s | Terraform %s | Policy: **%s**\n\n",
		r.Scan.ScannedAt.Format("2006-01-02 15:04:05 MST"), r.Scan.TerraformVersion, r.Policy.Status)
	table := func(title string, items []terraform.ResourceChange) {
		fmt.Fprintf(&b, "### %s (%d)\n\n", title, len(items))
		if len(items) == 0 {
			b.WriteString("None.\n\n")
			return
		}
		b.WriteString("| Resource | Action | Severity |\n|---|---|---|\n")
		for _, c := range items {
			fmt.Fprintf(&b, "| `%s` | %s | %s |\n", esc(c.Address), c.Action, c.Severity)
		}
		b.WriteString("\n")
	}
	table("Drift outside Terraform", r.Scan.Drift)
	table("Pending changes", r.Scan.Changes)
	if len(r.Policy.Failures) > 0 {
		b.WriteString("### Policy denials\n\n")
		for _, f := range r.Policy.Failures {
			fmt.Fprintf(&b, "- %s\n", f.Message)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Markdown returns the Markdown rendering (used for CI job summaries).
func (r Report) Markdown() string { return r.markdown() }

// Write renders all report formats into dir.
func Write(r Report, dir string) (Paths, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return Paths{}, err
	}
	p := Paths{
		JSON:     filepath.Join(dir, "driftwatch-report.json"),
		HTML:     filepath.Join(dir, "driftwatch-report.html"),
		Markdown: filepath.Join(dir, "driftwatch-report.md"),
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return Paths{}, err
	}
	if err := os.WriteFile(p.JSON, append(data, '\n'), 0o644); err != nil {
		return Paths{}, err
	}
	f, err := os.Create(p.HTML)
	if err != nil {
		return Paths{}, err
	}
	if err := pageTemplate.Execute(f, r); err != nil {
		f.Close()
		return Paths{}, fmt.Errorf("render report: %w", err)
	}
	if err := f.Close(); err != nil {
		return Paths{}, err
	}
	if err := os.WriteFile(p.Markdown, []byte(r.markdown()), 0o644); err != nil {
		return Paths{}, err
	}
	return p, nil
}
