package board_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/app"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/board"
	boardcontent "github.com/go-tab/go-tab/backend/board/content/builtins"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/datasource"
	datasourcebuiltins "github.com/go-tab/go-tab/backend/datasource/drivers/builtins"
	"github.com/go-tab/go-tab/backend/product"
	querymodule "github.com/go-tab/go-tab/backend/query"
	"gorm.io/gorm"
)

func TestBuiltinPackageAndRegistry(t *testing.T) {
	packages, err := boardcontent.Packages()
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) != 1 || packages[0].Manifest.ID != "demo-operations" || packages[0].Manifest.Version != 1 {
		t.Fatalf("unexpected builtin packages: %+v", packages)
	}
	registry, err := boardcontent.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	manifests := registry.Manifests()
	if len(manifests) != 1 || len(manifests[0].Widgets) != 2 || manifests[0].Widgets[0].ID != "revenue" || manifests[0].Widgets[1].ID != "monthly-trend" {
		t.Fatalf("unexpected manifests: %+v", manifests)
	}
	for _, seed := range packages[0].Queries {
		if strings.Contains(seed.SQL, ";") || !strings.Contains(seed.SQL, "9999") {
			t.Fatalf("demo query is not a single read-only sentinel query: %+v", seed)
		}
	}
}

func TestPackageLoaderPreservesYAMLParameterDefaults(t *testing.T) {
	fsys := fstest.MapFS{
		"custom/manifest.yaml": {Data: []byte(`id: custom-board
version: 1
name: 自定义看板
description: 加载器测试
order: 20
required_permission: board.read
widgets:
  - id: value
    type: metric
    title: 数值
    order: 10
    binding:
      query_key: value
      params: {}
`)},
		"custom/queries.yaml": {Data: []byte(`data_source:
  name: custom-content
queries:
  - key: value
    name: custom-board:value
    sql: SELECT :amount AS amount
    param_schema:
      amount:
        type: number
        required: false
        default: 9999
`)},
	}
	pkg, err := board.LoadPackageFS(fsys, "custom")
	if err != nil {
		t.Fatal(err)
	}
	parameter := pkg.Queries[0].ParamSchema["amount"]
	if !parameter.HasDefault || fmt.Sprint(parameter.Default) != "9999" {
		t.Fatalf("YAML default was lost: %+v", parameter)
	}
}

func TestRegistryRejectsAmbiguousManifests(t *testing.T) {
	packages, err := boardcontent.Packages()
	if err != nil {
		t.Fatal(err)
	}
	base := packages[0]
	tests := []struct {
		name   string
		mutate func(*board.Package)
	}{
		{name: "invalid SQL", mutate: func(pkg *board.Package) { pkg.Queries[0].SQL = "DELETE FROM records" }},
		{name: "unknown binding", mutate: func(pkg *board.Package) { pkg.Manifest.Widgets[0].Binding.QueryKey = "missing" }},
		{name: "unknown widget type", mutate: func(pkg *board.Package) { pkg.Manifest.Widgets[0].Type = "chart" }},
		{name: "duplicate widget order", mutate: func(pkg *board.Package) { pkg.Manifest.Widgets[1].Order = pkg.Manifest.Widgets[0].Order }},
		{name: "duplicate query key", mutate: func(pkg *board.Package) {
			pkg.Queries[1].Key = pkg.Queries[0].Key
			pkg.Queries[1].Name = board.QueryName(pkg.Manifest.ID, pkg.Queries[0].Key)
		}},
		{name: "invalid permission", mutate: func(pkg *board.Package) { pkg.Manifest.RequiredPermission = "board" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pkg := base
			pkg.Manifest.Widgets = append([]board.Widget(nil), base.Manifest.Widgets...)
			pkg.Queries = append([]board.SeedQuery(nil), base.Queries...)
			test.mutate(&pkg)
			if _, err := board.NewRegistry(pkg); err == nil {
				t.Fatal("expected invalid package to be rejected")
			}
		})
	}

	duplicate := base
	duplicate.Manifest.Widgets = append([]board.Widget(nil), base.Manifest.Widgets...)
	duplicate.Queries = append([]board.SeedQuery(nil), base.Queries...)
	duplicate.Manifest.Order = base.Manifest.Order
	duplicate.Manifest.ID = "another-board"
	duplicate.DataSource.Name = "another-content"
	for i := range duplicate.Queries {
		duplicate.Queries[i].Name = board.QueryName(duplicate.Manifest.ID, duplicate.Queries[i].Key)
	}
	if _, err := board.NewRegistry(base, duplicate); err == nil || !strings.Contains(err.Error(), "排序重复") {
		t.Fatalf("expected duplicate board order error, got %v", err)
	}
}

