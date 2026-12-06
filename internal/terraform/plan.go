package terraform

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Severity levels assigned to a resource change.
const (
	SeverityHigh   = "high"
	SeverityMedium = "medium"
	SeverityLow    = "low"
	SeverityInfo   = "info"
)

// ResourceChange is a sanitized view of one resource entry in a Terraform
// plan. It deliberately carries no attribute values, so reports can never
// leak secrets that appear in plan JSON.
type ResourceChange struct {
	Address  string   `json:"address"`
	Mode     string   `json:"mode"`
	Type     string   `json:"type"`
	Name     string   `json:"name"`
	Provider string   `json:"provider"`
	Actions  []string `json:"actions"`
	Action   string   `json:"action"`
	Severity string   `json:"severity"`
}

// ScanResult is the outcome of one Terraform scan.
//
// Changes are pending changes Terraform proposes (config vs. state).
// Drift lists resources that changed OUTSIDE Terraform since the last apply
// (Terraform reports these in the plan's "resource_drift" section).
type ScanResult struct {
	ScannedAt        time.Time        `json:"scanned_at"`
	WorkingDir       string           `json:"working_dir"`
	TerraformVersion string           `json:"terraform_version"`
	HasChanges       bool             `json:"has_changes"`
	Changes          []ResourceChange `json:"changes"`
	Drift            []ResourceChange `json:"drift"`
	Counts           map[string]int   `json:"counts"`
	PlanJSONPath     string           `json:"plan_json_path"`
}

// Detected reports whether the scan found pending changes or drift.
func (s ScanResult) Detected() bool {
	return len(s.Changes) > 0 || len(s.Drift) > 0
}

// rawResource mirrors the parts of a Terraform plan JSON resource entry that
// DriftWatch needs. Note that actions live under "change", not at top level.
type rawResource struct {
	Address      string `json:"address"`
	Mode         string `json:"mode"`
	Type         string `json:"type"`
	Name         string `json:"name"`
	ProviderName string `json:"provider_name"`
	Change       struct {
		Actions []string `json:"actions"`
	} `json:"change"`
}

type rawPlan struct {
	FormatVersion    string        `json:"format_version"`
	TerraformVersion string        `json:"terraform_version"`
	ResourceChanges  []rawResource `json:"resource_changes"`
	ResourceDrift    []rawResource `json:"resource_drift"`
}

// ActionLabel collapses Terraform's action list into one readable label.
// Terraform expresses a replacement as ["delete","create"] or ["create","delete"].
func ActionLabel(actions []string) string {
	has := map[string]bool{}
	for _, a := range actions {
		has[a] = true
	}
	switch {
	case len(actions) == 0:
		return "no-op"
	case has["create"] && has["delete"]:
		return "replace"
	case len(actions) == 1:
		return actions[0]
	default:
		return strings.Join(actions, "+")
	}
}

// SeverityFor maps an action label to a severity. Destructive actions rank highest.
func SeverityFor(label string) string {
	switch label {
	case "delete", "replace":
		return SeverityHigh
	case "update":
		return SeverityMedium
	case "create":
		return SeverityLow
	default:
		return SeverityInfo
	}
}

func convert(raws []rawResource) []ResourceChange {
	out := make([]ResourceChange, 0, len(raws))
	for _, r := range raws {
		label := ActionLabel(r.Change.Actions)
		// no-op and read (data source refresh) are not changes to review.
		if label == "no-op" || label == "read" {
			continue
		}
		out = append(out, ResourceChange{
			Address:  r.Address,
			Mode:     r.Mode,
			Type:     r.Type,
			Name:     r.Name,
			Provider: r.ProviderName,
			Actions:  r.Change.Actions,
			Action:   label,
			Severity: SeverityFor(label),
		})
	}
	return out
}

// ParsePlan decodes the output of `terraform show -json <planfile>`.
func ParsePlan(data []byte) (ScanResult, error) {
	var p rawPlan
	if err := json.Unmarshal(data, &p); err != nil {
		return ScanResult{}, fmt.Errorf("decode terraform plan JSON: %w", err)
	}
	if p.FormatVersion == "" {
		return ScanResult{}, fmt.Errorf("terraform plan JSON is missing format_version")
	}
	if !strings.HasPrefix(p.FormatVersion, "1.") {
		return ScanResult{}, fmt.Errorf("unsupported Terraform plan JSON format %q (expected 1.x)", p.FormatVersion)
	}
	changes := convert(p.ResourceChanges)
	drift := convert(p.ResourceDrift)
	counts := map[string]int{}
	for _, c := range changes {
		counts[c.Action]++
	}
	return ScanResult{
		TerraformVersion: p.TerraformVersion,
		HasChanges:       len(changes) > 0,
		Changes:          changes,
		Drift:            drift,
		Counts:           counts,
	}, nil
}
