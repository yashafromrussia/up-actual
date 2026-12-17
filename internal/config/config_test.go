package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromEnvAndMappingFile(t *testing.T) {
	dir := t.TempDir()
	mappingPath := filepath.Join(dir, "accounts.json")
	if err := os.WriteFile(mappingPath, []byte(`{"Spending":"Everyday","up-uuid-2":"Savings"}`), 0o600); err != nil {
		t.Fatalf("write mapping file: %v", err)
	}

	t.Setenv("UP_API_TOKEN", "up:yeah:tok")
	t.Setenv("ACTUAL_SERVER_URL", "http://actual:5006")
	t.Setenv("ACTUAL_PASSWORD", "pw")
	t.Setenv("ACTUAL_SYNC_ID", "sync-123")
	t.Setenv("ACCOUNT_MAPPING_FILE", mappingPath)
	t.Setenv("UP_LOOKBACK_DAYS", "30")
	t.Setenv("UP_INCLUDE_HELD", "true")

	cfg, err := LoadFromEnv(true)
	if err != nil {
		t.Fatalf("LoadFromEnv: %v", err)
	}
	if cfg.LookbackDays != 30 || !cfg.IncludeHeld {
		t.Fatalf("unexpected lookback/held: %+v", cfg)
	}
	if cfg.AccountMapping["Spending"] != "Everyday" || cfg.AccountMapping["up-uuid-2"] != "Savings" {
		t.Fatalf("unexpected account mapping: %+v", cfg.AccountMapping)
	}
}
