package mount

import (
	"reflect"
	"sort"
	"testing"

	"github.com/go-tab/go-tab/backend/database"
)

func TestDataMountSchemaContract(t *testing.T) {
	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(db, SchemaSet()); err != nil {
		t.Fatal(err)
	}

	if !db.Migrator().HasTable(&DataMount{}) || !db.Migrator().HasTable("data_mounts") {
		t.Fatal("data_mounts table is missing")
	}
	if db.Migrator().HasTable("data_mount") {
		t.Fatal("unexpected singular data_mount table")
	}

	columns, err := db.Migrator().ColumnTypes(&DataMount{})
	if err != nil {
		t.Fatal(err)
	}
	gotColumns := make([]string, 0, len(columns))
	for _, column := range columns {
		gotColumns = append(gotColumns, column.Name())
	}
	sort.Strings(gotColumns)
	wantColumns := []string{"config", "created_at", "description", "engine", "id", "name", "params", "sql", "updated_at"}
	if !reflect.DeepEqual(gotColumns, wantColumns) {
		t.Fatalf("columns = %v, want %v", gotColumns, wantColumns)
	}

	indexes, err := db.Migrator().GetIndexes(&DataMount{})
	if err != nil {
		t.Fatal(err)
	}
	gotIndexes := make([]string, 0, len(indexes))
	for _, index := range indexes {
		gotIndexes = append(gotIndexes, index.Name())
	}
	sort.Strings(gotIndexes)
	wantIndexes := []string{"idx_data_mounts_engine", "idx_data_mounts_name"}
	if !reflect.DeepEqual(gotIndexes, wantIndexes) {
		t.Fatalf("indexes = %v, want %v", gotIndexes, wantIndexes)
	}
}

func TestDataMountMigrationPreservesExistingRows(t *testing.T) {
	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(db, SchemaSet()); err != nil {
		t.Fatal(err)
	}
	model := DataMount{Name: "保留数据", Engine: "custom", SQL: "SELECT 1", Params: `{}`, Config: `{}`}
	if err := db.Create(&model).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db, SchemaSet()); err != nil {
		t.Fatal(err)
	}
	var got DataMount
	if err := db.First(&got, model.ID).Error; err != nil {
		t.Fatalf("existing row disappeared after migrate: %v", err)
	}
	if got.Name != model.Name || got.SQL != model.SQL {
		t.Fatalf("existing row changed after migrate: %+v", got)
	}
}
