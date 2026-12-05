package query_test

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
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	"github.com/go-tab/go-tab/backend/datasource/drivercontract"
	datasourcebuiltins "github.com/go-tab/go-tab/backend/datasource/drivers/builtins"
	"github.com/go-tab/go-tab/backend/product"
	querymodule "github.com/go-tab/go-tab/backend/query"
	"gorm.io/gorm"
)

func setup(t *testing.T) (*gorm.DB, *querymodule.Service, string) {
	t.Helper()
	external := filepath.Join(t.TempDir(), "external.db")
	db, err := database.OpenSQLite(external)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY, name TEXT, active INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO records VALUES (1, 'alpha', 1), (2, 'beta', 0), (3, 'gamma', 1), (4, 'delta', 1)").Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	_ = sqlDB.Close()
	db, err = database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ = db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	registry, _ := datasourcebuiltins.NewRegistry()
	service, err := querymodule.NewService(db, querymodule.ServiceOptions{DriverRegistry: registry, MaxRows: 2})
	if err != nil {
		t.Fatal(err)
	}
	source := datasource.DataSource{Name: "external", Driver: "sqlite", DSN: external, Enabled: true}
	if err := db.Create(&source).Error; err != nil {
		t.Fatal(err)
	}
	return db, service, external
}

func TestQueryParametersDefaultsTypesAndTruncation(t *testing.T) {
	_, service, external := setup(t)
	created, err := service.Create(querymodule.WriteRequest{Name: "records", DataSourceID: 1,
		SQL: "SELECT id, name FROM records WHERE active = :active ORDER BY id LIMIT :limit",
		ParamSchema: map[string]querymodule.Parameter{
			"active": {Type: "number", Required: true},
			"limit":  {Type: "number", HasDefault: true, Default: float64(10)},
		}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		result, err := service.Execute(context.Background(), created.ID, map[string]any{"active": float64(1)})
		if err != nil || len(result.Rows) != 2 || !result.Truncated || result.Rows[0]["name"] != "alpha" {
			t.Fatalf("result=%+v err=%v", result, err)
		}
	}
	for _, params := range []map[string]any{
		{}, {"active": "1"}, {"active": float64(1), "extra": "x"}, {"active": []any{1}},
	} {
		if _, err := service.Execute(context.Background(), created.ID, params); err == nil {
			t.Fatalf("expected invalid params: %+v", params)
		}
	}
	_ = external
}

func TestQueryRejectsInjectionMultipleStatementsAndDuplicateColumns(t *testing.T) {
	_, service, _ := setup(t)
	for _, sql := range []string{
		"DELETE FROM records", "SELECT 1; DELETE FROM records", "SELECT * FROM records WHERE id = :id",
		"WITH x AS (DELETE FROM records RETURNING *) SELECT * FROM x",
	} {
		_, err := service.Create(querymodule.WriteRequest{Name: "bad", DataSourceID: 1, SQL: sql, ParamSchema: map[string]querymodule.Parameter{}})
		if err == nil {
			t.Fatalf("expected rejection for %q", sql)
		}
		var validation *querymodule.ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("expected query validation error for %q, got %T: %v", sql, err, err)
		}
	}
	view, err := service.Create(querymodule.WriteRequest{Name: "duplicate", DataSourceID: 1, SQL: "SELECT 1 AS x, 2 AS x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(context.Background(), view.ID, nil); err == nil {
		t.Fatal("expected duplicate column error")
	}
	valid, err := service.Create(querymodule.WriteRequest{Name: "literal", DataSourceID: 1, SQL: "SELECT ':not_a_param' AS value, 1; "})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Execute(context.Background(), valid.ID, nil)
	if err != nil || result.Rows[0]["value"] != ":not_a_param" {
		t.Fatalf("literal parsing failed: %+v %v", result, err)
	}
}

func TestQueryReadOnlyAndTimeout(t *testing.T) {
	_, service, _ := setup(t)
	view, err := service.Create(querymodule.WriteRequest{Name: "readonly", DataSourceID: 1, SQL: "SELECT count(*) AS count FROM records"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := service.Execute(context.Background(), view.ID, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := service.Create(querymodule.WriteRequest{Name: "write", DataSourceID: 1, SQL: "WITH x AS (DELETE FROM records RETURNING *) SELECT * FROM x"}); err == nil {
		t.Fatal("WITH write operation should be rejected")
	}

	db, _, _ := setup(t)
	registry, err := datasource.NewDriverRegistry(&contextDriver{})
	if err != nil {
		t.Fatal(err)
	}
	fast, err := querymodule.NewService(db, querymodule.ServiceOptions{DriverRegistry: registry, Timeout: 5 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	source := datasource.DataSource{Name: "timeout", Driver: "context-timeout", DSN: "test", Enabled: true}
	if err := db.Create(&source).Error; err != nil {
		t.Fatal(err)
	}
	slow, err := fast.Create(querymodule.WriteRequest{Name: "slow", DataSourceID: source.ID, SQL: "SELECT 1 AS id"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fast.Execute(context.Background(), slow.ID, nil); err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestQuerySourceCannotBeDeletedWhileReferenced(t *testing.T) {
	db, _, _ := setup(t)
	registry := mustRegistry(t)
	queryService, err := querymodule.NewService(db, querymodule.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	sourceService, err := datasource.NewService(db, datasource.ServiceOptions{DriverRegistry: registry, SourceUsage: queryService.SourceUsage})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queryService.Create(querymodule.WriteRequest{Name: "used", DataSourceID: 1, SQL: "SELECT 1 AS id"}); err != nil {
		t.Fatal(err)
	}
	if err := sourceService.Delete(1); err == nil {
		t.Fatal("referenced source should not be deleted")
	}
	disabled, err := sourceService.Update(1, datasource.WriteRequest{Name: "external", Driver: "sqlite", Enabled: boolPointer(false)})
	if err != nil || disabled.Enabled {
		t.Fatalf("disable source: %+v %v", disabled, err)
	}
	if _, err := queryService.Execute(context.Background(), 1, nil); err == nil {
		t.Fatal("disabled source should reject execution")
	}
}

func boolPointer(value bool) *bool { return &value }

type contextDriver struct{}

func (*contextDriver) ID() string { return "context-timeout" }
func (*contextDriver) Info() drivercontract.DriverInfo {
	return drivercontract.DriverInfo{ID: "context-timeout", Name: "Timeout test"}
}
func (*contextDriver) ValidateDSN(string) error { return nil }
func (*contextDriver) Open(ctx context.Context, _ string) (*sql.DB, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}
func (*contextDriver) OpenReadOnly(ctx context.Context, _ string) (drivercontract.ReadOnlySession, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

type legacyDriver struct{}

func (*legacyDriver) ID() string { return "legacy" }
func (*legacyDriver) Info() drivercontract.DriverInfo {
	return drivercontract.DriverInfo{ID: "legacy", Name: "Legacy"}
}
func (*legacyDriver) ValidateDSN(string) error { return nil }
func (*legacyDriver) Open(ctx context.Context, _ string) (*sql.DB, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestQueryRejectsDriverWithoutReadOnlySupport(t *testing.T) {
	db, _, _ := setup(t)
	registry, err := datasource.NewDriverRegistry(&legacyDriver{})
	if err != nil {
		t.Fatal(err)
	}
	service, err := querymodule.NewService(db, querymodule.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	source := datasource.DataSource{Name: "legacy", Driver: "legacy", DSN: "test", Enabled: true}
	if err := db.Create(&source).Error; err != nil {
		t.Fatal(err)
	}
	view, err := service.Create(querymodule.WriteRequest{Name: "legacy", DataSourceID: source.ID, SQL: "SELECT 1 AS id"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Execute(context.Background(), view.ID, nil)
	var validation *querymodule.ValidationError
	if !errors.As(err, &validation) || !strings.Contains(err.Error(), "不支持安全只读执行") {
		t.Fatalf("expected read-only validation error, got %v", err)
	}
}

func TestQueryAPIRejectsWriteAsBadRequest(t *testing.T) {
	db, _, _ := setup(t)
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(testIdentity())
	module, err := querymodule.NewModule(db, querymodule.ServiceOptions{DriverRegistry: mustRegistry(t)})
	if err != nil {
		t.Fatal(err)
	}
	if err := module.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/queries", strings.NewReader(`{"name":"write","data_source_id":1,"sql":"DELETE FROM records","param_schema":{}}`))
	request.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"invalid_request"`) {
		t.Fatalf("response=%d %s", response.Code, response.Body.String())
	}
}

func TestQueryAPIDoesNotLeakDSN(t *testing.T) {
	db, service, dsn := setup(t)
	view, err := service.Create(querymodule.WriteRequest{Name: "api", DataSourceID: 1, SQL: "SELECT 1 AS id"})
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(testIdentity())
	module, err := querymodule.NewModule(db, querymodule.ServiceOptions{DriverRegistry: mustRegistry(t)})
	if err != nil {
		t.Fatal(err)
	}
	if err := module.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/queries", "/api/queries/1"} {
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != 200 || strings.Contains(response.Body.String(), dsn) {
			t.Fatalf("response=%d %s", response.Code, response.Body.String())
		}
	}
	_ = view
}

func testIdentity() gin.HandlerFunc {
	return func(c *gin.Context) {
		identity := auth.Identity{UserID: 1}
		for _, permission := range auth.PermissionCatalog {
			identity.Grants = append(identity.Grants, auth.Grant{Code: permission.Code})
		}
		c.Set(auth.ContextIdentity, identity)
		c.Next()
	}
}

func mustRegistry(t *testing.T) *datasource.DriverRegistry {
	t.Helper()
	registry, err := datasourcebuiltins.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func TestQuerySchemaContract(t *testing.T) {
	db, _, _ := setup(t)
	columns, err := db.Migrator().ColumnTypes(&querymodule.Definition{})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, column := range columns {
		names = append(names, column.Name())
	}
	data, _ := json.Marshal(names)
	want := `["id","name","description","data_source_id","sql","param_schema","enabled","created_at","updated_at"]`
	if string(data) != want {
		t.Fatalf("columns=%s want=%s", data, want)
	}
}
