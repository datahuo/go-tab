package operations_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-tab/go-tab/backend/auth"
	"github.com/go-tab/go-tab/backend/database"
	"github.com/go-tab/go-tab/backend/operations"
	"github.com/go-tab/go-tab/backend/product"
)

func setup(t *testing.T) (*gin.Engine, *operations.Service, string) {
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
	authModule, err := auth.NewModule(db, auth.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := authModule.Service().BootstrapAdmin("admin", "operations-password-123"); err != nil {
		t.Fatal(err)
	}
	service, err := operations.NewService(db, func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	module, err := operations.NewModule(service)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	engine.Use(authModule.Middleware("/api/auth/login"))
	if err := authModule.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if err := module.RegisterRoutes(engine); err != nil {
		t.Fatal(err)
	}
	token, _, err := authModule.Service().Login("admin", "operations-password-123")
	if err != nil {
		t.Fatal(err)
	}
	return engine, service, token
}

func request(engine *gin.Engine, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	return response
}

func TestPublishWithdrawAndAudit(t *testing.T) {
	engine, service, token := setup(t)
	response := request(engine, http.MethodPost, "/api/operations/releases", token, `{"version":"0.2.1","notes":"first"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("publish = %d %s", response.Code, response.Body.String())
	}
	var release operations.Release
	if err := json.Unmarshal(response.Body.Bytes(), &release); err != nil {
		t.Fatal(err)
	}
	if release.Status != operations.ReleaseActive || release.CreatedBy == 0 {
		t.Fatalf("release = %+v", release)
	}
	if response := request(engine, http.MethodPost, "/api/operations/releases", token, `{"version":"0.2.2"}`); response.Code != http.StatusConflict {
		t.Fatalf("second active release = %d", response.Code)
	}
	if response := request(engine, http.MethodPost, "/api/operations/releases/"+itoa(release.ID)+"/withdraw", token, ""); response.Code != http.StatusOK {
		t.Fatalf("withdraw = %d %s", response.Code, response.Body.String())
	}
	if response := request(engine, http.MethodPost, "/api/operations/releases/"+itoa(release.ID)+"/withdraw", token, ""); response.Code != http.StatusConflict {
		t.Fatalf("repeat withdraw = %d", response.Code)
	}
	active, err := service.ActiveRelease()
	if err != nil || active != nil {
		t.Fatalf("active = %+v err=%v", active, err)
	}
	events, err := service.AuditEvents(10)
	if err != nil || len(events) != 2 {
		t.Fatalf("audit = %+v err=%v", events, err)
	}
	if events[0].Action != "release.withdraw" || events[1].Action != "release.publish" || events[0].ActorID == 0 {
		t.Fatalf("audit events = %+v", events)
	}
}

func TestReleaseValidationAndPermissions(t *testing.T) {
	engine, _, token := setup(t)
	for _, body := range []string{`{}`, `{"version":"bad\nversion"}`, `{"version":"` + strings.Repeat("x", 81) + `"}`} {
		if response := request(engine, http.MethodPost, "/api/operations/releases", token, body); response.Code != http.StatusBadRequest {
			t.Fatalf("invalid release = %d %s", response.Code, response.Body.String())
		}
	}
	if response := request(engine, http.MethodGet, "/api/operations/releases", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous = %d", response.Code)
	}
	if response := request(engine, http.MethodGet, "/api/operations/releases", "invalid", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token = %d", response.Code)
	}
}

func TestAuthenticatedUserWithoutOpsPermissionIsForbidden(t *testing.T) {
	engine, _, adminToken := setup(t)
	role := request(engine, http.MethodPost, "/api/auth/roles", adminToken, `{"code":"viewer","name":"查看者","permissions":[]}`)
	if role.Code != http.StatusCreated {
		t.Fatalf("create role = %d %s", role.Code, role.Body.String())
	}
	var createdRole auth.Role
	if err := json.Unmarshal(role.Body.Bytes(), &createdRole); err != nil {
		t.Fatal(err)
	}
	user := request(engine, http.MethodPost, "/api/auth/users", adminToken, `{"username":"viewer","display_name":"查看者","password":"viewer-password-123","role_ids":[`+itoa(createdRole.ID)+`]}`)
	if user.Code != http.StatusCreated {
		t.Fatalf("create user = %d %s", user.Code, user.Body.String())
	}
	login := request(engine, http.MethodPost, "/api/auth/login", "", `{"username":"viewer","password":"viewer-password-123"}`)
	var session struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil || session.Token == "" {
		t.Fatalf("login = %d %s", login.Code, login.Body.String())
	}
	for _, path := range []string{"/api/operations/releases", "/api/operations/audit-events"} {
		response := request(engine, http.MethodGet, path, session.Token, "")
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), `"code":"forbidden"`) {
			t.Fatalf("%s = %d %s", path, response.Code, response.Body.String())
		}
	}
}

func TestAuditRecordRejectsSensitiveOversizedFields(t *testing.T) {
	_, service, _ := setup(t)
	if err := service.Record(strings.Repeat("x", 65), 1, "admin", "POST /api/mounts", "mount", 1, operations.OperationSucceeded, 201); err == nil {
		t.Fatal("oversized request id accepted")
	}
	if err := service.Record("request-1", 1, "admin", "POST /api/mounts", "mount", 1, "unknown", 201); err == nil {
		t.Fatal("unknown outcome accepted")
	}
}

func itoa(value uint) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func TestReleaseNotesAreBounded(t *testing.T) {
	engine, _, token := setup(t)
	body, _ := json.Marshal(operations.ReleaseRequest{Version: "0.2.1", Notes: strings.Repeat("x", 2001)})
	response := request(engine, http.MethodPost, "/api/operations/releases", token, string(body))
	if response.Code != http.StatusBadRequest || !bytes.Contains(response.Body.Bytes(), []byte(`"code"`)) {
		t.Fatalf("response = %d %s", response.Code, response.Body.String())
	}
}
