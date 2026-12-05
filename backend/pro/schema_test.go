package pro

import (
	"testing"

	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/product"
)

func TestSchemaSetUpgradesCoreInPlaceAndIsIdempotent(t *testing.T) {
	db := openProTestDB(t)
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	if db.Migrator().HasTable("pro_saved_views") {
		t.Fatal("core migration created pro table")
	}
	if err := auth.SyncPermissions(db, auth.Permission{Code: "test.existing", Name: "既有权限"}); err != nil {
		t.Fatal(err)
	}
	admin := auth.Role{Code: "admin", Name: "管理员"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := database.Migrate(db, SchemaSet()); err != nil {
			t.Fatalf("pro migration %d: %v", i, err)
		}
	}
	for _, table := range []string{"pro_saved_views", "schema_migrations_pro"} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("missing table %s", table)
		}
	}
	if err := database.Verify(db, product.SchemaSet()); err != nil {
		t.Fatalf("core changed after pro migration: %v", err)
	}
	coreReport, err := database.Inspect(db, product.SchemaSet())
	if err != nil || coreReport.CurrentVersion != 7 {
		t.Fatalf("core report = %+v, %v", coreReport, err)
	}
	proReport, err := database.Inspect(db, SchemaSet())
	if err != nil || proReport.CurrentVersion != 1 || !proReport.Ready() {
		t.Fatalf("pro report = %+v, %v", proReport, err)
	}
	var versions []int
	if err := db.Table("schema_migrations_pro").Order("version").Pluck("version", &versions).Error; err != nil || len(versions) != 1 || versions[0] != 1 {
		t.Fatalf("pro ledger = %v, %v", versions, err)
	}
	for _, permission := range PermissionCatalog {
		var count int64
		if err := db.Model(&auth.Permission{}).Where("code = ?", permission.Code).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("permission %s count = %d, %v", permission.Code, count, err)
		}
		var stored auth.Permission
		if err := db.Where("code = ?", permission.Code).First(&stored).Error; err != nil {
			t.Fatal(err)
		}
		var grant int64
		if err := db.Model(&auth.RolePermission{}).Where("role_id = ? AND permission_id = ?", admin.ID, stored.ID).Count(&grant).Error; err != nil || grant != 1 {
			t.Fatalf("admin grant for %s = %d, %v", permission.Code, grant, err)
		}
	}
	var existing int64
	if err := db.Model(&auth.Permission{}).Where("code = ?", "test.existing").Count(&existing).Error; err != nil || existing != 1 {
		t.Fatalf("existing permission changed: %d, %v", existing, err)
	}
}

func TestSchemaSetRejectsNewerProVersion(t *testing.T) {
	db := openProTestDB(t)
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db, SchemaSet()); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("schema_migrations_pro").Create(&database.ProMigration{Migration: database.Migration{Version: 2, Description: "newer"}}).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Verify(db, SchemaSet()); err == nil {
		t.Fatal("newer pro schema was accepted")
	}
}
