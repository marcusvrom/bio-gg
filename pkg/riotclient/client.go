// Package riotclient provides a rate-limited HTTP client for the Riot Games
// API and a worker pool that fetches account data concurrently.
//
// Rate limiting rationale:
//   - Development keys: 20 req/s, 100 req/2 min
//   - We use a token bucket at 15 req/s (burst 5) to stay comfortably under
//     the per-second limit and absorb short bursts of concurrent worker calls.
//   - Production keys have higher limits; adjust rate.NewLimiter accordingly.
//
// Endpoint used:
//
//	GET https://americas.api.riotgames.com/riot/account/v1/accounts/by-riot-id/{gameName}/{tagLine}
//	→ available with any Riot API key, works across all regions.
package riotclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/time/rate"
)

// Sentinel errors allow callers to use errors.Is for typed error handling
// without importing a third-party errors package.
var (
	// ErrNotFound is returned when the Riot ID does not exist.
	ErrNotFound = errors.New("riotclient: account not found")

	// ErrRateLimited is returned when the Riot API responds with 429.
	// This happens when the local token bucket allows a burst that still
	// exceeds Riot's server-side rate limit (e.g. after a restart with
	// stale quota on the Riot side).
	ErrRateLimited = errors.New("riotclient: rate limited by Riot API")
)

// Account is the cross-game Riot Games identity returned by account-v1.
type Account struct {
	PUUID    string `json:"puuid"`    // Globally unique player identifier
	GameName string `json:"gameName"` // Case-preserved in-game name
	TagLine  string `json:"tagLine"`  // e.g. "BR1", "NA1", "EUW"
}

// Client is a rate-limited HTTP client for the Riot Games API.
// It is safe for concurrent use — the underlying rate.Limiter is goroutine-safe.
type Client struct {
	apiKey  string
	http    *http.Client
	limiter *rate.Limiter
}

// New returns a Client configured for a development API key.
// For production keys update rate.NewLimiter to match your key's quota.
func New(apiKey string) *Client {
	return &Client{
		apiKey: apiKey,
		http: &http.Client{
			Timeout: 10 * time.Second,
		},
		// Token bucket: 15 tokens/second, burst of 5.
		// Workers call limiter.Wait(ctx) before each request, which blocks
		// until a token is available — no busy-polling, no goroutine spin.
		limiter: rate.NewLimiter(rate.Limit(15), 5),
	}
}

// GetAccount resolves a Riot ID (gameName#tagLine) to an Account with PUUID.
//
// The "americas" routing value is used regardless of the player's region —
// account-v1 is a global endpoint that works for all regions from any of the
// three routing clusters (americas / asia / europe).
func (c *Client) GetAccount(ctx context.Context, gameName, tagLine string) (*Account, error) {
	// Block until the rate limiter grants a token (or ctx is cancelled).
	// This is the key integration point: every worker goroutine serialises
	// through the shared limiter, ensuring we never burst past the API limit.
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("rate limiter: %w", err)
	}

	url := fmt.Sprintf(
		"https://americas.api.riotgames.com/riot/account/v1/accounts/by-riot-id/%s/%s",
		gameName, tagLine,
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// Riot API uses a custom header instead of Authorization: Bearer.
	req.Header.Set("X-Riot-Token", c.apiKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("riot account api: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		// handled below
	case http.StatusNotFound:
		return nil, ErrNotFound
	case http.StatusTooManyRequests:
		return nil, ErrRateLimited
	default:
		return nil, fmt.Errorf("riot account api: unexpected status %d", resp.StatusCode)
	}

	var account Account
	if err := json.NewDecoder(resp.Body).Decode(&account); err != nil {
		return nil, fmt.Errorf("decode account response: %w", err)
	}
	return &account, nil
}
