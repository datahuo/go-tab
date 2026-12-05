package database

import (
	"errors"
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
	proSet := Set{Namespace: Pro, Version: 7, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "prepare"},
		{Version: 2, Name: "prepare"},
		{Version: 3, Name: "prepare"},
		{Version: 4, Name: "prepare"},
		{Version: 5, Name: "prepare"},
		{Version: 6, Name: "prepare"},
		{Version: 7, Name: "create test records", Models: []interface{}{&testModel{}}},
	}}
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
	set := Set{Namespace: Pro, Version: 4, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "create test records", Models: []interface{}{&testModel{}}},
		{Version: 2, Name: "prepare"},
		{Version: 3, Name: "prepare"},
		{Version: 4, Name: "prepare"},
	}}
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

func TestMigrateRollsBackAllStepsOnFailure(t *testing.T) {
	db := openTestDB(t)
	set := Set{Namespace: Core, Version: 2, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "create test records", Models: []interface{}{&testModel{}}},
		{Version: 2, Name: "invalid sql", SQL: []string{"INSERT INTO missing_table VALUES (1)"}},
	}}
	if err := Migrate(db, set); err == nil {
		t.Fatal("expected migration failure")
	}
	if db.Migrator().HasTable(&testModel{}) {
		t.Fatal("failed migration left business table behind")
	}
	if db.Migrator().HasTable(&Migration{}) {
		t.Fatal("failed migration left ledger behind")
	}
}

func TestMigrateRunsSQLAndAfterInOrder(t *testing.T) {
	db := openTestDB(t)
	set := Set{Namespace: Core, Version: 2, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "create test records", Models: []interface{}{&testModel{}}},
		{Version: 2, Name: "seed and transform", SQL: []string{"INSERT INTO namespace_test_records (name) VALUES ('from sql')"}, After: func(tx *gorm.DB) error {
			return tx.Model(&testModel{}).Where("name = ?", "from sql").Update("name", "after callback").Error
		}},
	}}
	if err := Migrate(db, set); err != nil {
		t.Fatal(err)
	}
	var record testModel
	if err := db.First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.Name != "after callback" {
		t.Fatalf("step order result = %q", record.Name)
	}
}

func TestMigrateRejectsNewerDatabaseVersion(t *testing.T) {
	db := openTestDB(t)
	if err := db.Migrator().CreateTable(&Migration{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table(LedgerTable(Core)).Create(&Migration{Version: 2, AppliedAt: time.Now().UTC(), Description: "newer"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db, Set{Namespace: Core, Version: 1}); err == nil {
		t.Fatal("expected newer database version error")
	}
}

func TestMigrateRollsBackWhenStepAfterFails(t *testing.T) {
	db := openTestDB(t)
	set := Set{Namespace: Core, Version: 1, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "create and seed", Models: []interface{}{&testModel{}}, After: func(tx *gorm.DB) error {
			if err := tx.Create(&testModel{Name: "must roll back"}).Error; err != nil {
				return err
			}
			return errors.New("step after failed")
		}},
	}}
	if err := Migrate(db, set); err == nil {
		t.Fatal("expected step after failure")
	}
	if db.Migrator().HasTable(&testModel{}) || db.Migrator().HasTable(&Migration{}) {
		t.Fatal("step after failure left migration changes behind")
	}
}

func TestMigrateRefusesExistingBusinessTableWithoutLedger(t *testing.T) {
	db := openTestDB(t)
	if err := db.Migrator().CreateTable(&testModel{}); err != nil {
		t.Fatal(err)
	}
	set := Set{Namespace: Core, Version: 1, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "create test records", Models: []interface{}{&testModel{}}},
	}}
	if err := Migrate(db, set); err == nil {
		t.Fatal("expected existing table refusal")
	}
	if !db.Migrator().HasTable(&testModel{}) || db.Migrator().HasTable(&Migration{}) {
		t.Fatal("refused migration changed existing schema")
	}
}

func TestMigrateRollsBackWhenFinalizeFails(t *testing.T) {
	db := openTestDB(t)
	set := Set{Namespace: Core, Version: 1, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "create test records", Models: []interface{}{&testModel{}}},
	}, Finalize: func(tx *gorm.DB) error {
		if err := tx.Create(&testModel{Name: "must roll back"}).Error; err != nil {
			return err
		}
		return errors.New("finalize failed")
	}}
	if err := Migrate(db, set); err == nil {
		t.Fatal("expected finalize failure")
	}
	if db.Migrator().HasTable(&testModel{}) || db.Migrator().HasTable(&Migration{}) {
		t.Fatal("finalize failure left migration changes behind")
	}
}

func TestMigrateBackfillsLegacyLedgerWithoutReplayingSteps(t *testing.T) {
	db := openTestDB(t)
	if err := db.Migrator().CreateTable(&testModel{}, &Migration{}); err != nil {
		t.Fatal(err)
	}
	appliedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := db.Table(LedgerTable(Core)).Create(&Migration{Version: 2, AppliedAt: appliedAt, Description: "legacy final"}).Error; err != nil {
		t.Fatal(err)
	}
	set := Set{Namespace: Core, Version: 2, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "create test records", Models: []interface{}{&testModel{}}},
		{Version: 2, Name: "legacy final"},
	}}
	if err := Migrate(db, set); err != nil {
		t.Fatal(err)
	}
	var versions []int
	if err := db.Table(LedgerTable(Core)).Order("version").Pluck("version", &versions).Error; err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0] != 1 || versions[1] != 2 {
		t.Fatalf("legacy ledger not backfilled: %v", versions)
	}
	var stored Migration
	if err := db.Table(LedgerTable(Core)).Where("version = ?", 2).First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if !stored.AppliedAt.Equal(appliedAt) || stored.Description != "legacy final" {
		t.Fatalf("legacy migration record changed: %+v", stored)
	}
}

func TestMigrateRepeatDoesNotChangeLedger(t *testing.T) {
	db := openTestDB(t)
	set := Set{Namespace: Core, Version: 1, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "create test records", Models: []interface{}{&testModel{}}},
	}}
	if err := Migrate(db, set); err != nil {
		t.Fatal(err)
	}
	var before Migration
	if err := db.Table(LedgerTable(Core)).First(&before).Error; err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db, set); err != nil {
		t.Fatal(err)
	}
	var after Migration
	if err := db.Table(LedgerTable(Core)).First(&after).Error; err != nil {
		t.Fatal(err)
	}
	if !before.AppliedAt.Equal(after.AppliedAt) || before.Description != after.Description {
		t.Fatalf("repeat migration changed ledger: before=%+v after=%+v", before, after)
	}
}

func TestMigrateRequiresExplicitStepsForModels(t *testing.T) {
	db := openTestDB(t)
	if err := Migrate(db, Set{Namespace: Core, Version: 1, Models: []interface{}{&testModel{}}}); err == nil {
		t.Fatal("expected missing steps error")
	}
}

func TestNormalizeRejectsInvalidStepCoverage(t *testing.T) {
	db := openTestDB(t)
	cases := []Set{
		{Namespace: Core, Version: 2, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{{Version: 1, Name: "one"}}},
		{Namespace: Core, Version: 1, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{{Version: 1, Name: "one"}}},
		{Namespace: Core, Version: 2, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
			{Version: 1, Name: "one", Models: []interface{}{&testModel{}}},
			{Version: 2, Name: "two", Models: []interface{}{&testModel{}}},
		}},
	}
	for index, set := range cases {
		if _, err := Normalize(db, set); err == nil {
			t.Fatalf("case %d: expected invalid step coverage", index)
		}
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
