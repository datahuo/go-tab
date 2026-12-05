package datasource_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	datasourcebuiltins "github.com/go-tab/go-tab/backend/datasource/drivers/builtins"
	"github.com/go-tab/go-tab/backend/product"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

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

type logWriter struct{ buffer *bytes.Buffer }

func (w logWriter) Printf(format string, args ...interface{}) {
	_, _ = fmt.Fprintf(w.buffer, format, args...)
}

func TestDataSourceSchemaContract(t *testing.T) {
	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeDB(db))
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	columns, err := db.Migrator().ColumnTypes(&datasource.DataSource{})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, column := range columns {
		names = append(names, column.Name())
	}
	sort.Strings(names)
	want := []string{"created_at", "description", "driver", "dsn", "enabled", "id", "name", "updated_at"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("columns = %v, want %v", names, want)
	}
	indexes, err := db.Migrator().GetIndexes(&datasource.DataSource{})
	if err != nil {
		t.Fatal(err)
	}
	var indexNames []string
	for _, index := range indexes {
		indexNames = append(indexNames, index.Name())
	}
	sort.Strings(indexNames)
	if !reflect.DeepEqual(indexNames, []string{"idx_data_sources_driver", "idx_data_sources_name"}) {
		t.Fatalf("indexes = %v", indexNames)
	}
}

