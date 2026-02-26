// Package session provides stateless, signed-cookie sessions for the bio.gg
// API.  No database, no server-side state — the session lives entirely in the
// browser cookie, protected by an HMAC-SHA256 signature.
//
// Cookie format:
//
//	base64url(JSON(Data)) + "." + base64url(HMAC-SHA256(encoded, secret))
//
// If the payload is tampered or the secret rotated the signature check fails
// and the session is rejected, forcing a new login.
package session

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	cookieName      = "bio_sess"        // main session cookie
	stateCookieName = "bio_oauth_state" // one-time CSRF state for OAuth2
)

// ErrInvalid is returned when the session cookie is missing, tampered, or
// expired.
var ErrInvalid = errors.New("session: invalid or expired")

// Data is the session payload stored in the cookie.  Keep it small — the
// entire struct is base64-encoded into a single cookie value.
type Data struct {
	DiscordID string    `json:"discord_id"`
	Username  string    `json:"username"`
	AvatarURL string    `json:"avatar_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Set encodes data as JSON, signs it, and writes the session cookie.
func Set(w http.ResponseWriter, data Data, secret string) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}

	encoded := base64.RawURLEncoding.EncodeToString(payload)
	token := encoded + "." + sign(encoded, secret)

	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		Expires:  data.ExpiresAt,
		HttpOnly: true,                  // not accessible via JavaScript
		SameSite: http.SameSiteLaxMode, // sent on top-level navigations
	})
	return nil
}

// Get reads and validates the session cookie.
// Returns ErrInvalid if the cookie is absent, tampered, or expired.
func Get(r *http.Request, secret string) (Data, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return Data{}, ErrInvalid
	}

	parts := strings.SplitN(cookie.Value, ".", 2)
	if len(parts) != 2 {
		return Data{}, ErrInvalid
	}
	encoded, sig := parts[0], parts[1]

	// Constant-time comparison to prevent timing attacks.
	if !hmac.Equal([]byte(sig), []byte(sign(encoded, secret))) {
		return Data{}, ErrInvalid
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return Data{}, ErrInvalid
	}

	var data Data
	if err := json.Unmarshal(raw, &data); err != nil {
		return Data{}, ErrInvalid
	}

	if time.Now().After(data.ExpiresAt) {
		return Data{}, ErrInvalid
	}

	return data, nil
}

// Clear deletes the session cookie by setting MaxAge = -1.
func Clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})
}

// SetState writes a short-lived, HTTP-only cookie that stores the OAuth2 CSRF
// state parameter.  Path is restricted to /auth to limit exposure.
func SetState(w http.ResponseWriter, state string) {
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    state,
		Path:     "/auth",
		MaxAge:   int((10 * time.Minute).Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// ConsumeState reads the state cookie, compares it against expected, then
// immediately deletes the cookie (one-time use).  Returns true only when the
// values match — false means a CSRF attempt or an expired state cookie.
func ConsumeState(r *http.Request, w http.ResponseWriter, expected string) bool {
	cookie, err := r.Cookie(stateCookieName)

	// Always delete the cookie regardless of whether the values match.
	http.SetCookie(w, &http.Cookie{
		Name:   stateCookieName,
		Value:  "",
		Path:   "/auth",
		MaxAge: -1,
	})

	if err != nil {
		return false
	}
	return hmac.Equal([]byte(cookie.Value), []byte(expected))
}

// NewState generates a cryptographically random state string (22 chars,
// base64url-encoded 16 random bytes).
func NewState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// sign returns the HMAC-SHA256 of data keyed with secret, base64url-encoded.
func sign(data, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
