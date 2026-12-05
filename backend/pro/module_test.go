package pro

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"gorm.io/gorm"
)

func TestModulePermissionsAndCRUD(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := openProTestDB(t)
	if err := db.AutoMigrate(&SavedView{}); err != nil {
		t.Fatal(err)
	}
	module, err := NewModule(db)
	if err != nil {
		t.Fatal(err)
	}
	reader := &auth.Identity{Grants: []auth.Grant{{Code: PermissionRead}}}
	writer := &auth.Identity{Grants: []auth.Grant{{Code: PermissionRead}, {Code: PermissionWrite}}}
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		switch c.GetHeader("X-Test-Identity") {
		case "reader":
			c.Set(auth.ContextIdentity, *reader)
		case "writer":
			c.Set(auth.ContextIdentity, *writer)
		}
		c.Next()
	})
	if err := module.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}

	request := func(method, path, body, identity string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Identity", identity)
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, req)
		return recorder
	}

	if got := request(http.MethodGet, "/api/pro/saved-views", "", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d", got)
	}
	if got := request(http.MethodPost, "/api/pro/saved-views", `{}`, "reader").Code; got != http.StatusForbidden {
		t.Fatalf("reader write status = %d", got)
	}
	valid := `{"name":"  运营视图  ","description":"示例","board_id":"pro-operations","config": {"title":"就绪度"}}`
	created := request(http.MethodPost, "/api/pro/saved-views", valid, "writer")
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d; body = %s", created.Code, created.Body.String())
	}
	var view SavedView
	if err := json.Unmarshal(created.Body.Bytes(), &view); err != nil || view.ID == 0 || view.Name != "运营视图" {
		t.Fatalf("created view = %+v, %v", view, err)
	}
	if got := request(http.MethodPost, "/api/pro/saved-views", valid, "writer").Code; got != http.StatusConflict {
		t.Fatalf("duplicate status = %d", got)
	}
	for _, body := range []string{`{`, `{}`, `{"name":"x","board_id":"b","config":null}`, `{"name":"x","board_id":"b","config":[]}`} {
		if got := request(http.MethodPost, "/api/pro/saved-views", body, "writer").Code; got != http.StatusBadRequest {
			t.Fatalf("invalid body %s status = %d", body, got)
		}
	}
	listed := request(http.MethodGet, "/api/pro/saved-views", "", "reader")
	if listed.Code != http.StatusOK || !bytes.Contains(listed.Body.Bytes(), []byte(`"name":"运营视图"`)) {
		t.Fatalf("list status = %d; body = %s", listed.Code, listed.Body.String())
	}
	if got := request(http.MethodDelete, "/api/pro/saved-views/0", "", "writer").Code; got != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d", got)
	}
	if got := request(http.MethodDelete, "/api/pro/saved-views/999", "", "writer").Code; got != http.StatusNotFound {
		t.Fatalf("missing id status = %d", got)
	}
	path := "/api/pro/saved-views/" + strconv.FormatUint(uint64(view.ID), 10)
	if got := request(http.MethodDelete, path, "", "writer").Code; got != http.StatusNoContent {
		t.Fatalf("delete status = %d; path = %s", got, path)
	}
}

func TestModuleHidesInternalErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := openProTestDB(t)
	module, err := NewModule(db)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := module.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set(auth.ContextIdentity, auth.Identity{Grants: []auth.Grant{{Code: PermissionRead}}})
	module.list(ctx)
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "no such table") {
		t.Fatalf("status = %d; body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Body.String() != `{"code":"internal_error","message":"internal_error"}` {
		t.Fatalf("unexpected error body = %s", recorder.Body.String())
	}
}

func TestModuleRejectsMissingDatabase(t *testing.T) {
	var db *gorm.DB
	if _, err := NewModule(db); err == nil {
		t.Fatal("nil database was accepted")
	}
	if err := (&Module{}).RegisterRoutes(nil); err == nil {
		t.Fatal("nil engine was accepted")
	}
}
