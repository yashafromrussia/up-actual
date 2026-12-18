// Package syncer orchestrates syncing transactions from Up Bank into Actual Budget.
package syncer

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/yashafromrussia/actual-go"

	"github.com/yashafromrussia/up-actual/internal/upbank"
)

// UpClient is the subset of upbank.Client used by Syncer.
type UpClient interface {
	Accounts(ctx context.Context) ([]upbank.Account, error)
	Transactions(ctx context.Context, accountID string, since time.Time) ([]upbank.Transaction, error)
}

// ActualClient is the subset of actual.Client used by Syncer.
type ActualClient interface {
	Accounts(ctx context.Context) ([]actual.Account, error)
	CreateAccount(ctx context.Context, name string, offBudget bool) (*actual.Account, error)
	ImportTransactions(ctx context.Context, accountIDOrName string, inputs []actual.TransactionInput, opts *actual.ImportOptions) (*actual.ImportResult, error)
	Commit(ctx context.Context) error
}

// Options configures a sync run.
type Options struct {
	// AccountMapping maps Up account ID or Display Name -> Actual account ID or Name.
	AccountMapping map[string]string
	// SyncAllAccounts syncs every active Up Bank account, using AccountMapping as
	// overrides and matching unmapped Up accounts by Display Name.
	SyncAllAccounts bool
	// AutoCreateAccounts creates missing target accounts in Actual Budget on the fly
	// (never deletes or closes existing accounts).
	AutoCreateAccounts bool
	// LookbackDays controls how many days of Up history to fetch (0 fetches all history).
	LookbackDays int
	// IncludeHeld imports HELD transactions as uncleared (Cleared: false) and flips
	// them to Cleared: true once SETTLED.
	IncludeHeld bool
	// DryRun fetches and maps transactions without committing changes to Actual.
	DryRun bool
	// Now optionally overrides time.Now() for deterministic tests.
	Now func() time.Time
}

// AccountSummary captures per-account sync statistics.
type AccountSummary struct {
	UpAccountName    string
	UpAccountID      string
	ActualAccountRef string
	Fetched          int
	Added            int
	Updated          int
	Skipped          int
}

// Summary aggregates results across all mapped accounts.
type Summary struct {
	Accounts        []AccountSummary
	CreatedAccounts int
	TotalAdded      int
	TotalUpdated    int
	TotalSkipped    int
}

// Syncer coordinates fetching transactions from Up Bank and importing them into Actual Budget.
type Syncer struct {
	up     UpClient
	actual ActualClient
	logger *slog.Logger
}

// New creates a new Syncer.
func New(up UpClient, act ActualClient, logger *slog.Logger) *Syncer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Syncer{
		up:     up,
		actual: act,
		logger: logger,
	}
}

