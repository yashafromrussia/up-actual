// Command up-actual syncs transactions from Up Bank into a self-hosted Actual Budget server.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/yashafromrussia/actual-go"

	"github.com/yashafromrussia/up-actual/internal/config"
	"github.com/yashafromrussia/up-actual/internal/syncer"
	"github.com/yashafromrussia/up-actual/internal/upbank"
)

func main() {
	listAccounts := flag.Bool("list-accounts", false, "list Up Bank and Actual Budget accounts to help configure ACCOUNT_MAPPING")
	dryRun := flag.Bool("dry-run", false, "fetch and map transactions without committing to Actual Budget")
	flag.Parse()

	if err := run(*listAccounts, *dryRun); err != nil {
		slog.Error("up-actual failed", "error", err)
		os.Exit(1)
	}
}

func run(listAccounts, dryRunFlag bool) error {
	cfg, err := config.LoadFromEnv(!listAccounts)
	if err != nil {
		return err
	}
	if dryRunFlag {
		cfg.DryRun = true
	}

	logger := newLogger(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	upClient := upbank.NewClient(cfg.UpAPIToken, cfg.UpBaseURL, nil)
	if err := upClient.Ping(ctx); err != nil {
		return fmt.Errorf("verify Up Bank token: %w", err)
	}

	actualOpts := []actual.Option{
		actual.WithLogger(logger),
	}
	if cfg.ActualToken != "" {
		actualOpts = append(actualOpts, actual.WithToken(cfg.ActualToken))
	} else {
		actualOpts = append(actualOpts, actual.WithPassword(cfg.ActualPassword))
	}
	if cfg.ActualEncryptionPassword != "" {
		actualOpts = append(actualOpts, actual.WithEncryptionPassword(cfg.ActualEncryptionPassword))
	}
	if cfg.ActualDataDir != "" {
		actualOpts = append(actualOpts, actual.WithDataDir(cfg.ActualDataDir))
	}

	actualClient := actual.New(cfg.ActualServerURL, actualOpts...)
	defer func() { _ = actualClient.Close() }()

	if err := actualClient.Open(ctx, cfg.ActualSyncID); err != nil {
		return fmt.Errorf("open Actual budget: %w", err)
	}

	if listAccounts {
		return printAccounts(ctx, upClient, actualClient)
	}

	s := syncer.New(upClient, actualClient, logger)
	summary, err := s.Run(ctx, syncer.Options{
		AccountMapping:     cfg.AccountMapping,
		SyncAllAccounts:    cfg.SyncAllAccounts,
		AutoCreateAccounts: cfg.AutoCreateAccounts,
		LookbackDays:       cfg.LookbackDays,
		IncludeHeld:        cfg.IncludeHeld,
		DryRun:             cfg.DryRun,
	})
	if err != nil {
		return err
	}

	logger.Info("sync complete",
		"accounts", len(summary.Accounts),
		"createdAccounts", summary.CreatedAccounts,
		"added", summary.TotalAdded,
		"updated", summary.TotalUpdated,
		"skipped", summary.TotalSkipped,
		"dryRun", cfg.DryRun,
	)
	return nil
}

func printAccounts(ctx context.Context, up *upbank.Client, act *actual.Client) error {
	upAccts, err := up.Accounts(ctx)
	if err != nil {
		return err
	}
	actAccts, err := act.Accounts(ctx)
	if err != nil {
		return err
	}

	fmt.Println("=== Up Bank Accounts ===")
	for _, a := range upAccts {
		fmt.Printf("  %-28s  id=%s  type=%s\n", a.Attributes.DisplayName, a.ID, a.Attributes.AccountType)
	}
	fmt.Println("\n=== Actual Budget Accounts ===")
	for _, a := range actAccts {
		fmt.Printf("  %-28s  id=%s  offBudget=%v  closed=%v\n", a.Name, a.ID, a.OffBudget, a.Closed)
	}
	fmt.Println("\nExample ACCOUNT_MAPPING JSON:")
	fmt.Println(`  {"<Up Display Name or ID>": "<Actual Account Name or ID>"}`)
	return nil
}

func newLogger(levelStr string) *slog.Logger {
	level := slog.LevelInfo
	switch strings.ToLower(levelStr) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}
