package repository

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
)

func TestLoadBothFileFormats(t *testing.T) {
	const entry = `{"short_url":"id","original_url":"https://example.org","user_id":"user","is_deleted":true}`
	path := t.TempDir() + "/records"
	for _, input := range []string{"[" + entry + "]", "\n" + entry + "\n"} {
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		repo, err := NewFileRepository(path)
		if err != nil {
			t.Fatal(err)
		}
		if !repo.Exists("id") || repo.Exists("unknown") {
			t.Fatal("missing or unexpected id")
		}
		if _, err := repo.GetByID(t.Context(), "id"); !errors.Is(err, ErrURLDeleted) {
			t.Errorf("deleted URL restored for %s: %v", input, err)
		}
		if err := repo.Ping(t.Context()); err != nil {
			t.Fatal(err)
		}
		repo.Close()
	}
	for _, bad := range []string{"[", "{"} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewFileRepository(path); err == nil {
			t.Fatal("corrupt file accepted")
		}
	}
}

func TestPostgresCancellation(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://localhost:1/test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	r := NewPostgresRepository(pool)
	defer r.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	check := func(err error) {
		t.Helper()
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected cancellation, got %v", err)
		}
	}
	check(r.Ping(ctx))
	_, err = r.SaveURL(ctx, "a", "https://example.org")
	check(err)
	_, err = r.SaveBatch(ctx, []URLRecord{{ID: "a"}})
	check(err)
	_, err = r.GetByID(ctx, "a")
	check(err)
	_, err = r.GetByUserID(ctx, "u")
	check(err)
	check(r.DeleteBatch(ctx, []URLDeleteRecord{{ID: "a", UserID: "u"}}))
	if err := r.DeleteBatch(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if !isUniqueViolation(&pgconn.PgError{Code: "23505"}) || isUniqueViolation(&pgconn.PgError{Code: "23503"}) {
		t.Fatal("wrong constraint error classification")
	}
}
