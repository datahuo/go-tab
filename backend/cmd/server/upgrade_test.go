package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/mount"
	"github.com/go-tab/go-tab/backend/operations"
	"github.com/go-tab/go-tab/backend/pro"
	"github.com/go-tab/go-tab/backend/product"
	querymodule "github.com/go-tab/go-tab/backend/query"
	"github.com/go-tab/go-tab/backend/workspace"
)

func TestUpgradeRejectsInvalidInputs(t *testing.T) {
	directory := t.TempDir()
	dbPath := filepath.Join(directory, "go_tab.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("migrate exit = %d", code)
	}
	backupPath := filepath.Join(directory, "backup.db")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing backup", args: []string{"upgrade", "-db", dbPath}, want: "-backup"},
		{name: "same path", args: []string{"upgrade", "-db", dbPath, "-backup", dbPath}, want: "不能与数据库路径相同"},
		{name: "positional", args: []string{"upgrade", "-db", dbPath, "-backup", backupPath, "extra"}, want: "位置参数"},
		{name: "existing backup", args: []string{"upgrade", "-db", dbPath, "-backup", backupPath}, want: "拒绝覆盖"},
	}
	if err := os.WriteFile(backupPath, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(test.args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), test.want) {
				t.Fatalf("exit = %d; stdout = %s; stderr = %s", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestUpgradeLegacyCoreCreatesBackupAndSupportsRollback(t *testing.T) {
	directory := t.TempDir()
	dbPath := filepath.Join(directory, "legacy.db")
	backupPath := filepath.Join(directory, "legacy.before.db")
	restoredPath := filepath.Join(directory, "legacy.restored.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("initial migrate exit = %d", code)
	}

	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	record := mount.DataMount{Name: "保留挂载", Engine: "antd-table", SQL: "SELECT 1 AS id", Params: `{}`, Config: `{"columns":[]}`}
	if err := db.Create(&record).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE customer_private_records (id INTEGER PRIMARY KEY, payload TEXT NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO customer_private_records (id, payload) VALUES (1, 'keep')").Error; err != nil {
		t.Fatal(err)
	}
	// 构造 0.1.4–0.1.6 的 core v4：移除 v5–v7 业务表和版本记录。
	if err := db.Migrator().DropTable(&operations.Release{}, &operations.AuditEvent{}, &workspace.WorkspaceVisit{}, &querymodule.Session{}, &querymodule.History{}, &querymodule.Recent{}, &querymodule.ExecutionStat{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("DELETE FROM schema_migrations WHERE version >= 5").Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"upgrade", "-db", dbPath, "-backup", backupPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("upgrade exit = %d; stdout = %s; stderr = %s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "升级前备份已保存") || !strings.Contains(stdout.String(), "升级完成") {
		t.Fatalf("unexpected upgrade output: %s", stdout.String())
	}
	if info, err := os.Stat(backupPath); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("backup metadata = %v, %v", info, err)
	}

	upgraded, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	upgradedSQLDB, err := upgraded.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = upgradedSQLDB.Close() })
	if err := database.Verify(upgraded, product.SchemaSet()); err != nil {
		t.Fatalf("upgraded core verification failed: %v", err)
	}
	var got mount.DataMount
	if err := upgraded.First(&got, record.ID).Error; err != nil || got.Name != record.Name {
		t.Fatalf("mount changed: %+v, %v", got, err)
	}
	var payload string
	if err := upgraded.Table("customer_private_records").Where("id = 1").Pluck("payload", &payload).Error; err != nil || payload != "keep" {
		t.Fatalf("unknown table changed: %q, %v", payload, err)
	}

	var restoreStdout, restoreStderr bytes.Buffer
	if code := run([]string{"restore", "-db", restoredPath, "-input", backupPath}, &restoreStdout, &restoreStderr); code != 0 {
		t.Fatalf("restore exit = %d; stdout = %s; stderr = %s", code, restoreStdout.String(), restoreStderr.String())
	}
	restored, err := database.OpenSQLite(restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	restoredSQLDB, err := restored.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restoredSQLDB.Close() })
	report, err := database.Inspect(restored, product.SchemaSet())
	if err != nil {
		t.Fatal(err)
	}
	if report.CurrentVersion != 4 || !contains(report.MissingTables, "releases") {
		t.Fatalf("restored report = %+v", report)
	}
	if err := restored.First(&got, record.ID).Error; err != nil || got.Name != record.Name {
		t.Fatalf("restored mount changed: %+v, %v", got, err)
	}
}

func TestUpgradeProRequiresAuthorizationAndMigratesIndependentNamespace(t *testing.T) {
	directory := t.TempDir()
	dbPath := filepath.Join(directory, "go_tab.db")
	backupPath := filepath.Join(directory, "before-pro.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("migrate exit = %d", code)
	}

	t.Setenv(pro.EnvName, "")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"upgrade", "-db", dbPath, "-backup", backupPath, "-pro"}, &stdout, &stderr); code != 1 {
		t.Fatalf("unauthorized upgrade exit = %d; stderr = %s", code, stderr.String())
	}
	if _, err := os.Stat(backupPath); !os.IsNotExist(err) {
		t.Fatalf("unauthorized upgrade created backup: %v", err)
	}

	setProEntitlement(t, pro.FeatureSavedViews)
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"upgrade", "-db", dbPath, "-backup", backupPath, "-pro"}, &stdout, &stderr); code != 0 {
		t.Fatalf("pro upgrade exit = %d; stdout = %s; stderr = %s", code, stdout.String(), stderr.String())
	}
	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	coreReport, err := database.Inspect(db, product.SchemaSet())
	if err != nil {
		t.Fatal(err)
	}
	proReport, err := database.Inspect(db, pro.SchemaSet())
	if err != nil {
		t.Fatal(err)
	}
	if coreReport.CurrentVersion != 7 || proReport.CurrentVersion != 1 {
		t.Fatalf("core = %+v; pro = %+v", coreReport, proReport)
	}

	backup, err := database.OpenSQLite(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	backupSQLDB, err := backup.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = backupSQLDB.Close() })
	if backup.Migrator().HasTable("pro_saved_views") {
		t.Fatal("upgrade backup unexpectedly contains pro schema")
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
