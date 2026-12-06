package history

import (
	"testing"
	"time"
)

func TestAppendAndListNewestFirst(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	for i, v := range []string{"clean", "changes_detected", "policy_denied"} {
		if _, err := Append(dir, Entry{Time: base.Add(time.Duration(i) * time.Minute), Verdict: v}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := List(dir, 2)
	if err != nil || len(got) != 2 {
		t.Fatalf("unexpected: %v %v", err, got)
	}
	if got[0].Verdict != "policy_denied" || got[1].Verdict != "changes_detected" {
		t.Fatalf("wrong order: %+v", got)
	}
}

func TestListMissingDir(t *testing.T) {
	got, err := List(t.TempDir()+"/nope", 5)
	if err != nil || got != nil {
		t.Fatalf("unexpected: %v %v", err, got)
	}
}
