package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Du-vy/TDropFarmer/internal/store"
	"github.com/Du-vy/TDropFarmer/internal/twitch/profile"
)

type memoryTokenStore struct {
	token store.Token
	saved bool
}

func (s *memoryTokenStore) Load() (store.Token, error) {
	if !s.saved {
		return store.Token{}, store.ErrTokenNotFound
	}
	return s.token, nil
}

func (s *memoryTokenStore) Save(token store.Token) error {
	s.token = token
	s.saved = true
	return nil
}

func TestParseAccessToken(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "bare token", input: "  abc123def456  ", want: "abc123def456"},
		{name: "oauth prefix", input: "OAuth abc123def456", want: "abc123def456"},
		{name: "redirect fragment", input: "https://www.twitch.tv/#access_token=abc123def456&scope=&token_type=bearer", want: "abc123def456"},
		{name: "redirect query", input: "https://www.twitch.tv/?access_token=abc123def456&scope=", want: "abc123def456"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseAccessToken(tt.input)
			if err != nil {
				t.Fatalf("ParseAccessToken returned error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("token = %q, want %q", got, tt.want)
			}
		})
	}

	for _, input := range []string{"", "   ", "https://www.twitch.tv/#scope=read", "two words"} {
		if _, err := ParseAccessToken(input); err == nil {
			t.Fatalf("ParseAccessToken(%q) returned nil error", input)
		}
	}
}

func TestAuthorizeURL(t *testing.T) {
	u, err := url.Parse(AuthorizeURL())
	if err != nil {
		t.Fatalf("parse authorize URL: %v", err)
	}
	if got := u.Query().Get("client_id"); got != ClientID {
		t.Fatalf("client_id = %q, want %q", got, ClientID)
	}
	if got := u.Query().Get("response_type"); got != "token" {
		t.Fatalf("response_type = %q, want token", got)
	}
	if got := u.Query().Get("redirect_uri"); got != RedirectURI {
		t.Fatalf("redirect_uri = %q, want %q", got, RedirectURI)
	}
}

func TestValidate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertUserAgent(t, r)
		if got := r.Header.Get("Authorization"); got != "OAuth access-token" {
			t.Fatalf("Authorization = %q, want OAuth access-token", got)
		}
		writeJSON(t, w, map[string]any{
			"client_id":  ClientID,
			"login":      "my_user",
			"user_id":    "1234",
			"scopes":     []string{"channel_read"},
			"expires_in": 0,
		})
	}))
	defer server.Close()

	client := Client{Endpoints: Endpoints{Validate: server.URL}}
	result, err := client.Validate(context.Background(), "access-token")
	if err != nil {
		t.Fatalf("Validate returned error: %v", err)
	}
	if result.Login != "my_user" || result.UserID != "1234" {
		t.Fatalf("unexpected validation result: %+v", result)
	}
}

func TestValidToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"client_id": ClientID,
			"login":     "my_user",
			"user_id":   "1234",
		})
	}))
	defer server.Close()

	tokenStore := &memoryTokenStore{
		saved: true,
		token: store.Token{AccessToken: "access-token"},
	}
	client := Client{
		Endpoints: Endpoints{Validate: server.URL},
		Store:     tokenStore,
	}

	token, validation, err := client.ValidToken(context.Background())
	if err != nil {
		t.Fatalf("ValidToken returned error: %v", err)
	}
	if validation.Login != "my_user" {
		t.Fatalf("login = %q, want my_user", validation.Login)
	}
	if token.ClientID != ClientID {
		t.Fatalf("token client_id = %q, want %q", token.ClientID, ClientID)
	}
	if tokenStore.token.ClientID != ClientID {
		t.Fatalf("stored client_id = %q, want %q", tokenStore.token.ClientID, ClientID)
	}
}

func TestValidTokenRejectsUnexpectedClient(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"client_id": "unexpected-client",
			"login":     "some_user",
			"user_id":   "9999",
		})
	}))
	defer server.Close()

	tokenStore := &memoryTokenStore{
		saved: true,
		token: store.Token{AccessToken: "some-access-token", ClientID: "unexpected-client"},
	}
	client := Client{
		Endpoints: Endpoints{Validate: server.URL},
		Store:     tokenStore,
	}

	if _, _, err := client.ValidToken(context.Background()); err == nil {
		t.Fatal("expected client ID mismatch error, got nil")
	}
}

func TestImportToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertUserAgent(t, r)
		if got := r.Header.Get("Authorization"); got != "OAuth access-token" {
			t.Fatalf("Authorization = %q, want OAuth access-token", got)
		}
		writeJSON(t, w, map[string]any{
			"client_id": ClientID,
			"login":     "my_user",
			"user_id":   "1234",
			"scopes":    []string{"channel_read"},
		})
	}))
	defer server.Close()

	tokenStore := &memoryTokenStore{}
	client := Client{
		Endpoints: Endpoints{Validate: server.URL},
		Store:     tokenStore,
	}

	token, validation, err := client.ImportToken(context.Background(), "https://www.twitch.tv/#access_token=access-token&scope=&token_type=bearer")
	if err != nil {
		t.Fatalf("ImportToken returned error: %v", err)
	}
	if validation.ClientID != ClientID {
		t.Fatalf("validation client_id = %q, want %q", validation.ClientID, ClientID)
	}
	if token.AccessToken != "access-token" || token.ClientID != ClientID {
		t.Fatalf("unexpected token: %+v", token)
	}
	if !tokenStore.saved || tokenStore.token.AccessToken != "access-token" {
		t.Fatal("token was not saved")
	}
}

func TestImportTokenRejectsUnexpectedClient(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"client_id": "unexpected-client",
			"login":     "some_user",
			"user_id":   "9999",
		})
	}))
	defer server.Close()

	tokenStore := &memoryTokenStore{}
	client := Client{
		Endpoints: Endpoints{Validate: server.URL},
		Store:     tokenStore,
	}
	if _, _, err := client.ImportToken(context.Background(), "unexpected-token"); err == nil {
		t.Fatal("expected client ID mismatch error, got nil")
	}
	if tokenStore.saved {
		t.Fatal("token was saved despite client ID mismatch")
	}
}

func assertUserAgent(t *testing.T, r *http.Request) {
	t.Helper()
	if got := r.Header.Get("User-Agent"); got != profile.UserAgent {
		t.Fatalf("User-Agent = %q, want %q", got, profile.UserAgent)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}
