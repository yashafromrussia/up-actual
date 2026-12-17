package upbank

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAccountsAndPaginatedTransactions(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer up:yeah:test-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/util/ping":
			_, _ = w.Write([]byte(`{"meta":{"id":"123","statusEmoji":"⚡"}}`))
		case "/accounts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{
						"id": "up-acct-1",
						"attributes": map[string]any{
							"displayName": "Spending",
							"accountType": "TRANSACTIONAL",
							"balance":     map[string]any{"currencyCode": "AUD", "value": "100.00", "valueInBaseUnits": 10000},
						},
					},
				},
				"links": map[string]any{"prev": nil, "next": nil},
			})
		case "/accounts/up-acct-1/transactions":
			cursor := r.URL.Query().Get("page[after]")
			if cursor == "" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": []map[string]any{
						{
							"id": "tx-1",
							"attributes": map[string]any{
								"status":      "SETTLED",
								"description": "Local Cafe",
								"message":     "Morning coffee",
								"amount":      map[string]any{"currencyCode": "AUD", "value": "-5.50", "valueInBaseUnits": -550},
								"settledAt":   "2026-12-18T08:30:00+11:00",
								"createdAt":   "2026-12-18T08:15:00+11:00",
							},
						},
					},
					"links": map[string]any{
						"next": srv.URL + "/accounts/up-acct-1/transactions?page[after]=page2",
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{
						"id": "tx-2",
						"attributes": map[string]any{
							"status":      "HELD",
							"description": "Woolworths",
							"amount":      map[string]any{"currencyCode": "AUD", "value": "-42.10", "valueInBaseUnits": -4210},
							"settledAt":   nil,
							"createdAt":   "2026-12-18T09:00:00+11:00",
						},
					},
				},
				"links": map[string]any{"next": nil},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	client := NewClient("up:yeah:test-token", srv.URL, srv.Client())

	if err := client.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	accts, err := client.Accounts(ctx)
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}
	if len(accts) != 1 || accts[0].Attributes.DisplayName != "Spending" {
		t.Fatalf("unexpected accounts: %+v", accts)
	}

	txns, err := client.Transactions(ctx, "up-acct-1", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Transactions: %v", err)
	}
	if len(txns) != 2 {
		t.Fatalf("expected 2 paginated transactions, got %d", len(txns))
	}
	if txns[0].ID != "tx-1" || txns[0].Attributes.Amount.ValueInBaseUnits != -550 || txns[0].EffectiveDate() != "2026-12-18" {
		t.Fatalf("unexpected tx 0: %+v", txns[0])
	}
	if txns[1].ID != "tx-2" || txns[1].Attributes.Status != StatusHeld || txns[1].EffectiveDate() != "2026-12-18" {
		t.Fatalf("unexpected tx 1: %+v", txns[1])
	}

	// Verify unauthorized error handling
	badClient := NewClient("bad-token", srv.URL, srv.Client())
	if err := badClient.Ping(ctx); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
}