func TestInstallInspectApplyRepeatAndConflict(t *testing.T) {
	db, _ := openDatabase(t)
	packages, _ := boardcontent.Packages()
	pkg := packages[0]
	plan, err := board.InspectInstall(db, pkg)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Ready || len(plan.Missing) != 3 || len(plan.Mismatched) != 0 {
		t.Fatalf("unexpected initial plan: %+v", plan)
	}
	var count int64
	if err := db.Model(&datasource.DataSource{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("inspect modified database: count=%d err=%v", count, err)
	}
	plan, err = board.ApplyInstall(db, pkg)
	if err != nil || !plan.Ready {
		t.Fatalf("apply plan=%+v err=%v", plan, err)
	}
	plan, err = board.ApplyInstall(db, pkg)
	if err != nil || !plan.Ready {
		t.Fatalf("repeat plan=%+v err=%v", plan, err)
	}
	if err := db.Model(&querymodule.Definition{}).Where("name = ?", pkg.Queries[0].Name).Update("sql", "SELECT 1 AS amount").Error; err != nil {
		t.Fatal(err)
	}
	plan, err = board.InspectInstall(db, pkg)
	if err != nil || len(plan.Mismatched) != 1 {
		t.Fatalf("expected persisted conflict: plan=%+v err=%v", plan, err)
	}
	if _, err := board.ApplyInstall(db, pkg); err == nil {
		t.Fatal("expected installer to refuse overwriting a conflicting query")
	}
	var definition querymodule.Definition
	if err := db.Where("name = ?", pkg.Queries[0].Name).First(&definition).Error; err != nil || definition.SQL != "SELECT 1 AS amount" {
		t.Fatalf("conflicting query was overwritten: %+v, %v", definition, err)
	}
}

func TestInstallNormalizesParameterDefaultsAndRepeats(t *testing.T) {
	db, _ := openDatabase(t)
	packages, _ := boardcontent.Packages()
	pkg := packages[0]
	pkg.Queries[0].SQL = "SELECT :amount AS amount, :optional AS optional"
	pkg.Queries[0].ParamSchema = map[string]querymodule.Parameter{
		"amount":   {Type: "number", HasDefault: true, Default: int64(9999)},
		"optional": {Type: "null", HasDefault: true, Default: nil},
	}
	for i := 0; i < 2; i++ {
		plan, err := board.ApplyInstall(db, pkg)
		if err != nil || !plan.Ready {
			t.Fatalf("apply %d plan=%+v err=%v", i+1, plan, err)
		}
	}
	var definition querymodule.Definition
	if err := db.Where("name = ?", pkg.Queries[0].Name).First(&definition).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(definition.ParamSchema, `"default":null`) {
		t.Fatalf("explicit null default was lost: %s", definition.ParamSchema)
	}
	var schema map[string]querymodule.Parameter
	if err := json.Unmarshal([]byte(definition.ParamSchema), &schema); err != nil {
		t.Fatal(err)
	}
	if !schema["optional"].HasDefault {
		t.Fatalf("null default flag was lost: %+v", schema)
	}
}

func TestBoardAPIPermissionsAndExecution(t *testing.T) {
	db, engine, adminToken := boardFixture(t)
	packages, _ := boardcontent.Packages()
	pkg := packages[0]
	var revenue querymodule.Definition
	if err := db.Where("name = ?", pkg.Queries[0].Name).First(&revenue).Error; err != nil {
		t.Fatal(err)
	}
	var boardPermission, executePermission auth.Permission
	if err := db.Where("code = ?", "board.read").First(&boardPermission).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("code = ?", "query.execute").First(&executePermission).Error; err != nil {
		t.Fatal(err)
	}

	createRole(t, engine, adminToken, "board-only", []map[string]any{{"permission_id": boardPermission.ID, "resource_type": "", "resource_id": 0}})
	viewerToken := createUser(t, engine, adminToken, "board-viewer", 2)
	createRole(t, engine, adminToken, "board-scoped", []map[string]any{
		{"permission_id": boardPermission.ID, "resource_type": "", "resource_id": 0},
		{"permission_id": executePermission.ID, "resource_type": "query", "resource_id": revenue.ID},
	})
	scopedToken := createUser(t, engine, adminToken, "board-scoped-user", 3)

	response := request(t, engine, http.MethodGet, "/api/boards", "", nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list status=%d body=%s", response.Code, response.Body.String())
	}
	response = request(t, engine, http.MethodGet, "/api/boards", viewerToken, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("viewer list status=%d body=%s", response.Code, response.Body.String())
	}
	var list struct {
		Items []board.Manifest `json:"items"`
	}
	decode(t, response, &list)
	if len(list.Items) != 1 || list.Items[0].ID != pkg.Manifest.ID {
		t.Fatalf("unexpected board list: %+v", list)
	}

	path := "/api/boards/demo-operations/widgets/revenue/execute"
	response = request(t, engine, http.MethodPost, path, viewerToken, map[string]any{"params": map[string]any{}})
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing query permission status=%d body=%s", response.Code, response.Body.String())
	}
	response = request(t, engine, http.MethodPost, path, scopedToken, map[string]any{"params": map[string]any{}})
	if response.Code != http.StatusOK {
		t.Fatalf("scoped execute status=%d body=%s", response.Code, response.Body.String())
	}
	var metric querymodule.Result
	decode(t, response, &metric)
	if len(metric.Rows) != 1 || metric.Rows[0]["amount"] != float64(9999) || metric.Rows[0]["order_count"] != float64(9999) {
		t.Fatalf("unexpected metric: %+v", metric)
	}
	response = request(t, engine, http.MethodPost, "/api/boards/demo-operations/widgets/monthly-trend/execute", scopedToken, map[string]any{"params": map[string]any{}})
	if response.Code != http.StatusForbidden {
		t.Fatalf("out-of-scope table status=%d body=%s", response.Code, response.Body.String())
	}
	response = request(t, engine, http.MethodPost, "/api/boards/demo-operations/widgets/monthly-trend/execute", adminToken, map[string]any{"params": map[string]any{}})
	if response.Code != http.StatusOK {
		t.Fatalf("admin table status=%d body=%s", response.Code, response.Body.String())
	}
	var table querymodule.Result
	decode(t, response, &table)
	if len(table.Rows) != 3 || table.Rows[0]["month"] != "2026-01" || table.Rows[2]["amount"] != float64(9999) {
		t.Fatalf("unexpected table: %+v", table)
	}

	draftPath := "/api/boards/demo-operations/widgets/revenue/draft"
	response = request(t, engine, http.MethodGet, draftPath, "", nil)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous draft status=%d body=%s", response.Code, response.Body.String())
	}
	response = request(t, engine, http.MethodGet, draftPath, viewerToken, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("draft without query permission status=%d body=%s", response.Code, response.Body.String())
	}
	response = request(t, engine, http.MethodGet, draftPath, scopedToken, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("scoped draft status=%d body=%s", response.Code, response.Body.String())
	}
	var draft struct {
		Title        string         `json:"title"`
		SQL          string         `json:"sql"`
		DataSourceID uint           `json:"data_source_id"`
		Params       map[string]any `json:"params"`
		QueryID      uint           `json:"query_id"`
	}
	decode(t, response, &draft)
	if draft.Title != pkg.Manifest.Widgets[0].Title || draft.SQL != revenue.SQL || draft.DataSourceID != revenue.DataSourceID || draft.QueryID != revenue.ID || draft.Params == nil {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	response = request(t, engine, http.MethodGet, "/api/boards/demo-operations/widgets/missing/draft", adminToken, nil)
	if response.Code != http.StatusNotFound {
		t.Fatalf("missing draft status=%d body=%s", response.Code, response.Body.String())
	}
	for _, test := range []struct {
		path string
		body string
		want int
	}{
		{path: "/api/boards/missing", want: http.StatusNotFound},
		{path: path, body: "{", want: http.StatusBadRequest},
		{path: "/api/boards/demo-operations/widgets/missing/execute", body: `{"params":{}}`, want: http.StatusNotFound},
	} {
		response = request(t, engine, http.MethodGet, test.path, adminToken, nil)
		if test.body != "" {
			req := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+adminToken)
			response = httptest.NewRecorder()
			engine.ServeHTTP(response, req)
		}
		if response.Code != test.want {
			t.Fatalf("%s status=%d body=%s, want %d", test.path, response.Code, response.Body.String(), test.want)
		}
	}
}

