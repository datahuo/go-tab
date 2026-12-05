package database

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBackupAndRestoreSQLite(t *testing.T) {
	directory := t.TempDir()
	sourcePath := filepath.Join(directory, "source.db")
	backupPath := filepath.Join(directory, "backups", "source.db.bak")
	restoredPath := filepath.Join(directory, "restored.db")

	db, err := OpenSQLite(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	set := Set{Namespace: Core, Version: 1, Models: []interface{}{&testModel{}}, Steps: []MigrationStep{
		{Version: 1, Name: "create test records", Models: []interface{}{&testModel{}}},
	}}
	if err := Migrate(db, set); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&testModel{Name: "backup-data"}).Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	if err := BackupSQLite(sourcePath, backupPath); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode = %o, want 600", info.Mode().Perm())
	}
	if err := RestoreSQLite(backupPath, restoredPath); err != nil {
		t.Fatal(err)
	}

	restored, err := OpenSQLite(restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	restoredSQLDB, err := restored.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restoredSQLDB.Close() }()
	var records []testModel
	if err := restored.Find(&records).Error; err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Name != "backup-data" {
		t.Fatalf("restored records = %+v", records)
	}
	if err := Verify(restored, set); err != nil {
		t.Fatal(err)
	}

	if err := RestoreSQLite(backupPath, restoredPath); err == nil {
		t.Fatal("expected restore to refuse existing target")
	}
	var after []testModel
	if err := restored.Find(&after).Error; err != nil {
		t.Fatal(err)
	}
	if len(after) != 1 || after[0].Name != "backup-data" {
		t.Fatalf("existing target changed: %+v", after)
	}
}

func TestRestoreRejectsInvalidBackup(t *testing.T) {
	directory := t.TempDir()
	inputPath := filepath.Join(directory, "invalid.bak")
	targetPath := filepath.Join(directory, "restored.db")
	if err := os.WriteFile(inputPath, []byte("not a sqlite database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RestoreSQLite(inputPath, targetPath); err == nil {
		t.Fatal("expected invalid backup error")
	}
	if _, err := os.Stat(targetPath); !os.IsNotExist(err) {
		t.Fatalf("invalid restore created target: %v", err)
	}
}
