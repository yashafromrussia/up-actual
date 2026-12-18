// Package config loads and validates environment configuration for up-actual.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	defaultLookbackDays = 14
)

// Config holds runtime settings for syncing Up Bank to Actual Budget.
type Config struct {
	UpAPIToken   string
	UpBaseURL    string
	LookbackDays int
	IncludeHeld  bool

	ActualServerURL          string
	ActualPassword           string
	ActualToken              string
	ActualSyncID             string
	ActualEncryptionPassword string
	ActualDataDir            string

	// AccountMapping maps an Up Bank account ID or Display Name to an Actual Budget
	// account ID or Name.
	AccountMapping map[string]string
	// SyncAllAccounts syncs every active Up Bank account, using AccountMapping as
	// overrides and matching unmapped Up accounts by Display Name.
	SyncAllAccounts bool
	// AutoCreateAccounts creates missing target accounts in Actual Budget on the fly
	// (never deletes or closes existing accounts).
	AutoCreateAccounts bool

	DryRun   bool
	LogLevel string
}

// LoadFromEnv loads configuration from environment variables.
// If requireMapping is false (e.g. for --list-accounts), ACCOUNT_MAPPING is optional.
func LoadFromEnv(requireMapping bool) (*Config, error) {
	cfg := &Config{
		UpAPIToken:               strings.TrimSpace(os.Getenv("UP_API_TOKEN")),
		UpBaseURL:                strings.TrimSpace(os.Getenv("UP_API_BASE_URL")),
		LookbackDays:             defaultLookbackDays,
		IncludeHeld:              true,
		ActualServerURL:          strings.TrimSpace(os.Getenv("ACTUAL_SERVER_URL")),
		ActualPassword:           os.Getenv("ACTUAL_PASSWORD"),
		ActualToken:              strings.TrimSpace(os.Getenv("ACTUAL_TOKEN")),
		ActualSyncID:             strings.TrimSpace(os.Getenv("ACTUAL_SYNC_ID")),
		ActualEncryptionPassword: os.Getenv("ACTUAL_ENCRYPTION_PASSWORD"),
		ActualDataDir:            strings.TrimSpace(os.Getenv("ACTUAL_DATA_DIR")),
		LogLevel:                 strings.TrimSpace(os.Getenv("LOG_LEVEL")),
	}

	if v := strings.TrimSpace(os.Getenv("UP_LOOKBACK_DAYS")); v != "" {
		days, err := strconv.Atoi(v)
		if err != nil || days < 0 {
			return nil, fmt.Errorf("invalid UP_LOOKBACK_DAYS %q: must be a non-negative integer", v)
		}
		cfg.LookbackDays = days
	}

	if v := strings.TrimSpace(os.Getenv("UP_INCLUDE_HELD")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("invalid UP_INCLUDE_HELD %q: %w", v, err)
		}
		cfg.IncludeHeld = b
	}

	if v := strings.TrimSpace(os.Getenv("DRY_RUN")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("invalid DRY_RUN %q: %w", v, err)
		}
		cfg.DryRun = b
	}

	if v := strings.TrimSpace(os.Getenv("SYNC_ALL_ACCOUNTS")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("invalid SYNC_ALL_ACCOUNTS %q: %w", v, err)
		}
		cfg.SyncAllAccounts = b
	}

	if v := strings.TrimSpace(os.Getenv("AUTO_CREATE_ACCOUNTS")); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("invalid AUTO_CREATE_ACCOUNTS %q: %w", v, err)
		}
		cfg.AutoCreateAccounts = b
	}

	mapping, err := loadAccountMapping(
		strings.TrimSpace(os.Getenv("ACCOUNT_MAPPING")),
		strings.TrimSpace(os.Getenv("ACCOUNT_MAPPING_FILE")),
	)
	if err != nil {
		return nil, err
	}
	cfg.AccountMapping = mapping

	if err := cfg.Validate(requireMapping); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate verifies required fields are present.
func (c *Config) Validate(requireMapping bool) error {
	if c.UpAPIToken == "" {
		return errors.New("UP_API_TOKEN is required")
	}
	if c.ActualServerURL == "" {
		return errors.New("ACTUAL_SERVER_URL is required")
	}
	if c.ActualPassword == "" && c.ActualToken == "" {
		return errors.New("either ACTUAL_PASSWORD or ACTUAL_TOKEN is required")
	}
	if c.ActualSyncID == "" {
		return errors.New("ACTUAL_SYNC_ID is required")
	}
	if requireMapping && !c.SyncAllAccounts && len(c.AccountMapping) == 0 {
		return errors.New("ACCOUNT_MAPPING, ACCOUNT_MAPPING_FILE, or SYNC_ALL_ACCOUNTS=true is required (run with --list-accounts to inspect available accounts)")
	}
	return nil
}

func loadAccountMapping(rawJSON, filePath string) (map[string]string, error) {
	var data []byte
	switch {
	case filePath != "":
		b, err := os.ReadFile(filePath) //nolint:gosec // user-configured ACCOUNT_MAPPING_FILE path
		if err != nil {
			return nil, fmt.Errorf("read ACCOUNT_MAPPING_FILE %q: %w", filePath, err)
		}
		data = b
	case rawJSON != "":
		data = []byte(rawJSON)
	default:
		return nil, nil
	}

	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse account mapping JSON: %w", err)
	}
	cleaned := make(map[string]string, len(m))
	for k, v := range m {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			cleaned[k] = v
		}
	}
	return cleaned, nil
}