func openDatabase(t *testing.T) (*gorm.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "board.db")
	db, err := database.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	if err := auth.SyncPermissions(db); err != nil {
		t.Fatal(err)
	}
	return db, path
}

func boardFixture(t *testing.T) (*gorm.DB, *gin.Engine, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, _ := openDatabase(t)
	packages, _ := boardcontent.Packages()
	if _, err := board.ApplyInstall(db, packages[0]); err != nil {
		t.Fatal(err)
	}
	drivers, _ := datasourcebuiltins.NewRegistry()
	queries, err := querymodule.NewModule(db, querymodule.ServiceOptions{DriverRegistry: drivers})
	if err != nil {
		t.Fatal(err)
	}
	registry, _ := boardcontent.NewRegistry()
	boards, err := board.NewModule(registry, queries.Service())
	if err != nil {
		t.Fatal(err)
	}
	authModule, _ := auth.NewModule(db, auth.Options{})
	if err := authModule.Service().BootstrapAdmin("admin", "board-test-password-123"); err != nil {
		t.Fatal(err)
	}
	application, err := app.New(app.Options{
		Engine: gin.New(), Middleware: []gin.HandlerFunc{authModule.Middleware("/api/auth/login")},
		Modules: []app.Module{authModule, boards},
	})
	if err != nil {
		t.Fatal(err)
	}
	return db, application.Engine, login(t, application.Engine, "admin", "board-test-password-123")
}

