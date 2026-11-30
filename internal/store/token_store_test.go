package store

import (
	"errors"
	"testing"
)

func TestTokenStoreSaveLoad(t *testing.T) {
	store := NewTokenStore(t.TempDir())
	want := Token{
		AccessToken: "access-token",
		ClientID:    "client-id",
	}

	if err := store.Save(want); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if got.AccessToken != want.AccessToken {
		t.Fatalf("access token = %q, want %q", got.AccessToken, want.AccessToken)
	}
	if got.ClientID != want.ClientID {
		t.Fatalf("client id = %q, want %q", got.ClientID, want.ClientID)
	}
}

func TestTokenStoreMissing(t *testing.T) {
	store := NewTokenStore(t.TempDir())
	if _, err := store.Load(); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("Load error = %v, want ErrTokenNotFound", err)
	}
}
