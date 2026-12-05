package workspace_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/app"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/product"
	"github.com/go-tab/go-tab/backend/workspace"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupWorkspace(t *testing.T) (*gorm.DB, *gin.Engine, *auth.Service) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := database.OpenSQLite(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(db, product.SchemaSet()); err != nil {
		t.Fatal(err)
	}
	authModule, _ := auth.NewModule(db, auth.Options{})
	if err := authModule.Service().BootstrapAdmin("admin", "correct-horse-battery"); err != nil {
		t.Fatal(err)
	}
	workspaceModule, err := workspace.NewModule(db)
	if err != nil {
		t.Fatal(err)
	}
	application, err := app.New(app.Options{Engine: gin.New(), Middleware: []gin.HandlerFunc{authModule.Middleware("/api/auth/login")}, Modules: []app.Module{authModule, workspaceModule}})
	if err != nil {
		t.Fatal(err)
	}
	return db, application.Engine, authModule.Service()
}

func TestRecordUpsertLimitsAndIsolatesUsers(t *testing.T) {
	db, _, _ := setupWorkspace(t)
	service, err := workspace.NewService(db, workspace.Options{Now: func() time.Time { return time.Date(2026, 11, 30, 1, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 22; index++ {
		if _, err := service.Record(1, workspace.RecordRequest{Path: fmt.Sprintf("/page-%d", index), Title: fmt.Sprintf("页面 %d", index)}); err != nil {
			t.Fatal(err)
		}
	}
	items, err := service.List(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != workspace.RecentVisitLimit || items[0].Path != "/page-21" || items[19].Path != "/page-2" {
		t.Fatalf("最近访问排序或数量错误: %+v", items)
	}
	if _, err := service.Record(1, workspace.RecordRequest{Path: "/page-21", Title: "新标题"}); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&workspace.WorkspaceVisit{}).Where("user_id = ? AND path = ?", 1, "/page-21").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("重复路径未合并: count=%d err=%v", count, err)
	}
	other, _ := service.List(2)
	if len(other) != 0 {
		t.Fatal("最近访问未按用户隔离")
	}
	if err := service.Clear(1); err != nil {
		t.Fatal(err)
	}
	items, _ = service.List(1)
	if len(items) != 0 {
		t.Fatal("清空最近访问失败")
	}
}

func TestRecordRejectsUnsafeMetadata(t *testing.T) {
	db, _, _ := setupWorkspace(t)
	service, _ := workspace.NewService(db, workspace.Options{})
	for _, path := range []string{"", "relative", "//example.com/x", "/x?token=secret", "/x#fragment", "/x\\y", "/x\n", "/" + string(make([]byte, 513))} {
		if _, err := service.Record(1, workspace.RecordRequest{Path: path, Title: "标题"}); !errors.Is(err, workspace.ErrInvalidPath) {
			t.Errorf("路径 %q 应被拒绝, err=%v", path, err)
		}
	}
	for _, title := range []string{"", "   "} {
		if _, err := service.Record(1, workspace.RecordRequest{Path: "/queries", Title: title}); !errors.Is(err, workspace.ErrInvalidTitle) {
			t.Errorf("标题 %q 应被拒绝, err=%v", title, err)
		}
	}
}

func TestWorkspaceAPIRequiresPermissionAndScopesIdentity(t *testing.T) {
	db, engine, service := setupWorkspace(t)
	adminToken, _, err := service.Login("admin", "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	viewerRole := auth.Role{Code: "viewer", Name: "只读用户"}
	if err := db.Create(&viewerRole).Error; err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-horse-battery"), bcrypt.DefaultCost)
	viewer := auth.User{Username: "viewer", DisplayName: "只读用户", PasswordHash: string(hash), Enabled: true}
	if err := db.Create(&viewer).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&auth.UserRole{UserID: viewer.ID, RoleID: viewerRole.ID}).Error; err != nil {
		t.Fatal(err)
	}
	viewerToken, _, err := service.Login("viewer", "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	response := call(t, engine, http.MethodGet, "/api/workspace/visits", viewerToken, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("无权限用户应返回 403, got %d", response.Code)
	}
	response = call(t, engine, http.MethodPost, "/api/workspace/visits", adminToken, map[string]string{"path": "/queries", "title": "查询"})
	if response.Code != http.StatusOK {
		t.Fatalf("记录访问失败: %d %s", response.Code, response.Body.String())
	}
	response = call(t, engine, http.MethodGet, "/api/workspace/visits", adminToken, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("读取访问失败: %d %s", response.Code, response.Body.String())
	}
	var result struct {
		Items []workspace.WorkspaceVisit `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || len(result.Items) != 1 || result.Items[0].UserID != 1 {
		t.Fatalf("响应错误: %+v err=%v", result, err)
	}
	response = call(t, engine, http.MethodPost, "/api/workspace/visits", "", map[string]string{"path": "/queries", "title": "查询"})
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("匿名请求应返回 401, got %d", response.Code)
	}
	response = call(t, engine, http.MethodDelete, "/api/workspace/visits", adminToken, nil)
	if response.Code != http.StatusNoContent {
		t.Fatalf("清空访问失败: %d %s", response.Code, response.Body.String())
	}
}

func call(t *testing.T, engine *gin.Engine, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	return response
}
