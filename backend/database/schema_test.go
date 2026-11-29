package database

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type testModel struct {
	ID   uint   `gorm:"primaryKey;comment:主键"`
	Name string `gorm:"size:64;not null;index;comment:名称"`
}

func (testModel) TableName() string { return "namespace_test_records" }

func TestMigrateUsesIndependentLedgers(t *testing.T) {
	db := openTestDB(t)
	proSet := Set{Namespace: Pro, Version: 7, Models: []interface{}{&testModel{}}}
	if err := Migrate(db, Set{Namespace: Core, Version: 3}); err != nil {
		t.Fatalf("migrate core: %v", err)
	}
	if err := Migrate(db, proSet); err != nil {
		t.Fatalf("migrate pro: %v", err)
	}
	if err := Migrate(db, Set{Namespace: Customer, Version: 1}); err != nil {
		t.Fatalf("migrate customer: %v", err)
	}

	for _, table := range []string{
		"schema_migrations",
		"schema_migrations_pro",
		"schema_migrations_customer",
		"namespace_test_records",
	} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("missing table %s", table)
		}
	}

	coreReport, err := Inspect(db, Set{Namespace: Core, Version: 3})
	if err != nil {
		t.Fatalf("inspect core: %v", err)
	}
	if !coreReport.Ready() {
		t.Fatalf("core report changed after pro migration: %s", coreReport.String())
	}
	proReport, err := Inspect(db, proSet)
	if err != nil {
		t.Fatalf("inspect pro: %v", err)
	}
	if !proReport.Ready() || proReport.CurrentVersion != 7 {
		t.Fatalf("pro report = %+v", proReport)
	}
}

func TestInspectRejectsNewerNamespaceVersion(t *testing.T) {
	db := openTestDB(t)
	set := Set{Namespace: Pro, Version: 2}
	if err := Migrate(db, set); err != nil {
		t.Fatalf("migrate pro: %v", err)
	}
	if err := db.Table(LedgerTable(Pro)).Create(&Migration{
		Version:     3,
		AppliedAt:   time.Now().UTC(),
		Description: "newer binary",
	}).Error; err != nil {
		t.Fatalf("insert newer version: %v", err)
	}
	if err := Verify(db, set); err == nil || !strings.Contains(err.Error(), "数据库=3") {
		t.Fatalf("Verify error = %v, want newer database version", err)
	}
}

func TestBaselineUsesNamespaceLedger(t *testing.T) {
	db := openTestDB(t)
	set := Set{Namespace: Pro, Version: 4, Models: []interface{}{&testModel{}}}
	if err := db.AutoMigrate(set.Models...); err != nil {
		t.Fatalf("create business table: %v", err)
	}
	if err := Baseline(db, set); err != nil {
		t.Fatalf("baseline pro: %v", err)
	}
	if err := Verify(db, set); err != nil {
		t.Fatalf("verify pro: %v", err)
	}
	if db.Migrator().HasTable(LedgerTable(Core)) {
		t.Fatal("pro baseline must not create core ledger")
	}
}

func TestBaselineRejectsMissingBusinessModel(t *testing.T) {
	db := openTestDB(t)
	set := Set{Namespace: Pro, Version: 1, Models: []interface{}{&testModel{}}}
	if err := Baseline(db, set); err == nil {
		t.Fatal("expected baseline rejection")
	}
	if db.Migrator().HasTable(LedgerTable(Pro)) {
		t.Fatal("baseline must not create ledger for mismatched business schema")
	}
}

func TestNormalizeRejectsDuplicateAndLedgerModels(t *testing.T) {
	db := openTestDB(t)
	if _, err := Normalize(db, Set{
		Namespace: Pro,
		Version:   1,
		Models:    []interface{}{&testModel{}, &testModel{}},
	}); err == nil {
		t.Fatal("expected duplicate model error")
	}
	if _, err := Normalize(db, Set{
		Namespace: Pro,
		Version:   1,
		Models:    []interface{}{&ProMigration{}},
	}); err == nil {
		t.Fatal("expected ledger model error")
	}
}

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "core.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}
