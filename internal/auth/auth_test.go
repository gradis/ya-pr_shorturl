package auth

import (
	"context"
	"encoding/hex"
	"errors"
	"testing"
)

func TestIdentity(t *testing.T) {
	id, err := NewUserID()
	if err != nil {
		t.Fatal(err)
	}
	if data, err := hex.DecodeString(id); err != nil || len(data) != 16 {
		t.Fatal("expected 16 hex-encoded bytes")
	}
	parent := context.Background()
	if got, ok := UserIDFromContext(WithUserID(parent, id)); !ok || got != id {
		t.Fatal("missing user")
	}
	for _, ctx := range []context.Context{parent, WithUserID(parent, "")} {
		if _, ok := UserIDFromContext(ctx); ok {
			t.Fatal("unexpected user")
		}
	}
}

func TestSignature(t *testing.T) {
	key := []byte("test")
	token, err := Sign("user", key)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := Verify(token, key); err != nil || id != "user" {
		t.Fatal("round trip failed")
	}
	for _, tc := range []struct {
		token string
		key   []byte
	}{
		{"", key}, {"user.", key}, {".abc", key}, {"user.!", key}, {"other" + token, key}, {token, nil}, {token, []byte("another")},
	} {
		if id, err := Verify(tc.token, tc.key); id != "" || !errors.Is(err, ErrInvalidToken) {
			t.Error("expected invalid token")
		}
	}
	for _, tc := range []struct {
		id  string
		key []byte
	}{{"", key}, {"user", nil}} {
		if _, err := Sign(tc.id, tc.key); !errors.Is(err, ErrInvalidToken) {
			t.Error("expected invalid signing input")
		}
	}
}