func createRole(t *testing.T, engine *gin.Engine, token, code string, permissions []map[string]any) {
	t.Helper()
	response := request(t, engine, http.MethodPost, "/api/auth/roles", token, map[string]any{
		"code": code, "name": code, "description": "board test", "permissions": permissions,
	})
	if response.Code != http.StatusCreated {
		t.Fatalf("create role status=%d body=%s", response.Code, response.Body.String())
	}
}

func createUser(t *testing.T, engine *gin.Engine, token, username string, roleID uint) string {
	t.Helper()
	response := request(t, engine, http.MethodPost, "/api/auth/users", token, map[string]any{
		"username": username, "display_name": username, "password": "board-user-password-123", "enabled": true, "role_ids": []uint{roleID},
	})
	if response.Code != http.StatusCreated {
		t.Fatalf("create user status=%d body=%s", response.Code, response.Body.String())
	}
	return login(t, engine, username, "board-user-password-123")
}

func login(t *testing.T, engine *gin.Engine, username, password string) string {
	t.Helper()
	response := request(t, engine, http.MethodPost, "/api/auth/login", "", map[string]any{"username": username, "password": password})
	if response.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", response.Code, response.Body.String())
	}
	var result struct {
		Token string `json:"token"`
	}
	decode(t, response, &result)
	return result.Token
}

func request(t *testing.T, engine *gin.Engine, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	return response
}

func decode(t *testing.T, response *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, response.Body.String())
	}
}