// Run executes a full sync across all configured account mappings.
func (s *Syncer) Run(ctx context.Context, opts Options) (*Summary, error) {
	upAccounts, err := s.up.Accounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list Up Bank accounts: %w", err)
	}

	byID := make(map[string]upbank.Account, len(upAccounts))
	byName := make(map[string]upbank.Account, len(upAccounts))
	for _, a := range upAccounts {
		byID[a.ID] = a
		byName[strings.ToLower(strings.TrimSpace(a.Attributes.DisplayName))] = a
	}

	actualAccounts, err := s.actual.Accounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list Actual Budget accounts: %w", err)
	}
	actualByID := make(map[string]actual.Account, len(actualAccounts))
	actualByName := make(map[string]actual.Account, len(actualAccounts))
	for _, a := range actualAccounts {
		actualByID[a.ID] = a
		actualByName[strings.ToLower(strings.TrimSpace(a.Name))] = a
	}

	type syncTarget struct {
		upAcct    upbank.Account
		actualRef string
	}
	var targets []syncTarget
	seenUpIDs := make(map[string]bool)

	for upRef, actualRef := range opts.AccountMapping {
		upAcct, ok := byID[upRef]
		if !ok {
			upAcct, ok = byName[strings.ToLower(strings.TrimSpace(upRef))]
		}
		if !ok {
			return nil, fmt.Errorf("mapped Up Bank account %q not found (run --list-accounts to see valid IDs and names)", upRef)
		}
		targets = append(targets, syncTarget{upAcct: upAcct, actualRef: actualRef})
		seenUpIDs[upAcct.ID] = true
	}

	if opts.SyncAllAccounts {
		for _, upAcct := range upAccounts {
			if seenUpIDs[upAcct.ID] {
				continue
			}
			targets = append(targets, syncTarget{
				upAcct:    upAcct,
				actualRef: strings.TrimSpace(upAcct.Attributes.DisplayName),
			})
		}
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	var since time.Time
	if opts.LookbackDays > 0 {
		since = nowFn().UTC().AddDate(0, 0, -opts.LookbackDays)
	}

	summary := &Summary{}
	importOpts := actual.DefaultImportOptions()

	for _, target := range targets {
		upAcct := target.upAcct
		actualRef := target.actualRef

		// Ensure target Actual account exists (auto-creating if enabled).
		if _, existsID := actualByID[actualRef]; !existsID {
			if existing, existsName := actualByName[strings.ToLower(strings.TrimSpace(actualRef))]; existsName {
				actualRef = existing.ID
			} else if opts.AutoCreateAccounts {
				if opts.DryRun {
					s.logger.Info("dry-run: would create missing Actual account",
						"upAccount", upAcct.Attributes.DisplayName,
						"actualAccount", actualRef,
					)
				} else {
					created, err := s.actual.CreateAccount(ctx, actualRef, false)
					if err != nil {
						return nil, fmt.Errorf("auto-create Actual account %q: %w", actualRef, err)
					}
					actualByID[created.ID] = *created
					actualByName[strings.ToLower(strings.TrimSpace(created.Name))] = *created
					actualRef = created.ID
					summary.CreatedAccounts++
					s.logger.Info("auto-created missing Actual account",
						"upAccount", upAcct.Attributes.DisplayName,
						"actualAccount", created.Name,
						"actualAccountId", created.ID,
					)
				}
			}
		}

		txns, err := s.up.Transactions(ctx, upAcct.ID, since)
		if err != nil {
			return nil, fmt.Errorf("fetch transactions for Up account %q (%s): %w", upAcct.Attributes.DisplayName, upAcct.ID, err)
		}

		inputs := convertTransactions(txns, opts.IncludeHeld)
		s.logger.Info("fetched Up Bank transactions",
			"upAccount", upAcct.Attributes.DisplayName,
			"actualAccount", target.actualRef,
			"fetched", len(txns),
			"eligible", len(inputs),
		)

		if opts.DryRun {
			summary.Accounts = append(summary.Accounts, AccountSummary{
				UpAccountName:    upAcct.Attributes.DisplayName,
				UpAccountID:      upAcct.ID,
				ActualAccountRef: target.actualRef,
				Fetched:          len(inputs),
			})
			continue
		}

		res, err := s.actual.ImportTransactions(ctx, actualRef, inputs, importOpts)
		if err != nil {
			return nil, fmt.Errorf("import into Actual account %q: %w", target.actualRef, err)
		}

		acctSummary := AccountSummary{
			UpAccountName:    upAcct.Attributes.DisplayName,
			UpAccountID:      upAcct.ID,
			ActualAccountRef: target.actualRef,
			Fetched:          len(inputs),
			Added:            len(res.Added),
			Updated:          len(res.Updated),
			Skipped:          res.Skipped,
		}
		summary.Accounts = append(summary.Accounts, acctSummary)
		summary.TotalAdded += acctSummary.Added
		summary.TotalUpdated += acctSummary.Updated
		summary.TotalSkipped += acctSummary.Skipped

		s.logger.Info("imported account transactions",
			"upAccount", upAcct.Attributes.DisplayName,
			"actualAccount", target.actualRef,
			"added", acctSummary.Added,
			"updated", acctSummary.Updated,
			"skipped", acctSummary.Skipped,
		)
	}

	if !opts.DryRun && (summary.CreatedAccounts > 0 || summary.TotalAdded > 0 || summary.TotalUpdated > 0) {
		if err := s.actual.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit to Actual Budget server: %w", err)
		}
		s.logger.Info("committed changes to Actual Budget",
			"createdAccounts", summary.CreatedAccounts,
			"added", summary.TotalAdded,
			"updated", summary.TotalUpdated,
			"skipped", summary.TotalSkipped,
		)
	} else if !opts.DryRun {
		s.logger.Info("no new or updated transactions to commit", "skipped", summary.TotalSkipped)
	}

	return summary, nil
}

func convertTransactions(txns []upbank.Transaction, includeHeld bool) []actual.TransactionInput {
	inputs := make([]actual.TransactionInput, 0, len(txns))
	// Up returns newest-first; import oldest-first for clean chronological ordering.
	for i := len(txns) - 1; i >= 0; i-- {
		tx := txns[i]
		if !includeHeld && tx.Attributes.Status != upbank.StatusSettled {
			continue
		}
		payee := strings.TrimSpace(tx.Attributes.Description)
		if payee == "" {
			payee = strings.TrimSpace(tx.Attributes.RawText)
		}
		inputs = append(inputs, actual.TransactionInput{
			Date:          tx.EffectiveDate(),
			Amount:        tx.Attributes.Amount.ValueInBaseUnits,
			ImportedPayee: payee,
			Notes:         strings.TrimSpace(tx.Attributes.Message),
			ImportedID:    tx.ID,
			Cleared:       tx.Attributes.Status == upbank.StatusSettled,
		})
	}
	return inputs
}
