// Package handlers contains all HTTP handler factories for the bio.gg API.
// Each handler is returned as an http.HandlerFunc closure so dependencies
// (config, DB client, session secret) are injected at construction time and
// captured by the closure — no global state, no struct receiver needed.
package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/marcusvrom/bio-gg/internal/config"
	"github.com/marcusvrom/bio-gg/internal/models"
	"github.com/marcusvrom/bio-gg/internal/repository"
	"github.com/marcusvrom/bio-gg/internal/session"
)

// Discord OAuth2 endpoints.  Defined as constants (not imported from a library)
// to make the flow explicit and keep the dependency count low.
const (
	discordAuthURL  = "https://discord.com/oauth2/authorize"
	discordTokenURL = "https://discord.com/api/oauth2/token"
	discordUserURL  = "https://discord.com/api/users/@me"
)

// discordHTTPClient has an explicit timeout so the OAuth2 calls never hang
// indefinitely waiting for Discord.  http.DefaultClient has no timeout.
var discordHTTPClient = &http.Client{Timeout: 10 * time.Second}

// ─── Discord response types ───────────────────────────────────────────────────

type discordTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
}

// discordUser maps the fields we need from GET /api/users/@me.
type discordUser struct {
	ID         string `json:"id"`          // Discord snowflake (unique, stable)
	Username   string `json:"username"`    // unique username (no discriminator)
	GlobalName string `json:"global_name"` // display name (can be empty)
	Avatar     string `json:"avatar"`      // avatar hash (empty = no custom avatar)
}

// ─── Handlers ─────────────────────────────────────────────────────────────────

// DiscordLogin redirects the browser to Discord's OAuth2 authorization page.
//
// Flow step 1/3:
//  1. Generate a random `state` value (CSRF protection).
//  2. Store it in a short-lived HTTP-only cookie.
//  3. Redirect to Discord with state in the query string.
func DiscordLogin(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state, err := session.NewState()
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		session.SetState(w, state)

		params := url.Values{
			"client_id":     {cfg.DiscordClientID},
			"redirect_uri":  {cfg.DiscordRedirectURI},
			"response_type": {"code"},
			"scope":         {"identify"},
			"state":         {state},
		}

		http.Redirect(w, r, discordAuthURL+"?"+params.Encode(), http.StatusTemporaryRedirect)
	}
}

// DiscordCallback handles the redirect from Discord after user consent.
//
// Flow step 2/3 and 3/3:
//  1. Validate state matches the cookie (CSRF check).
//  2. Exchange the authorization code for an access token.
//  3. Fetch the Discord user via the access token.
//  4. Upsert the UserProfile in DynamoDB.
//  5. Write a signed session cookie and redirect to the user's profile page.
func DiscordCallback(cfg *config.Config, db *repository.DynamoClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// ── 1. CSRF state check ───────────────────────────────────────────
		state := r.URL.Query().Get("state")
		if !session.ConsumeState(r, w, state) {
			http.Error(w, "invalid state parameter", http.StatusBadRequest)
			return
		}

		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "missing code parameter", http.StatusBadRequest)
			return
		}

		// ── 2. Token exchange ─────────────────────────────────────────────
		token, err := exchangeDiscordCode(r.Context(), cfg, code)
		if err != nil {
			http.Error(w, "token exchange failed", http.StatusInternalServerError)
			return
		}

		// ── 3. Fetch Discord user ─────────────────────────────────────────
		user, err := fetchDiscordUser(r.Context(), token.AccessToken)
		if err != nil {
			http.Error(w, "failed to fetch Discord user", http.StatusInternalServerError)
			return
		}

		avatarURL := buildAvatarURL(user)
		now := time.Now().UTC().Format(time.RFC3339)

		// ── 4. Upsert profile ─────────────────────────────────────────────
		profile := models.UserProfile{
			PK:        "USER#" + user.Username,
			SK:        "PROFILE#" + user.Username,
			Username:  user.Username,
			DiscordID: user.ID,
			AvatarURL: avatarURL,
			UpdatedAt: now,
		}
		if err := db.UpsertProfile(r.Context(), profile); err != nil {
			http.Error(w, "failed to save profile", http.StatusInternalServerError)
			return
		}

		// ── 5. Set session & redirect ─────────────────────────────────────
		sessData := session.Data{
			DiscordID: user.ID,
			Username:  user.Username,
			AvatarURL: avatarURL,
			ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
		}
		if err := session.Set(w, sessData, cfg.SessionSecret); err != nil {
			http.Error(w, "failed to create session", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/u/"+user.Username, http.StatusSeeOther)
	}
}

// Logout clears the session cookie and redirects to the home page.
func Logout() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session.Clear(w)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

// ─── OAuth2 helpers ───────────────────────────────────────────────────────────

// exchangeDiscordCode performs the authorization code → access token exchange
// via a POST to Discord's token endpoint.
//
// The body is application/x-www-form-urlencoded, not JSON — that is the
// OAuth2 spec requirement for the token endpoint.
func exchangeDiscordCode(ctx context.Context, cfg *config.Config, code string) (*discordTokenResponse, error) {
	form := url.Values{
		"client_id":     {cfg.DiscordClientID},
		"client_secret": {cfg.DiscordClientSecret},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {cfg.DiscordRedirectURI},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		discordTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := discordHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("discord token endpoint: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discord token endpoint: unexpected status %d", resp.StatusCode)
	}

	var token discordTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return nil, fmt.Errorf("decode token response: %w", err)
	}
	return &token, nil
}

// fetchDiscordUser calls GET /api/users/@me with a Bearer token and returns
// the authenticated user's profile.
func fetchDiscordUser(ctx context.Context, accessToken string) (*discordUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discordUserURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := discordHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("discord users/@me: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discord users/@me: unexpected status %d", resp.StatusCode)
	}

	var user discordUser
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return nil, fmt.Errorf("decode discord user: %w", err)
	}
	return &user, nil
}

// buildAvatarURL returns the CDN URL for a user's custom avatar, or Discord's
// default avatar when the user has not set one.
func buildAvatarURL(u *discordUser) string {
	if u.Avatar == "" {
		// Discord's default avatar — index 0 is fine for now.
		return "https://cdn.discordapp.com/embed/avatars/0.png"
	}
	return fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.png", u.ID, u.Avatar)
}
