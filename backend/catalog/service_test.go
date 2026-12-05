package catalog_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/catalog"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
	datasourcebuiltins "github.com/go-tab/go-tab/backend/datasource/drivers/builtins"
	"github.com/go-tab/go-tab/backend/product"
	"gorm.io/gorm"
)

func TestCatalogAPIAndResourceAuthorization(t *testing.T) {
	db, external := fixture(t)
	registry, err := datasourcebuiltins.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	sources, err := datasource.NewService(db, datasource.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	source, err := sources.Create(datasource.WriteRequest{Name: "目录 SQLite", Driver: "sqlite", DSN: external})
	if err != nil {
		t.Fatal(err)
	}
	module, err := catalog.NewModule(catalog.ServiceOptions{Sources: sources, Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		identity := auth.Identity{UserID: 1, Grants: []auth.Grant{{Code: "catalog.read", ResourceType: "datasource", ResourceID: source.ID}}}
		c.Set(auth.ContextIdentity, identity)
		c.Next()
	})
	if err := module.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path string
		want int
	}{
		{"/api/catalogs/tree?data_source_id=" + id(source.ID), http.StatusOK},
		{"/api/catalogs/tables?data_source_id=" + id(source.ID) + "&schema=main", http.StatusOK},
		{"/api/catalogs/objects?data_source_id=" + id(source.ID) + "&schema=main&object=items&type=table", http.StatusOK},
		{"/api/catalogs/objects?data_source_id=" + id(source.ID) + "&schema=main&object=missing", http.StatusNotFound},
		{"/api/catalogs/tree?data_source_id=999", http.StatusForbidden},
		{"/api/catalogs/tree?data_source_id=bad", http.StatusBadRequest},
	} {
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if response.Code != test.want {
			t.Fatalf("%s = %d %s, want %d", test.path, response.Code, response.Body.String(), test.want)
		}
		if strings.Contains(response.Body.String(), external) || strings.Contains(response.Body.String(), "dsn") {
			t.Fatal("catalog response leaked connection details")
		}
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/catalogs/objects?data_source_id="+id(source.ID)+"&schema=main&object=items&type=table", nil))
	var object catalog.Object
	if err := json.Unmarshal(response.Body.Bytes(), &object); err != nil {
		t.Fatal(err)
	}
	if object.Name != "items" || len(object.Columns) != 2 || !object.Columns[0].PrimaryKey || len(object.Indexes) != 1 {
		t.Fatalf("unexpected object: %+v", object)
	}

	forbidden := gin.New()
	forbidden.Use(func(c *gin.Context) {
		c.Set(auth.ContextIdentity, auth.Identity{UserID: 2, Grants: []auth.Grant{{Code: "datasource.read"}}})
		c.Next()
	})
	if err := module.RegisterRoutes(forbidden); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	forbidden.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/catalogs/tree?data_source_id="+id(source.ID), nil))
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing catalog permission = %d %s", response.Code, response.Body.String())
	}
}

func TestCatalogRejectsDisabledSourceAndTimesOut(t *testing.T) {
	db, external := fixture(t)
	registry, err := datasourcebuiltins.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	sources, err := datasource.NewService(db, datasource.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	disabled := false
	source, err := sources.Create(datasource.WriteRequest{Name: "停用源", Driver: "sqlite", DSN: external, Enabled: &disabled})
	if err != nil {
		t.Fatal(err)
	}
	service, err := catalog.NewService(catalog.ServiceOptions{Sources: sources, Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Tree(context.Background(), source.ID); err == nil {
		t.Fatal("disabled source catalog should fail")
	}

	slowRegistry, err := datasource.NewDriverRegistry(slowCatalogDriver{})
	if err != nil {
		t.Fatal(err)
	}
	slowSources, err := datasource.NewService(db, datasource.ServiceOptions{DriverRegistry: slowRegistry})
	if err != nil {
		t.Fatal(err)
	}
	slowSource, err := slowSources.Create(datasource.WriteRequest{Name: "慢目录", Driver: "slow", DSN: "secret-marker"})
	if err != nil {
		t.Fatal(err)
	}
	slowService, err := catalog.NewService(catalog.ServiceOptions{Sources: slowSources, Registry: slowRegistry, Timeout: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := slowService.Tree(context.Background(), slowSource.ID); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout error = %v", err)
	}
}

type slowCatalogDriver struct{}

func (slowCatalogDriver) ID() string { return "slow" }
func (slowCatalogDriver) Info() drivercontract.DriverInfo {
	return drivercontract.DriverInfo{ID: "slow", Name: "Slow"}
}
func (slowCatalogDriver) ValidateDSN(string) error { return nil }
func (slowCatalogDriver) Open(context.Context, string) (*sql.DB, error) {
	return nil, errors.New("not implemented")
}
func (slowCatalogDriver) ReadCatalog(ctx context.Context, _ string) (drivercontract.Catalog, error) {
	<-ctx.Done()
	return drivercontract.Catalog{}, ctx.Err()
}

func fixture(t *testing.T) (*gorm.DB, string) {
	t.Helper()
	external := filepath.Join(t.TempDir(), "external.db")
	externalDB, err := sql.Open("sqlite", external)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := externalDB.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT NOT NULL); CREATE INDEX idx_items_name ON items(name); CREATE VIEW item_names AS SELECT name FROM items`); err != nil {
		t.Fatal(err)
	}
	if err := externalDB.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	return db, external
}

func id(value uint) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
