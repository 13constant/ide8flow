package workdb

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestReadersAndRollback(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "path with space #1.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Update(func(tx *sql.Tx) error {
		_, err := tx.Exec("CREATE TABLE numbers(n INTEGER);INSERT INTO numbers VALUES(1)")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	canceled := errors.New("cancel")
	err = db.Update(func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE numbers SET n=2"); err != nil {
			return err
		}
		read := make(chan error, 1)
		go func() {
			read <- db.View(func(reader *sql.Tx) error {
				var value int
				if err := reader.QueryRow("SELECT n FROM numbers").Scan(&value); err != nil {
					return err
				}
				if value != 1 {
					return errors.New("uncommitted write visible")
				}
				return nil
			})
		}()
		select {
		case err := <-read:
			if err != nil {
				return err
			}
		case <-time.After(2 * time.Second):
			return errors.New("reader blocked on writer")
		}
		return canceled
	})
	if !errors.Is(err, canceled) {
		t.Fatal(err)
	}
	if err := db.View(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow("SELECT n FROM numbers").Scan(&n); err != nil || n != 1 {
			t.Fatal("rollback failed")
		}
		_, err := tx.Exec("DELETE FROM numbers")
		return err
	}); err == nil {
		t.Error("query-only connection wrote to DB")
	}
}
func TestBoundedLRUAndHub(t *testing.T) {
	cache := Cache[int]{Limit: 4}
	cache.Put(1, []byte("ab"))
	cache.Put(2, []byte("cd"))
	cache.Get(1)
	cache.Put(3, []byte("ef"))
	if cache.Get(2) != nil || cache.Get(1) == nil || cache.size > 4 {
		t.Fatal("unexpected eviction")
	}
	var h Hub
	sub, cancel := h.Subscribe("target")
	h.Notify("other")
	if len(sub) != 0 {
		t.Fatal("cross project notification")
	}
	h.Notify("target")
	h.Notify("target")
	if len(sub) != 1 {
		t.Fatal("missing coalesced event")
	}
	cancel()
	cancel()
	if len(h.subs) != 0 {
		t.Fatal("idle subscriptions retained")
	}
}
