package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
	"github.com/go-tab/go-tab/backend/datasource/drivers/sqlite"
)

func TestReadCatalogTablesViewsColumnsAndIndexes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	statements := []string{
		`CREATE TABLE orders (id INTEGER PRIMARY KEY, name TEXT NOT NULL DEFAULT 'unknown', amount REAL)`,
		`CREATE UNIQUE INDEX idx_orders_name ON orders(name)`,
		`CREATE VIEW order_names AS SELECT id, name FROM orders`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	catalog, err := (sqlite.Driver{}).ReadCatalog(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Schemas) != 1 || catalog.Schemas[0].Name != "main" || len(catalog.Schemas[0].Objects) != 2 {
		t.Fatalf("unexpected catalog: %+v", catalog)
	}
	objects := make(map[string]struct {
		kind    string
		columns int
	})
	for _, object := range catalog.Schemas[0].Objects {
		objects[object.Name] = struct {
			kind    string
			columns int
		}{object.Type, len(object.Columns)}
	}
	if objects["order_names"].kind != "view" || objects["order_names"].columns != 2 || objects["orders"].kind != "table" || objects["orders"].columns != 3 {
		t.Fatalf("unexpected objects: %+v", objects)
	}
	var orders drivercontract.CatalogObject
	for _, object := range catalog.Schemas[0].Objects {
		if object.Name == "orders" {
			orders = object
		}
	}
	if !orders.Columns[0].PrimaryKey || orders.Columns[1].Nullable || orders.Columns[1].Default == nil || *orders.Columns[1].Default != "'unknown'" {
		t.Fatalf("unexpected columns: %+v", orders.Columns)
	}
	if len(orders.Indexes) != 1 || orders.Indexes[0].Name != "idx_orders_name" || !orders.Indexes[0].Unique || len(orders.Indexes[0].Columns) != 1 || orders.Indexes[0].Columns[0] != "name" {
		t.Fatalf("unexpected indexes: %+v", orders.Indexes)
	}
}
