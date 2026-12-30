package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorage(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) { contract(t, filepath.Join(t.TempDir(), "state.db")) })
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("CMC_TEST_POSTGRES")
		if dsn == "" {
			t.Skip("set CMC_TEST_POSTGRES for disposable database")
		}
		contract(t, dsn)
	})
}
func contract(t *testing.T, dsn string) {
	ctx := context.Background()
	open := func() *Store {
		s, err := Open(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	a, b := open(), open()
	key := fmt.Sprint(time.Now().UnixNano())
	if err := a.Save(ctx, key, 0, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if v, data, err := b.Load(ctx, key); err != nil || v != 1 || string(data) != "one" {
		t.Fatal(v, string(data), err)
	}
	if v, _, err := b.Load(ctx, key+"other"); err != nil || v != 0 {
		t.Fatal(v, err)
	}
	if v, err := b.Version(ctx, key); err != nil || v != 1 {
		t.Fatal(v, err)
	}
	if v, err := b.Version(ctx, key+"other"); err != nil || v != 0 {
		t.Fatal(v, err)
	}
	if err := b.Save(ctx, key, 0, []byte("dup")); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	result := make(chan error, 2)
	for _, s := range []*Store{a, b} {
		go func() { result <- s.Save(ctx, key, 1, []byte("two")) }()
	}
	first, second := <-result, <-result
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrConflict) {
		t.Fatal(first, second)
	}
	if v, data, err := a.Load(ctx, key); err != nil || v != 2 || string(data) != "two" {
		t.Fatal(v, string(data), err)
	}
}
