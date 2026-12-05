package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	"github.com/go-tab/go-tab/backend/mount"
	"github.com/go-tab/go-tab/backend/operations"
	"github.com/go-tab/go-tab/backend/product"
	querymodule "github.com/go-tab/go-tab/backend/query"
	"github.com/go-tab/go-tab/backend/workspace"
)

func TestVersionCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("version exit = %d; stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "go-tab ") {
		t.Fatalf("version output = %q", stdout.String())
	}
}

func TestMigrateDryRunAndApply(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "go_tab.db")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := run([]string{"migrate", "-db", dbPath, "-dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("dry-run exit = %d; stderr = %s", code, stderr.String())
	}
	for _, table := range []string{"data_mounts", "data_sources", "query_definitions", "users", "releases", "audit_events", "workspace_visits", "query_sessions", "query_histories", "query_recents", "query_execution_stats"} {
		if !strings.Contains(stdout.String(), table) {
			t.Fatalf("dry-run output missing %s: %s", table, stdout.String())
		}
	}
	if !strings.Contains(stdout.String(), "dry-run 结束") {
		t.Fatalf("unexpected dry-run output: %s", stdout.String())
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("dry-run created database: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"migrate", "-db", dbPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("migrate exit = %d; stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "迁移后校验通过") {
		t.Fatalf("unexpected migrate output: %s", stdout.String())
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("migrate did not create database: %v", err)
	}
}

func TestMigrateWritesCompleteLedgerAndPermissionCatalog(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "ledger.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("migrate exit = %d", code)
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
	var versions []int
	if err := db.Table("schema_migrations").Order("version").Pluck("version", &versions).Error; err != nil {
		t.Fatal(err)
	}
	if len(versions) != 7 || versions[0] != 1 || versions[6] != 7 {
		t.Fatalf("migration ledger = %v", versions)
	}
	var permissions int64
	if err := db.Model(&auth.Permission{}).Count(&permissions).Error; err != nil {
		t.Fatal(err)
	}
	if permissions != int64(len(auth.PermissionCatalog)) {
		t.Fatalf("permission count = %d, want %d", permissions, len(auth.PermissionCatalog))
	}
}

func TestBackupAndRestoreCommands(t *testing.T) {
	directory := t.TempDir()
	dbPath := filepath.Join(directory, "source.db")
	backupPath := filepath.Join(directory, "source.db.bak")
	restoredPath := filepath.Join(directory, "restored.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("migrate exit = %d", code)
	}
	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&mount.DataMount{Name: "backup mount", Engine: "antd-table", SQL: "SELECT 1 AS id", Params: `{}`, Config: `{}`}).Error; err != nil {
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
	if code := run([]string{"backup", "-db", dbPath, "-output", backupPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("backup exit=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"restore", "-db", restoredPath, "-input", backupPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("restore exit=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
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
	var records []mount.DataMount
	if err := restored.Find(&records).Error; err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Name != "backup mount" {
		t.Fatalf("restored mounts = %+v", records)
	}
	if err := database.Verify(restored, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"restore", "-db", restoredPath, "-input", backupPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
		t.Fatalf("restore existing target exit = %d, want 1", code)
	}
}

func TestMigratePreservesDataAndUnknownProductTables(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "existing.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("initial migrate exit = %d", code)
	}

	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	model := mount.DataMount{Name: "既有挂载", Engine: "vtable", SQL: "SELECT 1 AS id", Params: `{}`, Config: `{"columns":[]}`}
	if err := db.Create(&model).Error; err != nil {
		t.Fatalf("create existing mount: %v", err)
	}
	for _, table := range []string{"pro_private_records", "customer_private_records"} {
		if err := db.Exec("CREATE TABLE " + table + " (id INTEGER PRIMARY KEY, payload TEXT NOT NULL)").Error; err != nil {
			t.Fatalf("create unknown table %s: %v", table, err)
		}
		if err := db.Exec("INSERT INTO "+table+" (id, payload) VALUES (?, ?)", 1, "keep").Error; err != nil {
			t.Fatalf("insert unknown table %s: %v", table, err)
		}
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"migrate", "-db", dbPath, "-dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("dry-run exit = %d; stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "数据库结构已与代码模型一致") || !strings.Contains(stdout.String(), "未修改数据库") {
		t.Fatalf("unexpected dry-run output: %s", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"migrate", "-db", dbPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("repeat migrate exit = %d; stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "迁移后校验通过") {
		t.Fatalf("unexpected migrate output: %s", stdout.String())
	}

	db, err = database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	var got mount.DataMount
	if err := db.First(&got, model.ID).Error; err != nil || got.Name != model.Name || got.SQL != model.SQL {
		t.Fatalf("existing mount changed: %+v, %v", got, err)
	}
	for _, table := range []string{"pro_private_records", "customer_private_records"} {
		var payload string
		if err := db.Table(table).Where("id = ?", 1).Pluck("payload", &payload).Error; err != nil || payload != "keep" {
			t.Fatalf("unknown table %s changed: %q, %v", table, payload, err)
		}
	}
	if err := database.Verify(db, product.SchemaSet()); err != nil {
		t.Fatalf("verify after repeat migrate: %v", err)
	}
}

func TestMigrateUpgradesVersionOneAndRepeats(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "v1.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("initial migrate exit = %d", code)
	}
	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	model := mount.DataMount{Name: "v1 挂载", Engine: "antd-table", SQL: "SELECT 1 AS id", Params: `{}`, Config: `{"columns":[]}`}
	if err := db.Create(&model).Error; err != nil {
		t.Fatal(err)
	}
	// 移除 v2/v3 表和版本记录，构造只包含挂载模型的 v1 数据库。
	if err := db.Migrator().DropTable(&datasource.DataSource{}, &querymodule.Definition{}, &auth.User{}, &auth.Role{}, &auth.Permission{}, &auth.UserRole{}, &auth.RolePermission{}, &auth.Session{}, &operations.Release{}, &operations.AuditEvent{}, &workspace.WorkspaceVisit{}, &querymodule.Session{}, &querymodule.History{}, &querymodule.Recent{}, &querymodule.ExecutionStat{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("DELETE FROM schema_migrations WHERE version >= 2").Error; err != nil {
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
	if code := run([]string{"migrate", "-db", dbPath, "-dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("upgrade dry-run exit = %d; stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "data_sources") || !strings.Contains(stdout.String(), "query_definitions") {
		t.Fatalf("upgrade dry-run missing tables: %s", stdout.String())
	}
	stdout.Reset()
	if code := run([]string{"migrate", "-db", dbPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("upgrade exit = %d; stderr = %s", code, stderr.String())
	}
	db, err = database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	var got mount.DataMount
	if err := db.First(&got, model.ID).Error; err != nil || got.Name != model.Name || got.SQL != model.SQL {
		t.Fatalf("v1 mount changed: %+v, %v", got, err)
	}
	if !db.Migrator().HasTable(&datasource.DataSource{}) {
		t.Fatal("data_sources missing after upgrade")
	}
	if err := database.Verify(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := run([]string{"migrate", "-db", dbPath}, &stdout, &bytes.Buffer{}); code != 0 {
		t.Fatalf("repeat upgrade exit = %d", code)
	}
	if !strings.Contains(stdout.String(), "数据库结构已与代码模型一致") {
		t.Fatalf("repeat migrate was not idempotent: %s", stdout.String())
	}
}

func TestMigrateUpgradesEachLegacyVersion(t *testing.T) {
	for legacyVersion := 1; legacyVersion <= 3; legacyVersion++ {
		t.Run(fmt.Sprintf("v%d", legacyVersion), func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), "legacy.db")
			db, err := database.OpenSQLite(dbPath)
			if err != nil {
				t.Fatal(err)
			}
			full := product.SchemaSet()
			prior := full
			prior.Version = legacyVersion
			prior.Steps = append([]database.MigrationStep(nil), full.Steps[:legacyVersion]...)
			prior.Models = nil
			prior.Finalize = nil
			for _, step := range prior.Steps {
				prior.Models = append(prior.Models, step.Models...)
			}
			if err := database.Migrate(db, prior); err != nil {
				t.Fatal(err)
			}
			mountRecord := mount.DataMount{Name: "legacy mount", Engine: "antd-table", SQL: "SELECT 1 AS id", Params: `{}`, Config: `{}`}
			if err := db.Create(&mountRecord).Error; err != nil {
				t.Fatal(err)
			}
			if legacyVersion >= 2 {
				if err := db.Create(&datasource.DataSource{Name: "legacy source", Driver: "sqlite", DSN: ":memory:"}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if legacyVersion >= 3 {
				if err := db.Create(&querymodule.Definition{Name: "legacy query", DataSourceID: 1, SQL: "SELECT 1 AS id", ParamSchema: `{}`}).Error; err != nil {
					t.Fatal(err)
				}
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			if err := sqlDB.Close(); err != nil {
				t.Fatal(err)
			}
			if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
				t.Fatalf("upgrade exit = %d", code)
			}
			upgraded, err := database.OpenSQLite(dbPath)
			if err != nil {
				t.Fatal(err)
			}
			upgradedSQLDB, err := upgraded.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = upgradedSQLDB.Close() }()
			var gotMount mount.DataMount
			if err := upgraded.First(&gotMount, mountRecord.ID).Error; err != nil || gotMount.Name != mountRecord.Name {
				t.Fatalf("legacy mount changed: %+v, %v", gotMount, err)
			}
			if legacyVersion >= 2 {
				var sources int64
				if err := upgraded.Model(&datasource.DataSource{}).Count(&sources).Error; err != nil || sources != 1 {
					t.Fatalf("legacy source count = %d, %v", sources, err)
				}
			}
			if legacyVersion >= 3 {
				var queries int64
				if err := upgraded.Model(&querymodule.Definition{}).Count(&queries).Error; err != nil || queries != 1 {
					t.Fatalf("legacy query count = %d, %v", queries, err)
				}
			}
			if err := database.Verify(upgraded, product.SchemaSet()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMigrateBackfillsFinalOnlyLegacyLedger(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy-v4.db")
	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	full := product.SchemaSet()
	prior := full
	prior.Version = 4
	prior.Steps = append([]database.MigrationStep(nil), full.Steps[:4]...)
	prior.Models = nil
	prior.Finalize = nil
	for _, step := range prior.Steps {
		prior.Models = append(prior.Models, step.Models...)
	}
	if err := database.Migrate(db, prior); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("DELETE FROM schema_migrations WHERE version < 4").Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("legacy v4 migrate exit = %d", code)
	}
	db, err = database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()
	var versions []int
	if err := db.Table("schema_migrations").Order("version").Pluck("version", &versions).Error; err != nil {
		t.Fatal(err)
	}
	if len(versions) != 7 || versions[0] != 1 || versions[6] != 7 {
		t.Fatalf("legacy final-only ledger not backfilled: %v", versions)
	}
	if !db.Migrator().HasTable(&operations.Release{}) || !db.Migrator().HasTable(&operations.AuditEvent{}) {
		t.Fatal("v5 operations tables missing")
	}
}

func TestMigrateVersionFiveBackfillsAdminOpsPermission(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy-admin-v4.db")
	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	full := product.SchemaSet()
	prior := full
	prior.Version = 4
	prior.Steps = append([]database.MigrationStep(nil), full.Steps[:4]...)
	prior.Models = nil
	prior.Finalize = nil
	for _, step := range prior.Steps {
		prior.Models = append(prior.Models, step.Models...)
	}
	if err := database.Migrate(db, prior); err != nil {
		t.Fatal(err)
	}
	admin := auth.Role{Code: "admin", Name: "管理员"}
	viewer := auth.Role{Code: "viewer", Name: "查看者"}
	oldPermission := auth.Permission{Code: "datasource.read", Name: "读取数据源"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&viewer).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&oldPermission).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&auth.RolePermission{RoleID: admin.ID, PermissionID: oldPermission.ID}).Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("v4 to v5 migrate exit = %d", code)
	}
	db, err = database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()
	var opsPermission auth.Permission
	if err := db.Where("code = ?", "ops.manage").First(&opsPermission).Error; err != nil {
		t.Fatal(err)
	}
	var adminGrant, viewerGrant int64
	if err := db.Model(&auth.RolePermission{}).Where("role_id = ? AND permission_id = ?", admin.ID, opsPermission.ID).Count(&adminGrant).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&auth.RolePermission{}).Where("role_id = ?", viewer.ID).Count(&viewerGrant).Error; err != nil {
		t.Fatal(err)
	}
	if adminGrant != 1 || viewerGrant != 0 {
		t.Fatalf("permission backfill: admin=%d viewer=%d", adminGrant, viewerGrant)
	}
}

func TestBootstrapAdminRequiresEnvironmentAndIsOneTime(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "bootstrap.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("migrate exit = %d", code)
	}
	t.Setenv("GO_TAB_ADMIN_PASSWORD", "")
	if code := run([]string{"bootstrap-admin", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
		t.Fatalf("missing password exit = %d", code)
	}

	password := "bootstrap-password-123"
	t.Setenv("GO_TAB_ADMIN_PASSWORD", password)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"bootstrap-admin", "-db", dbPath, "-username", "owner"}, &stdout, &stderr); code != 0 {
		t.Fatalf("bootstrap exit = %d; stdout = %s; stderr = %s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), password) || strings.Contains(stderr.String(), password) {
		t.Fatal("bootstrap password leaked to command output")
	}
	if !strings.Contains(stdout.String(), "初始管理员已创建") {
		t.Fatalf("unexpected bootstrap output: %s", stdout.String())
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
	var user auth.User
	if err := db.Where("username = ?", "owner").First(&user).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout.String(), user.PasswordHash) || user.PasswordHash == password {
		t.Fatal("bootstrap output or storage contains a plaintext password")
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"bootstrap-admin", "-db", dbPath}, &stdout, &stderr); code != 1 {
		t.Fatalf("repeat bootstrap exit = %d", code)
	}
	if !strings.Contains(stderr.String(), "不能重复初始化") || strings.Contains(stderr.String(), password) {
		t.Fatalf("unexpected repeat bootstrap error: %s", stderr.String())
	}
}

func TestResetAdminPasswordCommandRotatesCredentials(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "reset.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("migrate exit = %d", code)
	}
	t.Setenv("GO_TAB_ADMIN_PASSWORD", "")
	if code := run([]string{"reset-admin-password", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
		t.Fatalf("missing password exit = %d", code)
	}

	initial := "bootstrap-password-123"
	t.Setenv("GO_TAB_ADMIN_PASSWORD", initial)
	if code := run([]string{"bootstrap-admin", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("bootstrap exit = %d", code)
	}

	rotated := "rotated-password-456"
	t.Setenv("GO_TAB_ADMIN_PASSWORD", rotated)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"reset-admin-password", "-db", dbPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("reset exit = %d; stderr = %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), rotated) || strings.Contains(stderr.String(), rotated) {
		t.Fatal("rotated password leaked to command output")
	}
	if !strings.Contains(stdout.String(), "口令已重置") {
		t.Fatalf("unexpected reset output: %s", stdout.String())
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
	service, err := auth.NewService(db, auth.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Login("admin", initial); err == nil {
		t.Fatal("old password still accepted after CLI reset")
	}
	if _, _, err := service.Login("admin", rotated); err != nil {
		t.Fatalf("login with rotated password: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"reset-admin-password", "-db", dbPath, "-username", "ghost"}, &stdout, &stderr); code != 1 {
		t.Fatalf("unknown user exit = %d", code)
	}
	if !strings.Contains(stderr.String(), "用户不存在") || strings.Contains(stderr.String(), rotated) {
		t.Fatalf("unexpected unknown user error: %s", stderr.String())
	}
}

func TestMigrateContentDryRunApplyAndRepeat(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "content.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("initial migrate exit = %d", code)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migrate-content", "-db", dbPath, "-dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("content dry-run exit=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "缺失 3 项") || !strings.Contains(stdout.String(), "未修改数据库") {
		t.Fatalf("unexpected dry-run output: %s", stdout.String())
	}
	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&datasource.DataSource{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("dry-run wrote data sources: count=%d err=%v", count, err)
	}
	sqlDB, _ := db.DB()
	_ = sqlDB.Close()

	for i := 0; i < 2; i++ {
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"migrate-content", "-db", dbPath, "-package", "demo-operations"}, &stdout, &stderr); code != 0 {
			t.Fatalf("content apply %d exit=%d stdout=%s stderr=%s", i, code, stdout.String(), stderr.String())
		}
		if !strings.Contains(stdout.String(), "安装完成") {
			t.Fatalf("unexpected apply output: %s", stdout.String())
		}
	}
	db, err = database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ = db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Model(&datasource.DataSource{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("repeat install duplicated data source: count=%d err=%v", count, err)
	}
	if err := db.Model(&querymodule.Definition{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("repeat install duplicated queries: count=%d err=%v", count, err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"migrate-content", "-db", dbPath, "-package", "missing"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "未知内容包") {
		t.Fatalf("unknown package exit=%d stderr=%s", code, stderr.String())
	}
}

func TestMigrateContentRequiresInitializedFileDatabase(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.db")
	if code := run([]string{"migrate-content", "-db", missing}, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
		t.Fatalf("missing database exit=%d", code)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("content command created an uninitialized database: %v", err)
	}
	if code := run([]string{"migrate-content", "-db", ":memory:"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
		t.Fatalf("memory database exit=%d", code)
	}
}

func TestSPAHandler(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("<div>app</div>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "assets", "app.js"), []byte("console.log('ok')"), 0o600); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.NoRoute(spaHandler(root))

	for _, test := range []struct {
		name   string
		path   string
		accept string
		status int
		body   string
	}{
		{name: "index", path: "/", status: http.StatusOK, body: "<div>app</div>"},
		{name: "client route", path: "/mounts", status: http.StatusOK, body: "<div>app</div>"},
		{name: "asset", path: "/assets/app.js", status: http.StatusOK, body: "console.log('ok')"},
		{name: "missing asset", path: "/assets/missing.js", status: http.StatusNotFound},
		{name: "api miss", path: "/api/missing", status: http.StatusNotFound, body: "not_found"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			request.Header.Set("Accept", test.accept)
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.body) {
				t.Fatalf("status/body = %d %q, want %d containing %q", response.Code, response.Body.String(), test.status, test.body)
			}
		})
	}
}
