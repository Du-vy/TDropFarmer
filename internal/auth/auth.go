package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Du-vy/TDropFarmer/internal/store"
	"github.com/Du-vy/TDropFarmer/internal/twitch/profile"
)

const (
	// ClientID is Twitch's Android app client ID. Since September 2026 Twitch
	// only returns the drop campaign directory to this client without a
	// browser-generated integrity token. It is the only client the farmer
	// supports.
	ClientID = "kd1unb4b3q4t58fwlpcbzcbnm76a8fp"

	// RedirectURI is the redirect registered for Twitch's Android app.
	RedirectURI = "https://www.twitch.tv/"

	defaultValidateURL = "https://id.twitch.tv/oauth2/validate"
)

type TokenStore interface {
	Load() (store.Token, error)
	Save(store.Token) error
}

type Endpoints struct {
	Validate string
}

func DefaultEndpoints() Endpoints {
	return Endpoints{Validate: defaultValidateURL}
}

type Client struct {
	HTTPClient *http.Client
	Endpoints  Endpoints
	Store      TokenStore
}

// AuthorizeURL returns the implicit-grant URL used by Twitch's Android app.
// Opening it while signed in to Twitch redirects to RedirectURI with an
// #access_token=... fragment. That token is the only one Twitch currently
// allows to read the drop campaign directory without a browser integrity
// token.
func AuthorizeURL() string {
	values := url.Values{}
	values.Set("client_id", ClientID)
	values.Set("response_type", "token")
	values.Set("redirect_uri", RedirectURI)
	return "https://id.twitch.tv/oauth2/authorize?" + values.Encode()
}

// ParseAccessToken accepts either a bare Twitch access token or the URL Twitch
// redirects to after the implicit grant (including its #access_token=...
// fragment) and returns the token.
func ParseAccessToken(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", fmt.Errorf("access token is required")
	}

	if strings.Contains(input, "access_token=") {
		payload := input
		if i := strings.Index(payload, "#"); i >= 0 {
			payload = payload[i+1:]
		} else if i := strings.Index(payload, "?"); i >= 0 {
			payload = payload[i+1:]
		}
		values, err := url.ParseQuery(payload)
		if err != nil {
			return "", fmt.Errorf("parse redirect URL: %w", err)
		}
		input = values.Get("access_token")
		if input == "" {
			return "", fmt.Errorf("redirect URL does not contain an access_token")
		}
	}

	input = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(input), "OAuth "))
	if input == "" {
		return "", fmt.Errorf("access token is required")
	}
	if strings.ContainsAny(input, " \t\r\n#&?") {
		return "", fmt.Errorf("invalid access token")
	}
	return input, nil
}

// ValidToken loads the stored token, validates it with Twitch and confirms it
// belongs to the Android app client.
func (c Client) ValidToken(ctx context.Context) (store.Token, ValidateResult, error) {
	if c.Store == nil {
		return store.Token{}, ValidateResult{}, fmt.Errorf("token store is required")
	}
	token, err := c.Store.Load()
	if err != nil {
		return store.Token{}, ValidateResult{}, err
	}

	validation, err := c.Validate(ctx, token.AccessToken)
	if err != nil {
		return store.Token{}, ValidateResult{}, err
	}
	if validation.ClientID != ClientID {
		return store.Token{}, ValidateResult{}, fmt.Errorf(
			"token belongs to client %s, expected %s; run `tdropfarmer login`",
			validation.ClientID, ClientID,
		)
	}

	if token.ClientID != ClientID {
		token.ClientID = ClientID
		if err := c.Store.Save(token); err != nil {
			return store.Token{}, ValidateResult{}, err
		}
	}
	return token, validation, nil
}

// ImportToken validates an access token obtained from the Android app
// implicit grant and persists it.
func (c Client) ImportToken(ctx context.Context, input string) (store.Token, ValidateResult, error) {
	if c.Store == nil {
		return store.Token{}, ValidateResult{}, fmt.Errorf("token store is required")
	}
	tokenValue, err := ParseAccessToken(input)
	if err != nil {
		return store.Token{}, ValidateResult{}, err
	}
	validation, err := c.Validate(ctx, tokenValue)
	if err != nil {
		return store.Token{}, ValidateResult{}, err
	}
	if validation.ClientID != ClientID {
		return store.Token{}, ValidateResult{}, fmt.Errorf(
			"token belongs to client %s, expected %s",
			validation.ClientID, ClientID,
		)
	}

	token := store.Token{AccessToken: tokenValue, ClientID: ClientID}
	if err := c.Store.Save(token); err != nil {
		return store.Token{}, ValidateResult{}, err
	}
	return token, validation, nil
}

func (c Client) Validate(ctx context.Context, accessToken string) (ValidateResult, error) {
	if accessToken == "" {
		return ValidateResult{}, fmt.Errorf("access token is required")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint(), nil)
	if err != nil {
		return ValidateResult{}, err
	}
	req.Header.Set("Authorization", "OAuth "+accessToken)
	profile.Apply(req)

	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	resp, err := client.Do(req)
	if err != nil {
		return ValidateResult{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ValidateResult{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ValidateResult{}, fmt.Errorf("twitch token validation failed: status %d, body %q", resp.StatusCode, string(body))
	}

	var result ValidateResult
	if err := json.Unmarshal(body, &result); err != nil {
		return ValidateResult{}, fmt.Errorf("decode twitch token validation: %w", err)
	}
	return result, nil
}

func (c Client) endpoint() string {
	if c.Endpoints.Validate != "" {
		return c.Endpoints.Validate
	}
	return defaultValidateURL
}

type ValidateResult struct {
	ClientID  string   `json:"client_id"`
	Login     string   `json:"login"`
	UserID    string   `json:"user_id"`
	Scopes    []string `json:"scopes"`
	ExpiresIn int      `json:"expires_in"`
}
