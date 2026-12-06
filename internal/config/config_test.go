package config

import (
	"os"
	"testing"
)

func TestLoadMissingReturnsDefault(t *testing.T) {
	cfg, found, err := Load(t.TempDir())
	if err != nil || found || cfg != Default() {
		t.Fatalf("unexpected: %v %v %+v", err, found, cfg)
	}
}

func TestSaveRefusesOverwriteUnlessForced(t *testing.T) {
	root := t.TempDir()
	if _, err := Save(root, Default(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(root, Default(), false); err == nil {
		t.Fatal("expected refusal to overwrite")
	}
	if _, err := Save(root, Default(), true); err != nil {
		t.Fatal(err)
	}
}

func TestLoadAppliesOverridesAndValidates(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(root+"/.driftwatch", 0o755)
	_ = os.WriteFile(Path(root), []byte(`{"terraform_dir":"infra"}`), 0o644)
	cfg, found, err := Load(root)
	if err != nil || !found || cfg.TerraformDir != "infra" || cfg.PolicyDir != "policy" {
		t.Fatalf("unexpected: %v %v %+v", err, found, cfg)
	}
	_ = os.WriteFile(Path(root), []byte(`{"parallelism":0}`), 0o644)
	if _, _, err := Load(root); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestApplyEnv(t *testing.T) {
	env := map[string]string{
		"DRIFTWATCH_POLICY_DIR":  "/opt/driftwatch/policy",
		"DRIFTWATCH_PARALLELISM": "4",
	}
	cfg, err := ApplyEnv(Default(), func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PolicyDir != "/opt/driftwatch/policy" || cfg.Parallelism != 4 {
		t.Fatalf("env not applied: %+v", cfg)
	}
	if cfg.TerraformDir != Default().TerraformDir {
		t.Fatalf("unset variables must keep defaults: %+v", cfg)
	}
}

func TestApplyEnvRejectsBadValues(t *testing.T) {
	for _, v := range []string{"abc", "0", "-3"} {
		_, err := ApplyEnv(Default(), func(k string) string {
			if k == "DRIFTWATCH_PARALLELISM" {
				return v
			}
			return ""
		})
		if err == nil {
			t.Fatalf("parallelism %q should be rejected", v)
		}
	}
}
