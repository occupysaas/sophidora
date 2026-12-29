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
