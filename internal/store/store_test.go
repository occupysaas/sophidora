package store_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/occupysaas/sophidora/internal/store"
	"github.com/occupysaas/sophidora/internal/store/storetest"
)

func TestServersCanStartTogether(t *testing.T) {
	t.Parallel()
	url := storetest.URL(t)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			db, err := store.Open(t.Context(), url)
			if err != nil {
				t.Error(err)
				return
			}
			db.Close()
		})
	}
	wg.Wait()
}

func TestOpenRefusesNewerDatabase(t *testing.T) {
	t.Parallel()
	url := storetest.URL(t)
	db, err := store.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(t.Context(), "INSERT INTO schema_migrations (name) VALUES ('migrations/9999_later.sql')"); err != nil {
		t.Fatal(err)
	}
	again, err := store.Open(t.Context(), url)
	if err == nil {
		again.Close()
		t.Fatal("opened a database from a newer version")
	}
	if !strings.Contains(err.Error(), "newer Sophidora") {
		t.Errorf("error = %v, want it to mention a newer Sophidora", err)
	}
}

func TestGidoraTablesCascadeDelete(t *testing.T) {
	t.Parallel()
	url := storetest.URL(t)
	db, err := store.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := t.Context()
	var uid string
	if err := db.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ('gidora@example.com', 'Gidora User') RETURNING id::text`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO gidora_oauth_states (state_hash, user_id, verifier_enc, return_to, expires_at)
		VALUES ('\x010203', $1, '\x0405', '/', now() + interval '10 minutes')`, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO gidora_tokens (user_id, access_enc, refresh_enc, expires_at)
		VALUES ($1, '\x01', '\x02', now() + interval '1 hour')`, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM users WHERE id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	var states, tokens int
	if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM gidora_oauth_states), (SELECT count(*) FROM gidora_tokens)`).Scan(&states, &tokens); err != nil {
		t.Fatal(err)
	}
	if states != 0 || tokens != 0 {
		t.Errorf("after user delete: states=%d tokens=%d, want 0 0", states, tokens)
	}
}
