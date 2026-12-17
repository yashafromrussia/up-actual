package upbank

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is Up Bank's production API v1 endpoint.
	DefaultBaseURL  = "https://api.up.com.au/api/v1"
	defaultPageSize = "100"
	defaultTimeout  = 30 * time.Second
)

// ErrUnauthorized is returned when Up Bank rejects the Personal Access Token.
var ErrUnauthorized = errors.New("up bank API unauthorized: check UP_API_TOKEN")

// Client is an HTTP client for Up Bank's personal REST API.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// NewClient creates a new Up Bank API client using a Personal Access Token.
func NewClient(token string, baseURL string, httpClient *http.Client) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      token,
		httpClient: httpClient,
	}
}

// Ping verifies that the Personal Access Token is valid via GET /util/ping.
func (c *Client) Ping(ctx context.Context) error {
	return c.getJSON(ctx, c.baseURL+"/util/ping", nil)
}

// Accounts lists all Up Bank accounts across all pages.
func (c *Client) Accounts(ctx context.Context) ([]Account, error) {
	nextURL := fmt.Sprintf("%s/accounts?page[size]=%s", c.baseURL, defaultPageSize)
	var all []Account
	for nextURL != "" {
		var resp accountsResponse
		if err := c.getJSON(ctx, nextURL, &resp); err != nil {
			return nil, fmt.Errorf("fetch up accounts: %w", err)
		}
		all = append(all, resp.Data...)
		nextURL = resp.Links.Next
	}
	return all, nil
}

// Transactions fetches all transactions for an Up Bank account since the optional
// timestamp (inclusive), following cursor pagination until complete.
func (c *Client) Transactions(ctx context.Context, accountID string, since time.Time) ([]Transaction, error) {
	params := url.Values{}
	params.Set("page[size]", defaultPageSize)
	if !since.IsZero() {
		params.Set("filter[since]", since.UTC().Format(time.RFC3339))
	}
	nextURL := fmt.Sprintf("%s/accounts/%s/transactions?%s", c.baseURL, url.PathEscape(accountID), params.Encode())

	var all []Transaction
	for nextURL != "" {
		var resp transactionsResponse
		if err := c.getJSON(ctx, nextURL, &resp); err != nil {
			return nil, fmt.Errorf("fetch up transactions for account %s: %w", accountID, err)
		}
		all = append(all, resp.Data...)
		nextURL = resp.Links.Next
	}
	return all, nil
}

func (c *Client) getJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response from %s: %w", endpoint, err)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w: HTTP %d", ErrUnauthorized, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("up bank API %s returned HTTP %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("decode up bank response from %s: %w", endpoint, err)
		}
	}
	return nil
}
