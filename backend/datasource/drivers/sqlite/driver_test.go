package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-tab/go-tab/backend/database"
)

func TestDriverValidatesAndOpensPersistentSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "external.db")
	productDB, err := database.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := productDB.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	driver := New()
	if err := driver.ValidateDSN(path); err != nil {
		t.Fatalf("ValidateDSN: %v", err)
	}
	db, err := driver.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	var value int
	if err := db.QueryRowContext(context.Background(), "SELECT 1").Scan(&value); err != nil || value != 1 {
		t.Fatalf("query external SQLite: value=%d, err=%v", value, err)
	}
}

func TestDriverRejectsMissingMemoryDirectoryAndRemoteDSN(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.db")
	for _, dsn := range []string{"", ":memory:", missing, t.TempDir(), "https://user:secret@example.com/db"} {
		t.Run(dsn, func(t *testing.T) {
			err := (Driver{}).ValidateDSN(dsn)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), dsn) && dsn != "" {
				t.Fatalf("driver error leaked DSN: %v", err)
			}
		})
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("validation created missing SQLite file: %v", err)
	}
}