func TestServiceCRUDConnectionAndCredentialRedaction(t *testing.T) {
	db, dsn := newTestDB(t)
	registry, err := datasourcebuiltins.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	db = db.Session(&gorm.Session{Logger: logger.New(logWriter{buffer: &logs}, logger.Config{SlowThreshold: 0, LogLevel: logger.Info})})
	service, err := datasource.NewService(db, datasource.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	enabled := true
	created, err := service.Create(datasource.WriteRequest{
		Name: "  本地 SQLite  ", Description: " 外部库 ", Driver: "sqlite", DSN: dsn, Enabled: &enabled,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "本地 SQLite" || created.Description != "外部库" || !created.Enabled {
		t.Fatalf("unexpected view: %+v", created)
	}
	body, err := json.Marshal(created)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "dsn") || strings.Contains(string(body), dsn) {
		t.Fatalf("DSN leaked in response: %s", body)
	}
	if _, err := service.Create(datasource.WriteRequest{Name: created.Name, Driver: "sqlite", DSN: dsn}); !errors.Is(err, datasource.ErrConflict) {
		t.Fatalf("duplicate error = %v", err)
	}
	items, err := service.List("sqlite")
	if err != nil || len(items) != 1 {
		t.Fatalf("List = %+v, %v", items, err)
	}
	result, err := service.Test(context.Background(), created.ID)
	if err != nil || result.Status != "ok" || result.Driver != "sqlite" {
		t.Fatalf("Test = %+v, %v", result, err)
	}
	disabled := false
	updated, err := service.Update(created.ID, datasource.WriteRequest{
		Name: "更新数据源", Driver: "sqlite", DSN: "", Enabled: &disabled,
	})
	if err != nil || updated.Enabled {
		t.Fatalf("Update = %+v, %v", updated, err)
	}
	if _, err := service.Test(context.Background(), created.ID); err == nil {
		t.Fatal("disabled data source connection test should fail")
	}
	if err := service.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(created.ID); !errors.Is(err, datasource.ErrNotFound) {
		t.Fatalf("Get deleted error = %v", err)
	}
	if strings.Contains(logs.String(), dsn) || strings.Contains(logs.String(), `"dsn"`) {
		t.Fatalf("DSN leaked in logs: %s", logs.String())
	}
}

func TestModuleAPIRedactsDSNAndConnectionErrors(t *testing.T) {
	db, dsn := newTestDB(t)
	registry, err := datasourcebuiltins.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	module, err := datasource.NewModule(db, datasource.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(testIdentity())
	if err := module.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(datasource.WriteRequest{Name: "API SQLite", Driver: "sqlite", DSN: dsn})
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/data-sources", bytes.NewReader(payload)))
	if response.Code != http.StatusCreated || strings.Contains(response.Body.String(), dsn) || strings.Contains(response.Body.String(), "dsn") {
		t.Fatalf("create response = %d %s", response.Code, response.Body.String())
	}
	var created datasource.View
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodGet, "/api/data-source-drivers", http.StatusOK},
		{http.MethodGet, "/api/data-sources?driver=sqlite", http.StatusOK},
		{http.MethodGet, "/api/data-sources/not-a-number", http.StatusBadRequest},
		{http.MethodGet, "/api/data-sources/999", http.StatusNotFound},
		{http.MethodPost, "/api/data-sources", http.StatusBadRequest},
		{http.MethodPost, "/api/data-sources/1/test", http.StatusOK},
		{http.MethodDelete, "/api/data-sources/1", http.StatusNoContent},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(`{`))
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status/body = %d %s, want %d", response.Code, response.Body.String(), test.status)
			}
			if strings.Contains(response.Body.String(), dsn) {
				t.Fatal("DSN leaked in API response")
			}
		})
	}

	corrupt := filepath.Join(t.TempDir(), "corrupt.db")
	if err := os.WriteFile(corrupt, []byte("not a sqlite database"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad, err := datasource.NewService(db, datasource.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	view, err := bad.Create(datasource.WriteRequest{Name: "损坏库", Driver: "sqlite", DSN: corrupt})
	if err != nil {
		t.Fatal(err)
	}
	badEngine := gin.New()
	badEngine.Use(testIdentity())
	badModule, err := datasource.NewModule(db, datasource.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	if err := badModule.RegisterRoutes(badEngine); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	badEngine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/data-sources/%d/test", view.ID), nil))
	if response.Code != http.StatusBadGateway || strings.Contains(response.Body.String(), corrupt) {
		t.Fatalf("connection error leaked details: %d %s", response.Code, response.Body.String())
	}
	if _, err := bad.Test(context.Background(), view.ID); !errors.Is(err, datasource.ErrConnectionFailed) {
		t.Fatalf("Test corrupt error = %v", err)
	}
}

func TestServiceStructuredConnectionAndDriverSwitch(t *testing.T) {
	db, dsn := newTestDB(t)
	registry, err := datasourcebuiltins.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	service, err := datasource.NewService(db, datasource.ServiceOptions{DriverRegistry: registry})
	if err != nil {
		t.Fatal(err)
	}
	created, err := service.Create(datasource.WriteRequest{
		Name: "结构化 SQLite", Driver: "sqlite", Connection: &datasource.Connection{SQLitePath: dsn},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Update(created.ID, datasource.WriteRequest{
		Name: created.Name, Driver: "sqlite", Connection: &datasource.Connection{},
	}); err != nil {
		t.Fatalf("空连接应保留原值: %v", err)
	}
	if _, err := service.Update(created.ID, datasource.WriteRequest{
		Name: created.Name, Driver: "mysql", Connection: &datasource.Connection{},
	}); err == nil {
		t.Fatal("切换驱动必须重新提供连接信息")
	}
	mysqlView, err := service.Create(datasource.WriteRequest{
		Name: "结构化 MySQL", Driver: "mysql", Connection: &datasource.Connection{
			Host: "127.0.0.1", Port: 3306, Database: "go_tab_test", Username: "go_tab", Password: "not-returned",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Update(mysqlView.ID, datasource.WriteRequest{
		Name: mysqlView.Name, Driver: "mysql", Connection: &datasource.Connection{},
	}); err != nil {
		t.Fatalf("MySQL 空密码应保留原值: %v", err)
	}
	if _, err := service.Create(datasource.WriteRequest{
		Name: "冲突输入", Driver: "sqlite", DSN: dsn, Connection: &datasource.Connection{SQLitePath: dsn},
	}); err == nil {
		t.Fatal("dsn 与 connection 不能同时提供")
	}
	items, err := service.List("")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(items)
	if strings.Contains(string(body), "not-returned") || strings.Contains(string(body), "dsn") || strings.Contains(string(body), "password") {
		t.Fatalf("结构化凭据泄露: %s", body)
	}
	drivers := service.Drivers()
	if len(drivers) != 2 || !drivers[0].SupportsCatalog || !drivers[1].SupportsCatalog {
		t.Fatalf("unexpected drivers: %+v", drivers)
	}
}

func newTestDB(t *testing.T) (*gorm.DB, string) {
	t.Helper()
	externalPath := filepath.Join(t.TempDir(), "external-secret-marker.db")
	external, err := database.OpenSQLite(externalPath)
	if err != nil {
		t.Fatal(err)
	}
	externalSQL, err := external.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := externalSQL.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	return db, externalPath
}

func closeDB(db *gorm.DB) func() {
	return func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
}
