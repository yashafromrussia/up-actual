package syncer

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/yashafromrussia/actual-go"

	"github.com/yashafromrussia/up-actual/internal/upbank"
)

type fakeUp struct {
	accounts []upbank.Account
	txns     map[string][]upbank.Transaction
}

func (f *fakeUp) Accounts(_ context.Context) ([]upbank.Account, error) {
	return f.accounts, nil
}

func (f *fakeUp) Transactions(_ context.Context, accountID string, _ time.Time) ([]upbank.Transaction, error) {
	return f.txns[accountID], nil
}

type fakeActual struct {
	accounts  []actual.Account
	created   []string
	imported  map[string][]actual.TransactionInput
	committed bool
}

func (f *fakeActual) Accounts(_ context.Context) ([]actual.Account, error) {
	return f.accounts, nil
}

func (f *fakeActual) CreateAccount(_ context.Context, name string, offBudget bool) (*actual.Account, error) {
	a := actual.Account{ID: "created-" + name, Name: name, OffBudget: offBudget}
	f.accounts = append(f.accounts, a)
	f.created = append(f.created, name)
	return &a, nil
}

func (f *fakeActual) ImportTransactions(_ context.Context, accountRef string, inputs []actual.TransactionInput, _ *actual.ImportOptions) (*actual.ImportResult, error) {
	if f.imported == nil {
		f.imported = map[string][]actual.TransactionInput{}
	}
	f.imported[accountRef] = append(f.imported[accountRef], inputs...)
	added := make([]*actual.Transaction, len(inputs))
	for i, in := range inputs {
		added[i] = &actual.Transaction{ID: in.ImportedID, Amount: in.Amount, Cleared: in.Cleared}
	}
	return &actual.ImportResult{Added: added}, nil
}

func (f *fakeActual) Commit(_ context.Context) error {
	f.committed = true
	return nil
}

func TestSyncerMapsAccountsAndHandlesHeldAndSettled(t *testing.T) {
	settledTime := time.Date(2026, 12, 18, 8, 30, 0, 0, time.FixedZone("AEDT", 11*3600))
	createdHeld := time.Date(2026, 12, 18, 9, 0, 0, 0, time.FixedZone("AEDT", 11*3600))

	up := &fakeUp{
		accounts: []upbank.Account{
			{ID: "up-1", Attributes: upbank.AccountAttributes{DisplayName: "Spending"}},
			{ID: "up-2", Attributes: upbank.AccountAttributes{DisplayName: "Emergency"}},
		},
		txns: map[string][]upbank.Transaction{
			"up-1": {
				{
					ID: "tx-held",
					Attributes: upbank.TransactionAttributes{
						Status:      upbank.StatusHeld,
						Description: "Woolworths",
						Amount:      upbank.MoneyObject{ValueInBaseUnits: -4200},
						CreatedAt:   createdHeld,
					},
				},
				{
					ID: "tx-settled",
					Attributes: upbank.TransactionAttributes{
						Status:      upbank.StatusSettled,
						Description: "Local Cafe",
						Message:     "Flat white",
						Amount:      upbank.MoneyObject{ValueInBaseUnits: -550},
						SettledAt:   &settledTime,
						CreatedAt:   settledTime,
					},
				},
			},
		},
	}
	act := &fakeActual{}

	s := New(up, act, slog.New(slog.NewTextHandler(io.Discard, nil)))
	summary, err := s.Run(context.Background(), Options{
		AccountMapping: map[string]string{
			"Spending": "Actual Everyday",
		},
		LookbackDays: 14,
		IncludeHeld:  true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !act.committed {
		t.Fatal("expected Commit to be called")
	}
	if summary.TotalAdded != 2 {
		t.Fatalf("expected 2 added, got %d", summary.TotalAdded)
	}

	got := act.imported["Actual Everyday"]
	if len(got) != 2 {
		t.Fatalf("expected 2 inputs for Actual Everyday, got %d", len(got))
	}
	// Oldest first: tx-settled (cleared=true), then tx-held (cleared=false)
	if got[0].ImportedID != "tx-settled" || !got[0].Cleared || got[0].Amount != -550 || got[0].Notes != "Flat white" {
		t.Fatalf("unexpected first input: %+v", got[0])
	}
	if got[1].ImportedID != "tx-held" || got[1].Cleared || got[1].Amount != -4200 {
		t.Fatalf("unexpected second input: %+v", got[1])
	}
}

func TestSyncerSyncAllAndAutoCreateAccounts(t *testing.T) {
	now := time.Date(2026, 12, 18, 8, 30, 0, 0, time.UTC)
	up := &fakeUp{
		accounts: []upbank.Account{
			{ID: "up-1", Attributes: upbank.AccountAttributes{DisplayName: "Spending"}},
			{ID: "up-2", Attributes: upbank.AccountAttributes{DisplayName: "First Aid"}},
		},
		txns: map[string][]upbank.Transaction{
			"up-1": {{ID: "tx-1", Attributes: upbank.TransactionAttributes{Status: upbank.StatusSettled, Description: "Cafe", Amount: upbank.MoneyObject{ValueInBaseUnits: -500}, CreatedAt: now}}},
			"up-2": {{ID: "tx-2", Attributes: upbank.TransactionAttributes{Status: upbank.StatusSettled, Description: "Transfer", Amount: upbank.MoneyObject{ValueInBaseUnits: 10000}, CreatedAt: now}}},
		},
	}
	act := &fakeActual{
		accounts: []actual.Account{
			{ID: "actual-personal", Name: "Up Personal"},
		},
	}

	s := New(up, act, slog.New(slog.NewTextHandler(io.Discard, nil)))
	summary, err := s.Run(context.Background(), Options{
		AccountMapping:     map[string]string{"Spending": "actual-personal"},
		SyncAllAccounts:    true,
		AutoCreateAccounts: true,
		IncludeHeld:        true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if summary.CreatedAccounts != 1 || len(act.created) != 1 || act.created[0] != "First Aid" {
		t.Fatalf("expected 'First Aid' to be auto-created, got %+v (created=%v)", summary, act.created)
	}
	if len(act.imported["actual-personal"]) != 1 || len(act.imported["created-First Aid"]) != 1 {
		t.Fatalf("unexpected imported map: %+v", act.imported)
	}
}
