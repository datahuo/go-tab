package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/pro"
	"github.com/go-tab/go-tab/backend/product"
)

func setProEntitlement(t *testing.T, features ...string) {
	t.Helper()
	raw, err := json.Marshal(pro.Entitlement{
		Product:   "go-tab-pro",
		Features:  features,
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(pro.EnvName, string(raw))
}

func TestMigrateProInPlaceAndContentInstall(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "upgrade.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("core migrate exit = %d", code)
	}
	t.Setenv(pro.EnvName, "")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migrate-pro", "-db", dbPath}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "未授权") {
		t.Fatalf("unauthorized migrate exit = %d; stderr = %s", code, stderr.String())
	}
	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if db.Migrator().HasTable("pro_saved_views") {
		t.Fatal("unauthorized migrate changed database")
	}
	sqlDB, _ := db.DB()
	_ = sqlDB.Close()

	setProEntitlement(t, pro.FeatureSavedViews, pro.FeatureBoards)
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"migrate-pro", "-db", dbPath, "-dry-run"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "未修改数据库") {
		t.Fatalf("dry-run exit = %d; stdout = %s; stderr = %s", code, stdout.String(), stderr.String())
	}
	for i := 0; i < 2; i++ {
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"migrate-pro", "-db", dbPath}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "core 校验通过") {
			t.Fatalf("pro migrate %d exit = %d; stdout = %s; stderr = %s", i, code, stdout.String(), stderr.String())
		}
	}
	if code := run([]string{"migrate-content", "-db", dbPath, "-package", "pro-operations"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
		t.Fatalf("pro content without flag exit = %d", code)
	}
	for i := 0; i < 2; i++ {
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"migrate-content", "-db", dbPath, "-package", "pro-operations", "-pro"}, &stdout, &stderr); code != 0 {
			t.Fatalf("pro content %d exit = %d; stdout = %s; stderr = %s", i, code, stdout.String(), stderr.String())
		}
	}
	db, err = database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ = db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Verify(db, product.SchemaSet()); err != nil {
		t.Fatalf("open core verification failed: %v", err)
	}
	coreReport, _ := database.Inspect(db, product.SchemaSet())
	proReport, _ := database.Inspect(db, pro.SchemaSet())
	if coreReport.CurrentVersion != 7 || proReport.CurrentVersion != 1 {
		t.Fatalf("core = %+v; pro = %+v", coreReport, proReport)
	}
}

func TestProRuntimeSwitchAndFailClosed(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "runtime.db")
	if code := run([]string{"migrate", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("core migrate exit = %d", code)
	}
	db, err := database.OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })

	t.Setenv(pro.EnvName, "{damaged")
	module, registry, err := proRuntime(db, false)
	if err != nil || module != nil || len(registry.Packages()) != 1 || registry.Packages()[0].Manifest.ID != "demo-operations" {
		t.Fatalf("open runtime = %v, %v, %+v", module, registry, err)
	}
	if _, _, err := proRuntime(db, true); err == nil || !strings.Contains(err.Error(), "损坏") {
		t.Fatalf("damaged entitlement error = %v", err)
	}
	setProEntitlement(t, pro.FeatureSavedViews)
	if _, _, err := proRuntime(db, true); err == nil || !strings.Contains(err.Error(), pro.FeatureBoards) {
		t.Fatalf("missing board feature error = %v", err)
	}
	setProEntitlement(t, pro.FeatureSavedViews, pro.FeatureBoards)
	if _, _, err := proRuntime(db, true); err == nil || !strings.Contains(err.Error(), "migrate-pro") {
		t.Fatalf("missing pro schema error = %v", err)
	}
	setProEntitlement(t, pro.FeatureSavedViews, pro.FeatureBoards)
	if code := run([]string{"migrate-pro", "-db", dbPath}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("pro migrate exit = %d", code)
	}
	module, registry, err = proRuntime(db, true)
	if err != nil || module == nil || module.Name() != "pro-saved-views" || len(registry.Packages()) != 2 {
		t.Fatalf("pro runtime = %v, %v, %+v", module, registry, err)
	}
	if _, ok := registry.Package("pro-operations"); !ok {
		t.Fatal("private package missing")
	}
	module, registry, err = proRuntime(db, false)
	if err != nil || module != nil || len(registry.Packages()) != 1 {
		t.Fatalf("disabled runtime = %v, %v, %+v", module, registry, err)
	}
	if _, ok := registry.Package("pro-operations"); ok {
		t.Fatal("private package remained after disabling pro")
	}
	if err := database.Verify(db, product.SchemaSet()); err != nil {
		t.Fatalf("disabled pro changed open core: %v", err)
	}
}

func TestMigrateProRejectsInvalidInputs(t *testing.T) {
	setProEntitlement(t, pro.FeatureSavedViews)
	missing := filepath.Join(t.TempDir(), "missing.db")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"migrate-pro", "-db", missing}, &stdout, &stderr); code != 1 {
		t.Fatalf("missing database exit = %d", code)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("migrate-pro created missing database: %v", err)
	}
	if code := run([]string{"migrate-pro", "-db", missing, "extra"}, &stdout, &stderr); code != 1 {
		t.Fatalf("positional argument exit = %d", code)
	}
	initialized := filepath.Join(t.TempDir(), "initialized.db")
	if code := run([]string{"migrate", "-db", initialized}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("core migrate exit = %d", code)
	}
	t.Setenv(pro.EnvName, fmt.Sprintf(`{"product":"go-tab-pro","features":["pro.saved_views"],"expires_at":%q}`, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)))
	if code := run([]string{"migrate-pro", "-db", initialized}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "已过期") {
		t.Fatalf("expired entitlement exit = %d; stderr = %s", code, stderr.String())
	}
}
