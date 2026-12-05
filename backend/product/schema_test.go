package product_test

import (
	"testing"

	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	"github.com/go-tab/go-tab/backend/mount"
	"github.com/go-tab/go-tab/backend/product"
	"github.com/go-tab/go-tab/backend/query"
)

func TestCoreV7UpgradesV6AndCreatesWorkbench(t *testing.T) {
	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	full := product.SchemaSet()
	prior := full
	prior.Version = 6
	prior.Steps = append([]database.MigrationStep(nil), full.Steps[:6]...)
	prior.Models = nil
	for _, step := range prior.Steps {
		prior.Models = append(prior.Models, step.Models...)
	}
	if err := database.Migrate(db, prior); err != nil {
		t.Fatal(err)
	}
	service, _ := auth.NewService(db, auth.Options{})
	if err := service.BootstrapAdmin("admin", "correct-horse-battery"); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db, full); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db, full); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
	report, err := database.Inspect(db, full)
	if err != nil || report.CurrentVersion != 7 {
		t.Fatalf("core report = %+v, err=%v", report, err)
	}
	var count int64
	for _, table := range []string{"query_sessions", "query_histories", "query_recents", "query_execution_stats"} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("missing core v7 table %s", table)
		}
	}
	if err := db.Table("role_permissions").
		Joins("JOIN roles ON roles.id = role_permissions.role_id").
		Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
		Where("roles.code = ? AND permissions.code = ?", "admin", "workspace.read").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("admin workspace grant count=%d err=%v", count, err)
	}
}

func TestModuleSchemaSetsHaveExecutableSteps(t *testing.T) {
	cases := []struct {
		name string
		set  database.Set
	}{
		{name: "mount", set: mount.SchemaSet()},
		{name: "datasource", set: datasource.SchemaSet()},
		{name: "query", set: query.SchemaSet()},
		{name: "auth", set: auth.SchemaSet()},
		{name: "product", set: product.SchemaSet()},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			db, err := database.OpenSQLite(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = sqlDB.Close() })
			if err := database.Migrate(db, test.set); err != nil {
				t.Fatal(err)
			}
			if err := database.Verify(db, test.set); err != nil {
				t.Fatal(err)
			}
		})
	}
}
