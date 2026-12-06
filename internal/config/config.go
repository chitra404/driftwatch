// Package config handles the optional .driftwatch/config.json project file.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// Config holds project defaults. Command-line flags always override it.
type Config struct {
	Version      int    `json:"version"`
	TerraformDir string `json:"terraform_dir"`
	PolicyDir    string `json:"policy_dir"`
	OutputDir    string `json:"output_dir"`
	Parallelism  int    `json:"parallelism"`
}

// Default returns the built-in defaults.
func Default() Config {
	return Config{Version: 1, TerraformDir: "examples/terraform", PolicyDir: "policy",
		OutputDir: ".driftwatch", Parallelism: 10}
}

// Path returns the config file location for a project root.
func Path(root string) string {
	return filepath.Join(root, ".driftwatch", "config.json")
}

// Load reads the project config. If no file exists it returns Default and
// found=false, so every command works without running `init` first.
func Load(root string) (cfg Config, found bool, err error) {
	data, err := os.ReadFile(Path(root))
	if os.IsNotExist(err) {
		return Default(), false, nil
	}
	if err != nil {
		return Config{}, false, err
	}
	cfg = Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, false, fmt.Errorf("parse %s: %w", Path(root), err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, false, fmt.Errorf("invalid %s: %w", Path(root), err)
	}
	return cfg, true, nil
}

// ApplyEnv overrides config values from environment variables. Precedence is:
// built-in defaults < .driftwatch/config.json < environment < command-line flags.
//
//	DRIFTWATCH_TERRAFORM_DIR, DRIFTWATCH_POLICY_DIR,
//	DRIFTWATCH_OUTPUT_DIR, DRIFTWATCH_PARALLELISM
//
// The container image uses DRIFTWATCH_POLICY_DIR to find its bundled policies.
func ApplyEnv(cfg Config, getenv func(string) string) (Config, error) {
	if v := getenv("DRIFTWATCH_TERRAFORM_DIR"); v != "" {
		cfg.TerraformDir = v
	}
	if v := getenv("DRIFTWATCH_POLICY_DIR"); v != "" {
		cfg.PolicyDir = v
	}
	if v := getenv("DRIFTWATCH_OUTPUT_DIR"); v != "" {
		cfg.OutputDir = v
	}
	if v := getenv("DRIFTWATCH_PARALLELISM"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return cfg, fmt.Errorf("DRIFTWATCH_PARALLELISM must be a whole number, got %q", v)
		}
		cfg.Parallelism = n
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Validate checks the config for unusable values.
func (c Config) Validate() error {
	if c.Parallelism < 1 {
		return fmt.Errorf("parallelism must be at least 1")
	}
	if c.TerraformDir == "" || c.PolicyDir == "" || c.OutputDir == "" {
		return fmt.Errorf("terraform_dir, policy_dir and output_dir must not be empty")
	}
	return nil
}

// Save writes the config. It refuses to overwrite unless force is set.
func Save(root string, cfg Config, force bool) (string, error) {
	path := Path(root)
	if _, err := os.Stat(path); err == nil && !force {
		return path, fmt.Errorf("%s already exists; use -force to overwrite", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return path, err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return path, err
	}
	return path, os.WriteFile(path, append(data, '\n'), 0o644)
}
