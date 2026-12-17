// Package upbank implements a lightweight client for Up Bank's personal REST API (api.up.com.au/api/v1).
package upbank

import "time"

// TransactionStatus represents Up Bank's transaction lifecycle status.
type TransactionStatus string

const (
	// StatusHeld indicates a pending/authorized transaction.
	StatusHeld TransactionStatus = "HELD"
	// StatusSettled indicates a cleared/settled transaction.
	StatusSettled TransactionStatus = "SETTLED"
)

// MoneyObject represents a monetary value in Up Bank's JSON:API responses.
type MoneyObject struct {
	CurrencyCode     string `json:"currencyCode"`
	Value            string `json:"value"`
	ValueInBaseUnits int64  `json:"valueInBaseUnits"`
}

// Account represents an Up Bank transactional or saver account.
type Account struct {
	ID         string            `json:"id"`
	Attributes AccountAttributes `json:"attributes"`
}

// AccountAttributes holds the metadata of an Up Bank account.
type AccountAttributes struct {
	DisplayName   string      `json:"displayName"`
	AccountType   string      `json:"accountType"`   // TRANSACTIONAL, SAVER, HOME_LOAN
	OwnershipType string      `json:"ownershipType"` // INDIVIDUAL, JOINT
	Balance       MoneyObject `json:"balance"`
	CreatedAt     time.Time   `json:"createdAt"`
}

// Transaction represents an Up Bank transaction resource.
type Transaction struct {
	ID         string                `json:"id"`
	Attributes TransactionAttributes `json:"attributes"`
}

// TransactionAttributes holds the fields of an Up Bank transaction.
type TransactionAttributes struct {
	Status          TransactionStatus `json:"status"`
	RawText         string            `json:"rawText"`
	Description     string            `json:"description"`
	Message         string            `json:"message"`
	IsCategorizable bool              `json:"isCategorizable"`
	Amount          MoneyObject       `json:"amount"`
	SettledAt       *time.Time        `json:"settledAt"`
	CreatedAt       time.Time         `json:"createdAt"`
}

// EffectiveDate returns the transaction's YYYY-MM-DD calendar date in the timestamp's
// local timezone (using SettledAt when settled, otherwise CreatedAt).
func (t *Transaction) EffectiveDate() string {
	if t.Attributes.SettledAt != nil && !t.Attributes.SettledAt.IsZero() {
		return t.Attributes.SettledAt.Format("2006-01-02")
	}
	return t.Attributes.CreatedAt.Format("2006-01-02")
}

// Links holds JSON:API cursor pagination links.
type Links struct {
	Prev string `json:"prev"`
	Next string `json:"next"`
}

type accountsResponse struct {
	Data  []Account `json:"data"`
	Links Links     `json:"links"`
}

type transactionsResponse struct {
	Data  []Transaction `json:"data"`
	Links Links         `json:"links"`
}
