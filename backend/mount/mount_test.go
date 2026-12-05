package mount

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/mount/enginecontract"
	"github.com/go-tab/go-tab/backend/mount/engines/antd"
	"github.com/go-tab/go-tab/backend/mount/engines/vtable"
	"gorm.io/gorm"
)

func TestNormalizeConfigKeepsEnginesSeparate(t *testing.T) {
	registry := newTestEngineRegistry(t)
	t.Run("antd defaults", func(t *testing.T) {
		raw, err := registry.NormalizeConfig(antd.ID, json.RawMessage(`{
			"columns":[{"field":"name","title":"名称","width":180,"format":"text"}]
		}`))
		if err != nil {
			t.Fatal(err)
		}
		var config antd.Config
		if err := json.Unmarshal(raw, &config); err != nil {
			t.Fatal(err)
		}
		if config.PageSize != 20 || config.Size != "middle" || len(config.Columns) != 1 || config.Columns[0].Align != "left" {
			t.Fatalf("unexpected normalized config: %+v", config)
		}
	})

	t.Run("vtable defaults", func(t *testing.T) {
		raw, err := registry.NormalizeConfig(vtable.ID, json.RawMessage(`{
			"columns":[{"field":"name"}],"frozen_columns":1
		}`))
		if err != nil {
			t.Fatal(err)
		}
		var config vtable.Config
		if err := json.Unmarshal(raw, &config); err != nil {
			t.Fatal(err)
		}
		if config.RowHeight != 36 || config.Theme != "light" || config.Columns[0].Title != "name" {
			t.Fatalf("unexpected normalized config: %+v", config)
		}
	})

	for _, test := range []struct {
		name   string
		engine string
		raw    string
	}{
		{name: "vtable key rejected by antd", engine: antd.ID, raw: `{"frozen_columns":1}`},
		{name: "antd key rejected by vtable", engine: vtable.ID, raw: `{"page_size":20}`},
		{name: "duplicate column", engine: antd.ID, raw: `{"columns":[{"field":"id"},{"field":"id"}]}`},
		{name: "invalid vtable frozen count", engine: vtable.ID, raw: `{"columns":[{"field":"id"}],"frozen_columns":2}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := registry.NormalizeConfig(test.engine, json.RawMessage(test.raw)); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestServiceAcceptsCustomEngineWithoutCoreChanges(t *testing.T) {
	service, _ := newTestService(t, 100)
	custom := stubEngine{
		info: EngineInfo{ID: "custom-list", Name: "Custom List", Description: "测试扩展"},
		normalize: func(raw json.RawMessage) (json.RawMessage, error) {
			var config struct {
				Columns []enginecontract.Column `json:"columns"`
				Accent  string                  `json:"accent"`
			}
			if err := enginecontract.DecodeStrict(raw, &config); err != nil {
				return nil, err
			}
			if config.Accent == "" {
				config.Accent = "blue"
			}
			return json.Marshal(config)
		},
	}
	if err := service.registry.Register(custom); err != nil {
		t.Fatal(err)
	}
	view, err := service.Create(WriteRequest{
		Name:   "自定义引擎挂载",
		Engine: custom.ID(),
		SQL:    "SELECT 1 AS id",
		Config: json.RawMessage(`{"accent":"green"}`),
	})
	if err != nil {
		t.Fatalf("custom engine Create failed: %v", err)
	}
	if !bytes.Contains(view.Config, []byte(`"accent":"green"`)) {
		t.Fatalf("custom normalizer was bypassed: %s", view.Config)
	}
	found := false
	for _, info := range service.Engines() {
		found = found || info.ID == custom.ID()
	}
	if !found {
		t.Fatal("custom engine missing from service catalog")
	}
	items, err := service.List(custom.ID())
	if err != nil || len(items) != 1 || items[0].Engine != custom.ID() {
		t.Fatalf("custom engine List = %+v, %v", items, err)
	}
}

func TestBindNamedParams(t *testing.T) {
	bound, args, err := bindNamedParams("SELECT :id, ':literal', :name, :id", map[string]any{"id": 7, "name": "go-tab"})
	if err != nil {
		t.Fatal(err)
	}
	if bound != "SELECT ?, ':literal', ?, ?" || len(args) != 3 || args[0] != 7 || args[1] != "go-tab" || args[2] != 7 {
		t.Fatalf("unexpected binding: %s %#v", bound, args)
	}
	if _, _, err := bindNamedParams("SELECT :missing", nil); err == nil {
		t.Fatal("expected missing parameter error")
	}
	// 引号内的已声明参数不会被绑定，必须显式报错而不是静默返回字面量。
	if _, _, err := bindNamedParams("SELECT ':id' AS v", map[string]any{"id": 7}); err == nil {
		t.Fatal("expected quoted parameter error")
	}
	if _, _, err := bindNamedParams(`SELECT ":id" AS v`, map[string]any{"id": 7}); err == nil {
		t.Fatal("expected double quoted parameter error")
	}
	// 未声明的 :name 仍按普通字面量保留，不影响既有 SQL。
	if bound, _, err := bindNamedParams("SELECT ':literal' AS v", map[string]any{"id": 7}); err != nil || bound != "SELECT ':literal' AS v" {
		t.Fatalf("undeclared literal binding = %s, %v", bound, err)
	}
}

func TestNormalizeSQL(t *testing.T) {
	for _, test := range []struct {
		name string
		sql  string
	}{
		{name: "select", sql: " SELECT * FROM data_mounts; "},
		{name: "cte", sql: "WITH x AS (SELECT 1 AS id) SELECT * FROM x"},
		{name: "multiple cte", sql: "WITH x AS (SELECT 1 AS id), y AS (SELECT * FROM x) SELECT * FROM y"},
		{name: "comment and replace function", sql: "/* heading */ SELECT replace(name, ';', '') FROM data_mounts -- tail"},
		{name: "quoted semicolon", sql: "SELECT 'a;b' AS value"},
		{name: "trailing semicolon and line comment", sql: "SELECT 1 AS marker;\n-- tail note\n"},
		{name: "trailing semicolon and block comment", sql: "SELECT 1 AS marker; /* tail */ "},
		{name: "mysql hash comment", sql: "# leading note\nSELECT 1 AS marker -- tail"},
		{name: "hash comment before semicolon", sql: "SELECT 1 AS marker # note\n;"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := normalizeSQL(test.sql); err != nil {
				t.Fatalf("normalizeSQL() error = %v", err)
			}
		})
	}

	for _, test := range []struct {
		name string
		sql  string
	}{
		{name: "empty", sql: " "},
		{name: "write", sql: "DELETE FROM data_mounts"},
		{name: "cte write", sql: "WITH x AS (SELECT 1) DELETE FROM data_mounts"},
		{name: "multiple statements", sql: "SELECT 1; SELECT 2"},
		{name: "unclosed string", sql: "SELECT 'oops"},
		{name: "semicolon then statement", sql: "SELECT 1;\n-- note\nSELECT 2"},
		{name: "template placeholder", sql: "SELECT '${para.year}' AS y"},
		{name: "comment only", sql: "-- nothing here\n# still nothing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := normalizeSQL(test.sql); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestServiceCRUDAndQuery(t *testing.T) {
	service, db := newTestService(t, 2)
	request := WriteRequest{
		Name:        "  订单列表  ",
		Description: "  查询订单  ",
		Engine:      antd.ID,
		SQL:         "SELECT :floor AS floor_value, id, name FROM data_mounts WHERE id >= :floor ORDER BY id;",
		Params:      map[string]any{"floor": float64(1)},
		Config:      json.RawMessage(`{"columns":[{"field":"id","title":"ID"},{"field":"name","title":"名称"}]}`),
	}
	created, err := service.Create(request)
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "订单列表" || created.Description != "查询订单" || created.Config == nil {
		t.Fatalf("unexpected view: %+v", created)
	}
	for i := 0; i < 2; i++ {
		if _, err := service.Create(WriteRequest{
			Name:   "额外挂载 " + string(rune('A'+i)),
			Engine: vtable.ID,
			SQL:    "SELECT 1 AS id",
			Config: json.RawMessage(`{}`),
		}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := service.Create(request); !errors.Is(err, ErrConflict) {
		t.Fatalf("Create duplicate error = %v, want ErrConflict", err)
	}
	antdViews, err := service.List(antd.ID)
	if err != nil || len(antdViews) != 1 {
		t.Fatalf("List(antd) = %+v, %v", antdViews, err)
	}

	result, err := service.Query(created.ID, map[string]any{"floor": float64(0)})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || len(result.Rows) != 2 || len(result.Columns) != 3 {
		t.Fatalf("unexpected query result: %+v", result)
	}
	if result.Rows[0]["floor_value"] != float64(0) || result.Rows[0]["name"] != "订单列表" {
		t.Fatalf("named parameter or row value missing: %+v", result.Rows[0])
	}

	// 查询结束后必须恢复连接写入能力。
	if _, err := service.Create(WriteRequest{Name: "查询后写入", Engine: vtable.ID, SQL: "SELECT 1"}); err != nil {
		t.Fatalf("write after query failed: %v", err)
	}

	request.Name = "更新后的订单列表"
	request.Engine = vtable.ID
	request.Config = json.RawMessage(`{"columns":[{"field":"id"}],"frozen_columns":1,"theme":"dark"}`)
	updated, err := service.Update(created.ID, request)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != request.Name || updated.Engine != vtable.ID || !bytes.Contains(updated.Config, []byte(`"theme":"dark"`)) {
		t.Fatalf("unexpected updated view: %+v", updated)
	}

	if err := service.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get deleted error = %v, want ErrNotFound", err)
	}
	if err := service.Delete(created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete deleted error = %v, want ErrNotFound", err)
	}

	// 直接篡改存储内容也不能绕过执行期间的只读保护。
	if err := db.Model(&DataMount{}).Where("id = ?", created.ID).Update("sql", "SELECT 1").Error; err != nil {
		t.Fatalf("database remained read-only: %v", err)
	}
}

func TestModuleAPI(t *testing.T) {
	service, _ := newTestService(t, 100)
	if _, err := service.Create(WriteRequest{
		Name:   "API 挂载",
		Engine: vtable.ID,
		SQL:    "WITH x AS (SELECT 7 AS id) SELECT * FROM x",
		Config: json.RawMessage(`{"columns":[{"field":"id"}]}`),
	}); err != nil {
		t.Fatal(err)
	}
	module, err := NewModule(service.db, ServiceOptions{MaxRows: 100, EngineRegistry: service.registry})
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		identity := auth.Identity{UserID: 1}
		for _, permission := range auth.PermissionCatalog {
			identity.Grants = append(identity.Grants, auth.Grant{Code: permission.Code})
		}
		c.Set(auth.ContextIdentity, identity)
		c.Next()
	})
	if err := module.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		method string
		path   string
		body   string
		status int
	}{
		{method: http.MethodGet, path: "/api/mount-engines", status: http.StatusOK},
		{method: http.MethodGet, path: "/api/mounts?engine=vtable", status: http.StatusOK},
		{method: http.MethodGet, path: "/api/mounts/not-a-number", status: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/mounts/999", status: http.StatusNotFound},
		{method: http.MethodPost, path: "/api/mounts", body: `{`, status: http.StatusBadRequest},
		{method: http.MethodPost, path: "/api/mounts", body: `{"name":"x","engine":"antd-table","sql":"DELETE FROM data_mounts"}`, status: http.StatusBadRequest},
		{method: http.MethodPost, path: "/api/mounts/1/query", body: `{}`, status: http.StatusOK},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, bytes.NewBufferString(test.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.status, response.Body.String())
			}
		})
	}

	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/mounts/not-a-number", nil))
	var errorResponse map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &errorResponse); err != nil {
		t.Fatal(err)
	}
	if errorResponse["code"] != "invalid_request" || errorResponse["message"] == nil || errorResponse["error"] != nil {
		t.Fatalf("unexpected error contract: %#v", errorResponse)
	}

	response = httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/mounts/1/query", bytes.NewBufferString(`{}`)))
	var result QueryResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 1 || result.Rows[0]["id"] != float64(7) {
		t.Fatalf("unexpected API query result: %+v", result)
	}
}

func newTestEngineRegistry(t *testing.T) *EngineRegistry {
	t.Helper()
	registry, err := NewEngineRegistry(antd.New(), vtable.New())
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func newTestService(t *testing.T, maxRows int) (*Service, *gorm.DB) {
	t.Helper()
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
	service, err := NewService(db, ServiceOptions{MaxRows: maxRows, Timeout: 2_000_000_000, EngineRegistry: newTestEngineRegistry(t)})
	if err != nil {
		t.Fatal(err)
	}
	return service, db
}
